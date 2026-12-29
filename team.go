package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
)

const maxDrafts = 3

type decision struct {
	Done     *bool    `json:"done"`
	Roles    []string `json:"roles"`
	Feedback string   `json:"feedback"`
}

type orchestrator struct {
	provider  sessionProvider
	workers   map[string]*agent
	analysts  []string
	wg        sync.WaitGroup
	requestID uint64
}

func newOrchestrator(provider sessionProvider) *orchestrator {
	o := &orchestrator{provider: provider, workers: make(map[string]*agent)}
	for _, r := range []role{o, editor{}, researcher{}, reviewer{}} {
		o.workers[r.name()] = &agent{role: r}
		if r.name() != o.name() && r.name() != "editor" {
			o.analysts = append(o.analysts, r.name())
		}
	}
	return o
}

func (o *orchestrator) worker(name string) *agent {
	a := o.workers[name]
	if a.inbox == nil {
		a.inbox = make(chan message)
		o.wg.Go(func() { a.serve(o.provider) })
	}
	return a
}

func (*orchestrator) name() string { return "orchestrator" }

func (o *orchestrator) prompt(h handoff) (string, error) {
	phase := "Plan the initial analysis. done must be false. Give neutral tasks, not conclusions."
	if h.Draft != "" || h.Validation != "" {
		phase = `Evaluate only answer as the requested deliverable. If it meets the request, return {"done":true,"roles":[],"feedback":""} now. Otherwise give specific feedback.`
		if h.Validation != "" {
			phase = "The draft failed host validation. Set done to false. Request a correction without changing the JSON contract."
		}
		h.Feedback = ""
	}
	return encode(phase+` Return only JSON: {"done":false,"roles":[],"feedback":""}. roles is a subset of `+
		strings.Join(o.analysts, ", ")+`. Use [] for editor-only work or completion. Do not request tools.`, h)
}

func (o *orchestrator) close() error {
	for _, a := range o.workers {
		if a.inbox != nil {
			close(a.inbox)
		}
	}
	o.wg.Wait()
	return o.provider.stop()
}

func (o *orchestrator) analyze(ctx context.Context, h handoff, roles []string) error {
	if len(roles) == 0 {
		return ctx.Err()
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	replies := make(chan result, len(roles))
	// Only the coordinator and editor see notes. Analysts can finish in any order.
	input := handoff{requestID: h.requestID, Task: h.Task, Feedback: h.Feedback}
	for _, name := range roles {
		o.worker(name).inbox <- message{ctx, input, replies}
	}
	var err error
	for range roles {
		r := <-replies
		if r.err != nil {
			err = errors.Join(err, r.err)
			cancel()
			continue
		}
		h.Notes[r.role] = r.text
	}
	if err != nil {
		return err
	}
	return ctx.Err()
}

func (o *orchestrator) decide(ctx context.Context, h handoff) (decision, error) {
	raw, err := o.worker(o.name()).ask(ctx, h)
	if err != nil {
		return decision{}, err
	}
	var d decision
	if err := json.Unmarshal([]byte(stripFence(raw)), &d); err != nil {
		return d, fmt.Errorf("orchestrator response: %w", err)
	}
	if d.Done == nil || d.Roles == nil {
		return d, errors.New("invalid orchestrator response")
	}
	for i, name := range d.Roles {
		if !slices.Contains(o.analysts, name) || slices.Contains(d.Roles[:i], name) {
			return d, errors.New("invalid or duplicate analysis role")
		}
	}
	if *d.Done {
		if (h.Draft == "" && h.Validation == "") || len(d.Roles) != 0 {
			return d, errors.New("premature or conflicting completion")
		}
	} else if h.Draft != "" && strings.TrimSpace(d.Feedback) == "" && h.Validation == "" {
		return d, errors.New("missing revision instructions")
	}
	return d, nil
}

func (o *orchestrator) run(ctx context.Context, task *assignment) ([]byte, error) {
	o.requestID++
	h := handoff{requestID: o.requestID, Task: task, Notes: make(map[string]string)}
	d, err := o.decide(ctx, h)
	if err != nil {
		return nil, err
	}
	if (len(task.Sources) > 0 || task.Skill != "") && !slices.Contains(d.Roles, "researcher") {
		d.Roles = append(d.Roles, "researcher")
	}
	if len(task.Sources) > 0 && !slices.Contains(d.Roles, "reviewer") {
		d.Roles = append(d.Roles, "reviewer")
	}
	for range maxDrafts {
		h.Feedback = d.Feedback
		if err := o.analyze(ctx, h, d.Roles); err != nil {
			return nil, err
		}
		edited, err := o.worker("editor").ask(ctx, h)
		if err != nil {
			return nil, err
		}
		r, validation := parseReport(edited)
		var body []byte
		if validation == nil {
			body, validation = r.markdown(task.Sources)
		}
		h.Draft, h.Validation = r.Interpretation, ""
		if validation != nil {
			h.Draft = ""
			h.Validation = validation.Error()
		}
		d, err = o.decide(ctx, h)
		if err != nil {
			return nil, err
		}
		if *d.Done {
			if validation != nil {
				return nil, fmt.Errorf("completion rejected: %w", validation)
			}
			return body, nil
		}
	}
	if h.Validation != "" {
		return nil, fmt.Errorf("invalid after %d drafts: %s", maxDrafts, h.Validation)
	}
	return nil, fmt.Errorf("incomplete after %d drafts", maxDrafts)
}
