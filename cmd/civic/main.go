package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"runtime"
	"time"

	"github.com/luncliff/politics-agents/internal/civic"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Keep tool discovery independent of the runtime download and authentication.
type launcher chan *mcp.ClientSession

func (l launcher) connect(ctx context.Context) (*mcp.ClientSession, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case s := <-l:
		defer func() { l <- s }()
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var err error
		if s == nil {
			s, err = startServer(ctx)
		}
		return s, err
	}
}

func startServer(ctx context.Context) (*mcp.ClientSession, error) {
	name := fmt.Sprintf("zcopilot_%s_%s.go", runtime.GOOS, runtime.GOARCH)
	if _, err := os.Stat(name); errors.Is(err, os.ErrNotExist) {
		cmd := exec.CommandContext(ctx, "go", "tool", "bundler")
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return nil, fmt.Errorf("prepare Copilot runtime: %w", err)
		}
	} else if err != nil {
		return nil, err
	}
	// The transport owns the child, not the first request's context.
	cmd := exec.Command("go", "run", ".", "civic")
	cmd.Stderr = os.Stderr
	client := mcp.NewClient(&mcp.Implementation{Name: "civic-launcher", Version: "1"}, nil)
	return client.Connect(ctx, &mcp.CommandTransport{Command: cmd, TerminateDuration: 15 * time.Second}, nil)
}

func (l launcher) draft(ctx context.Context, _ *mcp.CallToolRequest, r civic.Request) (*mcp.CallToolResult, civic.Response, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	var out civic.Response
	if err := r.Validate(); err != nil {
		return nil, out, err
	}
	s, err := l.connect(ctx)
	if err != nil {
		return nil, out, err
	}
	result, err := s.CallTool(ctx, &mcp.CallToolParams{Name: "draft", Arguments: r})
	if err != nil || result.IsError {
		return result, out, err
	}
	out, err = civic.DecodeResponse(result)
	return nil, out, err
}

func main() {
	l := make(launcher, 1)
	l <- nil
	err := civic.Serve(context.Background(), l.draft)
	if s := <-l; s != nil {
		err = errors.Join(err, s.Close())
	}
	if err != nil {
		log.Fatal(err)
	}
}
