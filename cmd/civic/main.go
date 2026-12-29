package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/luncliff/politics-agents/internal/civic"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Keep tool discovery independent of the runtime download and authentication.
type launcher struct {
	mu     sync.Mutex
	server *mcp.ClientSession
}

func (l *launcher) connect(ctx context.Context) (*mcp.ClientSession, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.server != nil {
		return l.server, nil
	}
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
	s, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd, TerminateDuration: 15 * time.Second}, nil)
	if err != nil {
		return nil, err
	}
	l.server = s
	return s, nil
}

func (l *launcher) draft(ctx context.Context, _ *mcp.CallToolRequest, r civic.Request) (*mcp.CallToolResult, civic.Response, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	var out civic.Response
	if strings.TrimSpace(r.Question) == "" || (r.Law == "") != (r.Article == "") {
		return nil, out, errors.New("provide a question and pair law with article")
	}
	s, err := l.connect(ctx)
	if err != nil {
		return nil, out, err
	}
	result, err := s.CallTool(ctx, &mcp.CallToolParams{Name: "draft", Arguments: r})
	if err != nil || result.IsError {
		return result, out, err
	}
	data, err := json.Marshal(result.StructuredContent)
	if err == nil {
		err = json.Unmarshal(data, &out)
	}
	return nil, out, err
}

func main() {
	var l launcher
	err := civic.Serve(context.Background(), l.draft)
	if l.server != nil {
		err = errors.Join(err, l.server.Close())
	}
	if err != nil {
		log.Fatal(err)
	}
}
