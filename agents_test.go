package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

const (
	planDraft = `{"done":false,"roles":[],"feedback":""}`
	complete  = `{"done":true,"roles":[],"feedback":""}`
	goodDraft = `{"title":"초안","facts":[],"interpretation":"설계","limits":"범위"}`
)

type testSession struct {
	opened    bool
	responses []string
	prompts   []string
	resets    int
	closes    int
	resetErr  error
	closeErr  error
	handle    func(context.Context) (string, error)
}

func (s *testSession) send(ctx context.Context, prompt string) (string, error) {
	s.prompts = append(s.prompts, prompt)
	if s.handle != nil {
		return s.handle(ctx)
	}
	if len(s.responses) == 0 {
		return "", errors.New("unexpected turn")
	}
	next := s.responses[0]
	s.responses = s.responses[1:]
	return next, nil
}

func (s *testSession) reset(context.Context) error {
	s.resets++
	return s.resetErr
}

func (s *testSession) close() error {
	s.closes++
	return s.closeErr
}

type testProvider map[string]*testSession

func (p testProvider) open(_ context.Context, role string) (session, error) {
	s := p[role]
	if s == nil || s.opened {
		return nil, errors.New("unexpected session: " + role)
	}
	s.opened = true
	return s, nil
}

func (p testProvider) stop() error {
	var err error
	for _, s := range p {
		if s.opened && s.closes == 0 {
			err = errors.Join(err, s.close())
		}
	}
	return err
}

func TestResearcherAndReviewerStayIndependent(t *testing.T) {
	h := handoff{
		Task:  &assignment{Question: "question", guide: "skill-body"},
		Notes: map[string]string{"researcher": "private-note"}, Draft: "old-draft", Feedback: "specific-gap",
	}
	for _, r := range []role{researcher{}, reviewer{}, editor{}} {
		t.Run(r.name(), func(t *testing.T) {
			p, err := r.prompt(h)
			if err != nil || !strings.Contains(p, "question") || !strings.Contains(p, "specific-gap") ||
				strings.Contains(p, "skill-body") != (r.name() == "researcher") ||
				strings.Contains(p, "private-note") != (r.name() == "editor") ||
				strings.Contains(p, "old-draft") != (r.name() == "editor") {
				t.Fatalf("incorrect handoff %s: %v", p, err)
			}
		})
	}
}

