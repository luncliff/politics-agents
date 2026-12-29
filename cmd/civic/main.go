package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type request struct {
	Question string   `json:"question" jsonschema:"Korean question or writing task"`
	Sources  []string `json:"sources,omitempty" jsonschema:"Reviewed public Markdown filenames from the results directory"`
	Skill    string   `json:"skill,omitempty" jsonschema:"Optional project research skill name"`
	Law      string   `json:"law,omitempty" jsonschema:"Korean statute name; requires article"`
	Article  string   `json:"article,omitempty" jsonschema:"Statute article number; requires law"`
}

type response struct {
	Draft  string `json:"draft"`
	SHA256 string `json:"sha256"`
}

var bundleLock sync.Mutex

func prepare(ctx context.Context) error {
	bundleLock.Lock()
	defer bundleLock.Unlock()
	name := fmt.Sprintf("zcopilot_%s_%s.go", runtime.GOOS, runtime.GOARCH)
	if _, err := os.Stat(name); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	cmd := exec.CommandContext(ctx, "go", "tool", "bundler")
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func draft(ctx context.Context, _ *mcp.CallToolRequest, r request) (*mcp.CallToolResult, response, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	if strings.TrimSpace(r.Question) == "" || (r.Law == "") != (r.Article == "") {
		return nil, response{}, errors.New("provide a question and pair law with article")
	}
	if err := prepare(ctx); err != nil {
		return nil, response{}, fmt.Errorf("prepare Copilot runtime: %w", err)
	}
	args := []string{"run", ".", "-skill", r.Skill, "-law", r.Law, "-article", r.Article}
	for _, source := range r.Sources {
		args = append(args, "-source", source)
	}
	// Keep the question a single positional argument, even for "save" or "wiki".
	args = append(args, "--", r.Question)
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, response{}, fmt.Errorf("team failed; check runtime diagnostics: %w", err)
	}
	return nil, response{string(out), fmt.Sprintf("%x", sha256.Sum256(out))}, nil
}

func main() {
	server := mcp.NewServer(&mcp.Implementation{Name: "civic", Version: "1"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "draft", Description: "Run the Korean civic research team. Creates a local draft only. Never saves to the wiki or commits."}, draft)
	if err := server.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		log.Fatal(err)
	}
}
