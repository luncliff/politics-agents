package main

import (
	"slices"
	"strings"
	"sync"
	"testing"
)

func TestAgent(t *testing.T) {
	planner := orchestrator{roles: []string{"researcher", "reviewer"}}
	for _, tc := range []struct {
		role       role
		replies    []string
		want, omit []string
	}{
		{researcher{}, []string{"finding", "updated"}, []string{"skill-body", "specific-gap"}, []string{"private-note", "old-draft"}},
		{reviewer{}, []string{"gap", "reviewed"}, []string{"specific-gap"}, []string{"skill-body", "private-note", "old-draft"}},
		{editor{}, []string{goodDraft, `{"answer":"수정본"}`}, []string{"private-note", "old-draft", "specific-gap"}, []string{"skill-body"}},
		{planner, []string{`{"done":false,"roles":["reviewer"]}`, complete}, []string{"private-note", "old-draft"}, []string{"skill-body", "specific-gap"}},
	} {
		t.Run(tc.role.name(), func(t *testing.T) {
			s := &testSession{responses: append(tc.replies, "independent")}
			provider := testProvider{tc.role.name(): s}
			a := &agent{role: tc.role, inbox: make(chan message)}
			var wg sync.WaitGroup
			wg.Go(func() { a.serve(provider) })
			defer func() {
				close(a.inbox)
				wg.Wait()
				if err := provider.stop(); err != nil || s.closes != 1 {
					t.Errorf("session shutdown: %v, closes=%d", err, s.closes)
				}
			}()
			h := handoff{requestID: 1, Task: &assignment{Question: "question", Input: "original", guide: "skill-body"}}
			first, err := a.ask(t.Context(), h)
			if err != nil || first != tc.replies[0] {
				t.Fatalf("first turn: %q %v", first, err)
			}
			if tc.role.name() == "orchestrator" {
				d, err := planner.parse(first, h)
				if err != nil || *d.Done || !slices.Equal(d.Roles, []string{"reviewer"}) {
					t.Fatalf("assignment: %+v %v", d, err)
				}
			}
			h.Notes, h.Draft, h.Feedback = map[string]string{"researcher": "private-note"}, "old-draft", "specific-gap"
			next, err := a.ask(t.Context(), h)
			if err != nil || next != tc.replies[1] || s.resets != 0 {
				t.Fatalf("follow-up: %q %v, resets=%d", next, err, s.resets)
			}
			for _, text := range append(tc.want, "question", "original") {
				if !strings.Contains(s.prompts[1], text) {
					t.Errorf("missing %s", text)
				}
			}
			for _, text := range tc.omit {
				if strings.Contains(s.prompts[1], text) {
					t.Errorf("unexpected %s", text)
				}
			}
			if tc.role.name() == "orchestrator" {
				d, err := planner.parse(next, h)
				if err != nil || !*d.Done {
					t.Fatalf("completion: %+v %v", d, err)
				}
			}
			if _, err := a.ask(t.Context(), handoff{requestID: 2, Task: &assignment{Question: "new"}}); err != nil || s.resets != 1 {
				t.Fatalf("independent task: %v, resets=%d", err, s.resets)
			}
		})
	}
}

func TestOrchestratorGuards(t *testing.T) {
	o := orchestrator{roles: []string{"reviewer"}}
	for _, raw := range []string{complete, `{}`, `{"done":false,"roles":["shell"]}`, `{"done":false,"roles":["editor"]}`, `{"done":false,"roles":["reviewer","reviewer"]}`} {
		if _, err := o.parse(raw, handoff{}); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}
