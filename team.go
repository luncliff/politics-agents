package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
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
	workers   map[string]*agent
	wg        sync.WaitGroup
	slot      chan struct{}
	requestID uint64
	closed    bool
}

func newOrchestrator(open openSession) *orchestrator {
	o := &orchestrator{workers: make(map[string]*agent), slot: make(chan struct{}, 1)}
	for _, r := range []role{o, researcher{}, reviewer{}, editor{}} {
		o.workers[r.name()] = &agent{role: r, open: open}
	}
	return o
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
	var names []string
	for name := range o.workers {
		if name != o.name() && name != "editor" {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return encode(phase+` Return only JSON: {"done":false,"roles":[],"feedback":""}. roles is a subset of `+
		strings.Join(names, ", ")+`. Use [] for editor-only work or completion. Do not request tools.`, h)
}

func (o *orchestrator) close() error {
	o.slot <- struct{}{}
	defer func() { <-o.slot }()
	if o.closed {
		return nil
	}
	o.closed = true
	for _, a := range o.workers {
		if a.inbox != nil {
			close(a.inbox)
		}
	}
	o.wg.Wait()
	var err error
	for _, a := range o.workers {
		err = errors.Join(err, a.err)
	}
	return err
}

// Each dispatched message has one reply. Drain the entire wave before mutating the handoff.
func (o *orchestrator) dispatch(ctx context.Context, h handoff, roles ...string) (map[string]string, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	replies := make(chan result, len(roles))
	for _, name := range roles {
		o.workers[name].submit(&o.wg, message{ctx, h, replies})
	}
	notes := make(map[string]string, len(roles))
	var err error
	for range roles {
		r := <-replies
		if r.err != nil && err == nil {
			err = r.err
			cancel()
		}
		notes[r.role] = r.text
	}
	if err != nil {
		return nil, err
	}
	return notes, ctx.Err()
}

func (o *orchestrator) decide(ctx context.Context, h handoff) (decision, error) {
	replies, err := o.dispatch(ctx, h, o.name())
	if err != nil {
		return decision{}, err
	}
	var d decision
	raw := stripFence(replies[o.name()])
	if err := json.Unmarshal([]byte(raw), &d); err != nil || d.Done == nil || d.Roles == nil {
		return d, errors.New("invalid orchestrator response")
	}
	for i, name := range d.Roles {
		if o.workers[name] == nil || name == o.name() || name == "editor" || slices.Contains(d.Roles[:i], name) {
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

// Serialize independent assignments, not the parallel analyses within each assignment.
func (o *orchestrator) run(ctx context.Context, task *assignment) ([]byte, error) {
	select {
	case o.slot <- struct{}{}:
		defer func() { <-o.slot }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if o.closed {
		return nil, errors.New("orchestrator closed")
	}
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
		notes, err := o.dispatch(ctx, h, d.Roles...)
		if err != nil {
			return nil, err
		}
		maps.Copy(h.Notes, notes)
		edited, err := o.dispatch(ctx, h, "editor")
		if err != nil {
			return nil, err
		}
		r, validation := parseReport(edited["editor"])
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
