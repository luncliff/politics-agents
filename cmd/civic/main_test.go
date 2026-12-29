package main

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/luncliff/politics-agents/internal/civic"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestCancelWhileConnecting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := make(launcher, 1)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := make(chan error, 1)
		go func() {
			_, err := l.connect(ctx)
			done <- err
		}()
		synctest.Wait()
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Fatalf("waiting for startup: %v", err)
		}
	})
}

func TestForwardDraft(t *testing.T) {
	ctx := t.Context()
	serverSide, clientSide := mcp.NewInMemoryTransports()
	impl := &mcp.Implementation{Name: "test", Version: "1"}
	server := mcp.NewServer(impl, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "draft"}, func(_ context.Context, _ *mcp.CallToolRequest, r civic.Request) (*mcp.CallToolResult, civic.Response, error) {
		return nil, civic.Response{Draft: r.Question, SHA256: civic.Digest([]byte("original"))}, nil
	})
	ss, err := server.Connect(ctx, serverSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	cs, err := mcp.NewClient(impl, nil).Connect(ctx, clientSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	l := make(launcher, 1)
	l <- cs
	_, out, err := l.draft(ctx, nil, civic.Request{Question: "original"})
	if err != nil || out.Draft != "original" {
		t.Fatalf("forward draft: %v, %v", out, err)
	}
	if _, _, err := l.draft(ctx, nil, civic.Request{Question: "modified"}); err == nil {
		t.Fatal("accepted an altered draft")
	}
}
