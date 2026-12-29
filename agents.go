package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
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
	var b strings.Builder
	b.WriteString(instruction)
	b.WriteByte('\n')
	if err := json.NewEncoder(&b).Encode(data); err != nil {
		return "", err
	}
	return strings.TrimSuffix(b.String(), "\n"), nil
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

// Only the mailbox goroutine owns the session.
type agent struct {
	role
	inbox chan message
}

func (a *agent) ask(ctx context.Context, h handoff) (string, error) {
	reply := make(chan result)
	a.inbox <- message{ctx, h, reply}
	r := <-reply
	if r.err != nil {
		return "", r.err
	}
	return r.text, ctx.Err()
}

func (a *agent) serve(provider sessionProvider) {
	var s session
	var requestID uint64
	for m := range a.inbox {
		out := result{role: a.name(), err: m.ctx.Err()}
		if out.err != nil {
			m.reply <- out
			continue
		}
		prompt, err := a.prompt(m.input)
		if err != nil {
			out.err = fmt.Errorf("%s prompt: %w", out.role, err)
			m.reply <- out
			continue
		}
		switch {
		case s == nil:
			s, err = provider.open(m.ctx, out.role)
		case requestID != m.input.requestID:
			err = s.reset(m.ctx)
		}
		if err == nil {
			requestID = m.input.requestID
			out.text, err = s.send(m.ctx, prompt)
		}
		if err != nil {
			if s != nil {
				err = errors.Join(err, s.close())
				s = nil
			}
			out.err = fmt.Errorf("%s: %w", out.role, err)
		}
		m.reply <- out
	}
}
