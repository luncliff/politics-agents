package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWikiRoundTrip(t *testing.T) {
	if os.Getenv("TEST_WIKI") != "1" {
		t.Skip("set TEST_WIKI=1 to run the official MCP server")
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	cmd, err := wikiCommand(ctx)
	if err != nil {
		t.Fatal(err)
	}
	server, err := os.ReadFile(cmd.Args[1])
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	if err := writeNew(cmd.Args[1], server); err != nil {
		t.Fatal(err)
	}
	if err := writeNew("location.txt", []byte("성남시")); err != nil {
		t.Fatal(err)
	}
	r := request{Question: "간담회 진행표를 45분으로 고쳐 줘."}
	task, err := prepare(ctx, r)
	if err != nil || task.Prior != nil {
		t.Fatalf("first request: %+v %v", task, err)
	}
	body := "| 순서 | 시간 |\n| --- | --- |\n" + strings.Repeat("| 주민 발언 | 1분 |\n", 50) + "| 마무리 인사 | 2분 |"
	id := checksum([]byte(body))
	if err := writeNew(filepath.Join(".copilot", "drafts", id+".md"), []byte(body)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(".wiki"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("wiki created before approval: %v", err)
	}
	if err := save(ctx, id, "간담회 진행표"); err != nil {
		t.Fatal(err)
	}
	task, err = prepare(ctx, r)
	if err != nil || task.Prior == nil || task.Prior.Body != body || task.Prior.Path != "concepts/"+id+".md" || len(task.Sources) != 0 {
		t.Fatalf("read approved body: %+v %v", task, err)
	}
	prompt, err := (editor{}).prompt(handoff{Task: task})
	if err != nil || !strings.Contains(prompt, "마무리 인사 | 2분") {
		t.Fatalf("missing end of page: %v", err)
	}
	if page, err := lookupWiki(ctx, "버스"); err != nil || page != nil {
		t.Fatalf("unrelated match: %+v %v", page, err)
	}
	if err := save(ctx, id, "다른 제목"); err == nil {
		t.Fatal("overwrote existing wiki page")
	}
}
