package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestTeamJoinsIndependentSessions(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	ready := make(chan string, 2)
	start := make(chan struct{})
	go func() {
		for range 2 {
			select {
			case <-ready:
			case <-ctx.Done():
				return
			}
		}
		close(start)
	}()
	text, err := runTeam(ctx, func(ctx context.Context, role, input string) (string, error) {
		if role == "editor" {
			if !strings.Contains(input, "evidence-researcher") || !strings.Contains(input, "evidence-reviewer") {
				t.Fatal("editor did not receive both notes")
			}
			return "report", nil
		}
		ready <- role
		select {
		case <-start:
			return "evidence-" + role, nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}, "question")
	if err != nil || text != "report" {
		t.Fatalf("team: %q, %v", text, err)
	}
}

func TestFailureCancelsPeerAndSkipsEditor(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	failure := errors.New("failed query")
	_, err := runTeam(ctx, func(ctx context.Context, role, _ string) (string, error) {
		switch role {
		case "researcher":
			return "", failure
		case "reviewer":
			<-ctx.Done()
			if !errors.Is(ctx.Err(), context.Canceled) {
				t.Error("peer was not canceled")
			}
		default:
			t.Error("editor must not run")
		}
		return "", ctx.Err()
	}, "question")
	if !errors.Is(err, failure) {
		t.Fatal(err)
	}
}

func TestSourceBoundaryAndCitation(t *testing.T) {
	t.Chdir(t.TempDir())
	header := "---\nsource_url: https://example.org/law\ncollected_at: 2026-12-30T00:00:00+09:00\ncontent_sha256: " + digest([]byte("law")) + "\n---\n"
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
	raw := `{"title":"조례","facts":[{"text":"조문","source":1,"evidence":"조례 제정 조문"}],"interpretation":"해석","limits":"범위"}`
	if _, err := render(strings.Replace(raw, "제정", "폐지", 1), []source{s}); err == nil {
		t.Fatal("fabricated evidence accepted")
	}
	long := strings.Repeat("조례 제정 조문", 13)
	if _, err := render(strings.Replace(raw, "조례 제정 조문", long, 1), []source{{Text: long, URL: s.URL}}); err != nil {
		t.Fatal("rejected a matching paragraph:", err)
	}
	if _, err := render(raw, nil); err == nil {
		t.Fatal("unverified citation accepted")
	}
	body, err := render(raw, []source{s})
	if err != nil || !strings.Contains(string(body), s.Hash) || !strings.Contains(string(body), "[근거 1](<"+s.URL+">)") {
		t.Fatalf("missing evidence: %s, %v", body, err)
	}
	id := digest(body)
	if err := writeNew(filepath.Join(".copilot", "drafts", id+".md"), append(body, '!')); err != nil {
		t.Fatal(err)
	}
	if err := save(t.Context(), id); err == nil || !strings.Contains(err.Error(), "draft changed") {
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

func TestWikiRoundTrip(t *testing.T) {
	if os.Getenv("TEST_WIKI") != "1" {
		t.Skip("set TEST_WIKI=1 to run the official MCP server")
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	t.Chdir(t.TempDir())
	body := []byte("# 조례 검토\n\n## 해석\n\n조례 검토 절차를 설계한다.\n")
	id := digest(body)
	if err := writeNew(filepath.Join(".copilot", "drafts", id+".md"), body); err != nil {
		t.Fatal(err)
	}
	if err := save(ctx, id); err != nil {
		t.Fatal(err)
	}
	hits, err := wiki(ctx, "wiki_query", map[string]string{"query": "조례"})
	if err != nil || !strings.Contains(hits, id) {
		t.Fatalf("search: %s, %v", hits, err)
	}
	page, err := wiki(ctx, "wiki_read_page", map[string]string{"path": "concepts/" + id + ".md"})
	if err != nil || !strings.Contains(page, "검토 절차") {
		t.Fatalf("read: %s, %v", page, err)
	}
	if err := save(ctx, id); err == nil {
		t.Fatal("overwrote existing wiki page")
	}
}

func TestLiveTeam(t *testing.T) {
	if os.Getenv("TEST_TEAM") != "1" {
		t.Skip("set TEST_TEAM=1 to use three authenticated Copilot sessions")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "run", "./cmd/civic")
	cmd.Stderr = os.Stderr
	s, err := connect(ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	res, err := s.CallTool(ctx, &mcp.CallToolParams{Name: "draft", Arguments: map[string]string{
		"question": "지방자치법 제28조에서 주민에게 의무를 부과하는 조례의 요건을 한 문장으로 설명해 줘.",
		"law":      "지방자치법", "article": "제28조", "skill": "collect-ordinance",
	}})
	if err != nil {
		t.Fatal(err)
	}
	var out struct{ Draft, SHA256 string }
	data, err := json.Marshal(res.StructuredContent)
	if err != nil || res.IsError || json.Unmarshal(data, &out) != nil || !hashPattern.MatchString(out.SHA256) {
		t.Fatal("civic draft failed or returned invalid output")
	}
	saved, err := os.ReadFile(filepath.Join(".copilot", "drafts", out.SHA256+".md"))
	if err != nil || string(saved) != out.Draft || digest(saved) != out.SHA256 || !strings.Contains(out.Draft, "[근거 1]") || !strings.Contains(out.Draft, "위임") {
		t.Fatal("expected a persisted, cited answer about delegation")
	}
	t.Log("verified draft:", out.SHA256)
}
