package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/luncliff/politics-agents/internal/civic"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestSourceBoundaryAndCitation(t *testing.T) {
	t.Chdir(t.TempDir())
	header := "---\nsource_url: https://example.org/law\ncollected_at: 2026-12-30T00:00:00+09:00\ncontent_sha256: " + civic.Digest([]byte("law")) + "\n---\n"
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
	r, err := parseReport(raw)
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
	if err != nil || !strings.Contains(string(body), s.Hash) || !strings.Contains(string(body), "[근거 1](<"+s.URL+">)") {
		t.Fatalf("missing evidence: %s, %v", body, err)
	}
	id := civic.Digest(body)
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
	id := civic.Digest(body)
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
		t.Skip("set TEST_TEAM=1 to use authenticated Copilot sessions")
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
	draft := func(r civic.Request) string {
		t.Helper()
		res, err := s.CallTool(ctx, &mcp.CallToolParams{Name: "draft", Arguments: r})
		if err != nil {
			t.Fatal(err)
		}
		if res.IsError {
			t.Fatalf("civic draft failed: %v", res.Content)
		}
		out, err := civic.DecodeResponse(res)
		if err != nil {
			t.Fatal(err)
		}
		saved, err := os.ReadFile(filepath.Join(".copilot", "drafts", out.SHA256+".md"))
		if err != nil || string(saved) != out.Draft {
			t.Fatalf("persisted draft mismatch: %v", err)
		}
		t.Log("verified draft:", out.SHA256)
		return out.Draft
	}
	law := draft(civic.Request{
		Question: "지방자치법 제28조에서 주민에게 의무를 부과하는 조례의 요건을 한 문장으로 설명해 줘.",
		Law:      "지방자치법", Article: "제28조", Skill: "collect-ordinance",
	})
	if !strings.Contains(law, "[근거 1]") || !strings.Contains(law, "위임") {
		t.Fatal("expected a cited answer about delegation")
	}
	survey := draft(civic.Request{Question: "사실 주장은 넣지 말고 버스 정류장 이용 설문 문항 한 개만 작성해 줘."})
	if !strings.Contains(survey, "버스") || strings.Contains(survey, "지방자치법") {
		t.Fatal("failed to handle an independent second question")
	}
}
