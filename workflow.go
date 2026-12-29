package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
)

const maxDrafts = 3

type workflow struct {
	provider  sessionProvider
	workers   map[string]*agent
	planner   orchestrator
	wg        sync.WaitGroup
	requestID uint64
}

func newWorkflow(provider sessionProvider) *workflow {
	w := &workflow{provider: provider, workers: make(map[string]*agent)}
	for _, r := range []role{researcher{}, reviewer{}} {
		w.workers[r.name()] = &agent{role: r}
		w.planner.roles = append(w.planner.roles, r.name())
	}
	for _, r := range []role{&w.planner, editor{}} {
		w.workers[r.name()] = &agent{role: r}
	}
	return w
}

func (w *workflow) worker(name string) *agent {
	a := w.workers[name]
	if a.inbox == nil {
		a.inbox = make(chan message)
		w.wg.Go(func() { a.serve(w.provider) })
	}
	return a
}

func (w *workflow) close() error {
	for _, a := range w.workers {
		if a.inbox != nil {
			close(a.inbox)
		}
	}
	w.wg.Wait()
	return w.provider.stop()
}

func (w *workflow) analyze(ctx context.Context, h handoff, roles []string) error {
	if len(roles) == 0 {
		return ctx.Err()
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	replies := make(chan result, len(roles))
	// Only the coordinator and editor see notes. Analysts can finish in any order.
	input := handoff{requestID: h.requestID, Task: h.Task, Feedback: h.Feedback}
	for _, name := range roles {
		w.worker(name).inbox <- message{ctx, input, replies}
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

func (w *workflow) decide(ctx context.Context, h handoff) (decision, error) {
	raw, err := w.worker(w.planner.name()).ask(ctx, h)
	if err != nil {
		return decision{}, err
	}
	return w.planner.parse(raw, h)
}

func (w *workflow) run(ctx context.Context, task *assignment) ([]byte, error) {
	w.requestID++
	h := handoff{requestID: w.requestID, Task: task, Notes: make(map[string]string)}
	d, err := w.decide(ctx, h)
	if err != nil {
		return nil, err
	}
	if len(task.Sources) > 0 && !slices.Contains(d.Roles, "researcher") {
		d.Roles = append(d.Roles, "researcher")
	}
	if len(task.Sources) > 0 && !slices.Contains(d.Roles, "reviewer") {
		d.Roles = append(d.Roles, "reviewer")
	}
	for range maxDrafts {
		h.Feedback = d.Feedback
		if err := w.analyze(ctx, h, d.Roles); err != nil {
			return nil, err
		}
		edited, err := w.worker("editor").ask(ctx, h)
		if err != nil {
			return nil, err
		}
		r, validation := parseDraft(edited)
		var body []byte
		if validation == nil {
			body, validation = r.markdown(task.Sources)
		}
		h.Draft, h.Validation = r.Answer, ""
		if validation != nil {
			h.Draft = ""
			h.Validation = validation.Error()
		}
		d, err = w.decide(ctx, h)
		if err != nil {
			return nil, err
		}
		if *d.Done {
			return body, nil
		}
	}
	if h.Validation != "" {
		return nil, fmt.Errorf("invalid after %d drafts: %s", maxDrafts, h.Validation)
	}
	return nil, fmt.Errorf("incomplete after %d drafts", maxDrafts)
}
