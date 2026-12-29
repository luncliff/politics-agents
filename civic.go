package main

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type request struct {
	Question string   `json:"question" jsonschema:"Task and requested output format in Korean"`
	Input    string   `json:"input,omitempty" jsonschema:"Text to transform or review, not evidence"`
	Sources  []string `json:"sources,omitempty" jsonschema:"Reviewed public Markdown filenames from the results directory"`
	Skill    string   `json:"skill,omitempty" jsonschema:"Optional project skill for analysis or writing"`
	Law      string   `json:"law,omitempty" jsonschema:"Korean statute name; requires article"`
	Article  string   `json:"article,omitempty" jsonschema:"Statute article number; requires law"`
}

func (r request) validate() error {
	if strings.TrimSpace(r.Question) == "" || (r.Law == "") != (r.Article == "") {
		return errors.New("provide a question and pair law with article")
	}
	return nil
}

type response struct {
	Draft  string `json:"draft"`
	SHA256 string `json:"sha256"`
}

func (a application) server() *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "civic", Version: "1"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "draft", Description: "Answer, create, revise or review in Korean. Saves a local draft only. Never writes to the wiki or commits."}, a.draft)
	return server
}

func (a application) draft(ctx context.Context, _ *mcp.CallToolRequest, r request) (*mcp.CallToolResult, response, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	task, err := prepare(ctx, r)
	if err != nil {
		return nil, response{}, err
	}
	data, err := a.run(ctx, task)
	if err != nil {
		return nil, response{}, err
	}
	id := checksum(data)
	path := filepath.Join(".copilot", "drafts", id+".md")
	if err := cache(path, data); err != nil {
		return nil, response{}, err
	}
	slog.InfoContext(ctx, "draft", "path", path)
	return nil, response{Draft: string(data), SHA256: id}, nil
}
