package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestSourceBoundaryAndCitation(t *testing.T) {
	t.Chdir(t.TempDir())
	header := "---\nsource_url: https://example.org/law\ncollected_at: 2026-12-30T00:00:00+09:00\ncontent_sha256: " + checksum([]byte("law")) + "\n---\n"
	if err := writeNew("보관함/결과/법령.md", []byte(header+"조례 제정 조문")); err != nil {
		t.Fatal(err)
	}
	if _, err := loadSource("../다운로드/법령.md"); err == nil {
		t.Fatal("accepted an original")
	}
	s, err := loadSource("법령.md")
	if err != nil {
		t.Fatal(err)
	}
	raw := `{"answer":"답변","facts":[{"text":"조문","source":1,"evidence":"조례 제정 조문"}],"limits":"범위"}`
	r, err := parseDraft(raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.markdown([]source{{Text: "조례 폐지 조문"}}); err == nil {
		t.Fatal("fabricated evidence accepted")
	}
	if _, err := r.markdown(nil); err == nil {
		t.Fatal("unverified citation accepted")
	}
	s.Text = strings.Repeat(s.Text, 13)
	r.Facts[0].Evidence = s.Text
	body, err := r.markdown([]source{s})
	if err != nil || !strings.HasPrefix(string(body), "답변\n") || !strings.Contains(string(body), s.Hash) || !strings.Contains(string(body), "[근거 1](<"+s.URL+">)") {
		t.Fatalf("missing evidence: %s, %v", body, err)
	}
	id := checksum(body)
	if err := writeNew(filepath.Join(".copilot", "drafts", id+".md"), append(body, '!')); err != nil {
		t.Fatal(err)
	}
	if err := save(t.Context(), id, ""); err == nil || !strings.Contains(err.Error(), "draft changed") {
		t.Fatalf("changed draft: %v", err)
	}
}

func TestArticleVersion(t *testing.T) {
	t.Chdir(t.TempDir())
	now := time.Date(2026, 12, 30, 0, 0, 0, 0, kst)
	raw := `{"kind":"laws.article","status":"active","content":"조례 제정 조문",
		"source":{"github_url":"https://github.com/legalize-kr/legalize-kr/blob/revision/law.md"},
		"version":{"semantic":"시행일자","requested_date":"2026-12-30","enforcement_date":"2026-10-15"},
		"warnings":[{"code":"LOCAL_SNAPSHOT"}]}`
	s, err := articleSource(raw, "지방자치법", "제28조", now)
	if err != nil || !strings.Contains(s.Label, "파일 시행일 2026-10-15") || !strings.Contains(s.Label, "로컬 복제본") {
		t.Fatalf("version: %s, %v", s.Label, err)
	}
	if _, err := articleSource(strings.Replace(raw, "시행일자", "공포일자", 1), "지방자치법", "제28조", now); err == nil {
		t.Fatal("accepted a promulgation date instead of effective date")
	}
}

func callDraft(t *testing.T, ctx context.Context, s *mcp.ClientSession, r request) string {
	t.Helper()
	res, err := s.CallTool(ctx, &mcp.CallToolParams{Name: "draft", Arguments: r})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("civic draft failed: %v", res.Content)
	}
	fields, _ := res.StructuredContent.(map[string]any)
	body, _ := fields["draft"].(string)
	id, _ := fields["sha256"].(string)
	if body == "" || checksum([]byte(body)) != id {
		t.Fatal("missing or changed draft")
	}
	saved, err := os.ReadFile(filepath.Join(".copilot", "drafts", id+".md"))
	if err != nil || string(saved) != body {
		t.Fatalf("persisted draft mismatch: %v", err)
	}
	t.Log("verified draft:", id)
	return body
}

func TestCivicRevision(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := writeNew(".agents/skills/revise/SKILL.md", []byte("---\nname: revise\n---\nkeep-duration")); err != nil {
		t.Fatal(err)
	}
	if err := writeNew("location.txt", []byte("성남시")); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	plan := &testSession{responses: []string{planDraft, complete}}
	edit := &testSession{responses: []string{`{"answer":"오후 3시부터 30분간 만나요."}`}}
	app := newApplication(newWorkflow(testProvider{"orchestrator": plan, "editor": edit}))
	defer app.close()
	serverSide, clientSide := mcp.NewInMemoryTransports()
	ss, err := app.server().Connect(ctx, serverSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, clientSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	r := request{Question: "한 문장으로 줄여 줘.", Input: "오후 3시에 만납니다. 30분 동안 진행합니다.", Skill: "revise"}
	if got := callDraft(t, ctx, cs, r); got != "오후 3시부터 30분간 만나요." {
		t.Fatalf("unexpected formatting: %q", got)
	}
	if !strings.Contains(edit.prompts[0], "keep-duration") || strings.Contains(plan.prompts[0], "keep-duration") {
		t.Fatal("editor-only skill reached the wrong role")
	}
	for _, s := range []*testSession{plan, edit} {
		if !strings.Contains(s.prompts[0], r.Input) || !strings.Contains(s.prompts[0], `"sources":[]`) {
			t.Fatalf("incorrect input: %s", s.prompts[0])
		}
	}
}

func TestLiveTeam(t *testing.T) {
	if os.Getenv("TEST_TEAM") != "1" {
		t.Skip("set TEST_TEAM=1 to use authenticated Copilot sessions")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "run", ".", "civic")
	cmd.Stderr = os.Stderr
	s, err := connect(ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	law := callDraft(t, ctx, s, request{
		Question: "지방자치법 제28조에서 주민에게 의무를 부과하는 조례의 요건을 한 문장으로 설명해 줘.",
		Law:      "지방자치법", Article: "제28조", Skill: "collect-ordinance",
	})
	if !strings.Contains(law, "[근거 1]") || !strings.Contains(law, "위임") {
		t.Fatal("expected a cited answer about delegation")
	}
	survey := callDraft(t, ctx, s, request{Question: "사실 주장은 넣지 말고 버스 정류장 이용 설문 문항 한 개만 한 줄로 작성해 줘. 물음표로 끝내 줘."})
	if !strings.Contains(survey, "버스") || strings.Contains(survey, "지방자치법") || strings.ContainsAny(survey, "#\r\n") || !strings.HasSuffix(survey, "?") {
		t.Fatal("failed to handle an independent second question")
	}
}
