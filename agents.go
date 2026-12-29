package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
)

type assignment struct {
	Question string   `json:"question"`
	Location string   `json:"location"`
	Sources  []source `json:"sources"`
	Prior    string   `json:"priorWiki,omitempty"`
	Skill    string   `json:"skill,omitempty"`
	Law      string   `json:"law,omitempty"`
	Article  string   `json:"article,omitempty"`
	guide    string
}

type handoff struct {
	requestID  uint64
	Task       *assignment       `json:"task"`
	Notes      map[string]string `json:"notes,omitempty"`
	Draft      string            `json:"answer,omitempty"`
	Validation string            `json:"validationError,omitempty"`
	Feedback   string            `json:"feedback,omitempty"`
}

type role interface {
	name() string
	prompt(handoff) (string, error)
}

func encode(instruction string, data any) (string, error) {
	b, err := json.Marshal(data)
	if err != nil {
		return "", err
	}
	return instruction + "\n" + string(b), nil
}

type researcher struct{}
type reviewer struct{}
type editor struct{}

func (researcher) name() string { return "researcher" }
func (reviewer) name() string   { return "reviewer" }
func (editor) name() string     { return "editor" }

func (researcher) prompt(h handoff) (string, error) {
	return encode("Apply only the analytical criteria in guide. Return updated findings with evidence.", struct {
		Task     *assignment `json:"task"`
		Guide    string      `json:"guide,omitempty"`
		Feedback string      `json:"feedback,omitempty"`
	}{h.Task, h.Task.guide, h.Feedback})
}

func (reviewer) prompt(h handoff) (string, error) {
	return encode("Review the request independently. Return updated concerns and limits.", handoff{Task: h.Task, Feedback: h.Feedback})
}

func (editor) prompt(h handoff) (string, error) {
	return encode(`Return only JSON, no fences: {"title":"short Korean title","facts":[{"text":"one fact","source":1,"evidence":"short exact substring of source text"}],"interpretation":"requested deliverable in Korean Markdown","limits":"uncertainty or missing evidence"}. Source numbers are one-based indices of task.sources only. No sources means facts must be []. Use a verbatim evidence span of at least five characters per fact. Never infer details missing from sources, even in interpretation. No URLs or headings.`, h)
}

type message struct {
	ctx   context.Context
	input handoff
	reply chan<- result
}

type result struct {
	role string
	text string
	err  error
}

type openSession func(context.Context, string) (session, error)

// The mailbox goroutine alone touches its session. The caller owns the inbox.
type agent struct {
	role
	inbox     chan message
	open      openSession
	session   session
	requestID uint64
	err       error // read only after Wait
}

func (a *agent) submit(wg *sync.WaitGroup, m message) {
	if a.inbox == nil {
		a.inbox = make(chan message)
		wg.Go(a.serve)
	}
	a.inbox <- m
}

func (a *agent) serve() {
	for m := range a.inbox {
		text, err := a.handle(m.ctx, m.input)
		if err != nil {
			if a.session != nil {
				err = errors.Join(err, a.session.close())
				a.session = nil
			}
			err = fmt.Errorf("%s: %w", a.name(), err)
		}
		m.reply <- result{a.name(), text, err}
	}
	if a.session != nil {
		a.err = a.session.close()
	}
}

func (a *agent) handle(ctx context.Context, h handoff) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	prompt, err := a.prompt(h)
	if err != nil {
		return "", err
	}
	if a.session == nil {
		a.session, err = a.open(ctx, a.name())
	} else if a.requestID != h.requestID {
		err = a.session.reset(ctx)
	}
	if err != nil {
		return "", err
	}
	a.requestID = h.requestID
	return a.session.send(ctx, prompt)
}