func TestParallelAnalysisAndTargetedRevision(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	ready := make(chan struct{})
	release := make(chan struct{})
	research := &testSession{handle: func(ctx context.Context) (string, error) {
		close(ready)
		select {
		case <-release:
			return "finding", nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}}
	review := &testSession{}
	review.handle = func(ctx context.Context) (string, error) {
		if len(review.prompts) > 1 {
			return "revised", nil
		}
		select {
		case <-ready:
			close(release)
			return "independent", nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	edit := &testSession{responses: []string{goodDraft, strings.Replace(goodDraft, "설계", "보완", 1)}}
	plan := &testSession{responses: []string{planDraft, `{"done":false,"roles":["reviewer"],"feedback":"check scope"}`, complete}}
	o := newOrchestrator(testProvider{"orchestrator": plan, "editor": edit, "researcher": research, "reviewer": review})
	body, err := o.run(ctx, &assignment{Question: "compare", Sources: []source{{Text: "law"}}})
	if closeErr := o.close(); err != nil || closeErr != nil || !strings.Contains(string(body), "보완") {
		t.Fatalf("draft: %s %v %v", body, err, closeErr)
	}
	if len(research.prompts) != 1 || len(review.prompts) != 2 || len(edit.prompts) != 2 || !strings.Contains(review.prompts[1], "check scope") ||
		!strings.Contains(edit.prompts[0], "independent") || !strings.Contains(edit.prompts[1], "revised") || !strings.Contains(edit.prompts[1], "finding") {
		t.Fatal("revision did not retain the unaffected note and replace the outdated one")
	}
	for _, s := range []*testSession{plan, research, review, edit} {
		if s.closes != 1 || s.resets != 0 {
			t.Fatal("wrong session lifetime")
		}
	}
}

func TestMultipleAssignmentsReuseSessions(t *testing.T) {
	plan := &testSession{responses: []string{planDraft, complete, `{"done":false,"roles":["reviewer"],"feedback":""}`, complete}}
	edit := &testSession{responses: []string{goodDraft, goodDraft}}
	review := &testSession{responses: []string{"review"}}
	o := newOrchestrator(testProvider{"orchestrator": plan, "editor": edit, "reviewer": review})
	defer o.close()
	for _, q := range []string{"first", "second"} {
		if _, err := o.run(t.Context(), &assignment{Question: q}); err != nil {
			t.Fatal(err)
		}
	}
	if plan.resets != 1 || edit.resets != 1 || review.resets != 0 || !strings.Contains(review.prompts[0], "second") ||
		strings.Contains(edit.prompts[1], "first") || !strings.Contains(edit.prompts[1], "review") {
		t.Fatal("wrong scope or role selection")
	}
}

func TestResetFailureDoesNotSendNextQuestion(t *testing.T) {
	failure := errors.New("cannot reset")
	plan := &testSession{responses: []string{planDraft, complete}, resetErr: failure}
	o := newOrchestrator(testProvider{"orchestrator": plan, "editor": {responses: []string{goodDraft}}})
	defer o.close()
	if _, err := o.run(t.Context(), &assignment{Question: "first"}); err != nil {
		t.Fatal(err)
	}
	if _, err := o.run(t.Context(), &assignment{Question: "second"}); !errors.Is(err, failure) || len(plan.prompts) != 2 || plan.closes != 1 {
		t.Fatalf("expected isolation failure: %v", err)
	}
}

func TestFailureCancelsPeerAndSkipsEditor(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	started := make(chan struct{})
	failure := errors.New("failed query")
	cleanup := errors.New("reviewer disconnect failed")
	o := newOrchestrator(testProvider{
		"orchestrator": {responses: []string{planDraft}},
		"researcher": {handle: func(ctx context.Context) (string, error) {
			select {
			case <-started:
				return "", failure
			case <-ctx.Done():
				return "", ctx.Err()
			}
		}},
		"reviewer": {closeErr: cleanup, handle: func(ctx context.Context) (string, error) {
			close(started)
			<-ctx.Done()
			if !errors.Is(ctx.Err(), context.Canceled) {
				t.Error("peer was not canceled")
			}
			return "", ctx.Err()
		}},
	})
	defer o.close()
	if _, err := o.run(ctx, &assignment{Sources: []source{{Text: "source"}}}); !errors.Is(err, failure) || !errors.Is(err, cleanup) {
		t.Fatal(err)
	}
}

func TestMalformedDecisionPreservesCause(t *testing.T) {
	o := newOrchestrator(testProvider{"orchestrator": {responses: []string{`{"done":`}}})
	defer o.close()
	_, err := o.run(t.Context(), &assignment{})
	if _, ok := errors.AsType[*json.SyntaxError](err); !ok {
		t.Fatalf("missing decode error: %v", err)
	}
}

func TestOrchestratorGuards(t *testing.T) {
	for _, raw := range []string{complete, `{}`, `{"done":false,"roles":["shell"]}`, `{"done":false,"roles":["editor"]}`, `{"done":false,"roles":["reviewer","reviewer"]}`} {
		o := newOrchestrator(testProvider{"orchestrator": {responses: []string{raw}}})
		if _, err := o.decide(t.Context(), handoff{Task: &assignment{}}); err == nil {
			t.Errorf("accepted %s", raw)
		}
		o.close()
	}
	retry := `{"done":false,"roles":[],"feedback":"revise"}`
	plan := &testSession{responses: []string{planDraft, retry, retry, retry}}
	edit := &testSession{responses: []string{goodDraft, goodDraft, goodDraft}}
	o := newOrchestrator(testProvider{"orchestrator": plan, "editor": edit})
	defer o.close()
	if data, err := o.run(t.Context(), &assignment{}); err == nil || data != nil || len(edit.prompts) != maxDrafts {
		t.Fatalf("unbounded revision: %s %v", data, err)
	}
}

func TestEditorValidationOverridesCompletion(t *testing.T) {
	plan := &testSession{responses: []string{planDraft, complete}}
	o := newOrchestrator(testProvider{"orchestrator": plan, "editor": {responses: []string{`{"title":"초안"}`}}})
	defer o.close()
	if body, err := o.run(t.Context(), &assignment{}); err == nil || body != nil || !strings.Contains(plan.prompts[1], "validationError") {
		t.Fatal("accepted invalid draft")
	}
}

func TestValidationFeedbackAndAnswerScope(t *testing.T) {
	plan := &testSession{responses: []string{planDraft, `{"done":false,"roles":[],"feedback":"fix format"}`, complete}}
	edit := &testSession{responses: []string{`{}`, goodDraft}}
	o := newOrchestrator(testProvider{"orchestrator": plan, "editor": edit})
	defer o.close()
	if _, err := o.run(t.Context(), &assignment{Question: "one sentence"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(edit.prompts[1], "validationError") || !strings.Contains(plan.prompts[2], `"answer":"설계"`) ||
		strings.Contains(plan.prompts[2], "interpretation") || strings.Contains(plan.prompts[2], "validationError") {
		t.Fatal("judge must see the corrected answer, not the editor's transport format")
	}
}

func TestQueuedCancellationAndShutdown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		plan := &testSession{responses: []string{planDraft, complete}}
		edit := &testSession{handle: func(context.Context) (string, error) { <-release; return goodDraft, nil }}
		o := newApplication(newOrchestrator(testProvider{"orchestrator": plan, "editor": edit}))
		finished := make(chan error, 1)
		go func() { _, err := o.run(t.Context(), &assignment{Question: "first"}); finished <- err }()
		synctest.Wait()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		go func() { _, err := o.run(ctx, &assignment{Question: "queued"}); finished <- err }()
		synctest.Wait()
		cancel()
		if err := <-finished; !errors.Is(err, context.Canceled) || len(plan.prompts) != 1 {
			t.Fatal("queued task reached a session")
		}
		go func() { finished <- o.close() }()
		synctest.Wait()
		if edit.closes != 0 {
			t.Fatal("closed a busy session")
		}
		close(release)
		for range 2 {
			if err := <-finished; err != nil {
				t.Fatal(err)
			}
		}
		if _, err := o.run(t.Context(), &assignment{}); err == nil || edit.closes != 1 {
			t.Fatal("unexpected work after shutdown")
		}
	})
}
