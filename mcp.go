package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func connect(ctx context.Context, cmd *exec.Cmd) (*mcp.ClientSession, error) {
	client := mcp.NewClient(&mcp.Implementation{Name: "politics-agents", Version: "1"}, nil)
	return client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
}

func call(ctx context.Context, s *mcp.ClientSession, tool string, args map[string]string) (string, error) {
	r, err := s.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		return "", fmt.Errorf("%s: %w", tool, err)
	}
	if len(r.Content) == 0 {
		return "", fmt.Errorf("%s: tool failed or returned no content", tool)
	}
	text, ok := r.Content[0].(*mcp.TextContent)
	if !ok || strings.TrimSpace(text.Text) == "" {
		return "", fmt.Errorf("%s: missing text", tool)
	}
	var envelope struct {
		Kind  string
		Error struct{ Code string }
	}
	if json.Unmarshal([]byte(text.Text), &envelope) == nil && envelope.Kind == "error" {
		return "", fmt.Errorf("%s: %s", tool, envelope.Error.Code)
	}
	if r.IsError {
		return "", fmt.Errorf("%s: tool failed", tool)
	}
	return text.Text, nil
}

func article(ctx context.Context, law, number string) (source, error) {
	var cfg struct {
		MCPServers map[string]struct {
			Command string
			Args    []string
		}
	}
	raw, err := os.ReadFile(".mcp.json")
	if err != nil {
		return source{}, err
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return source{}, err
	}
	server := cfg.MCPServers["legalize-kr"]
	cmd := exec.CommandContext(ctx, server.Command, server.Args...)
	if os.Getenv("LEGALIZE_LOCAL_ROOT") == "" {
		root, err := filepath.Abs("보관함")
		if err != nil {
			return source{}, err
		}
		if _, err := os.Stat(filepath.Join(root, "legalize-kr", ".git")); err == nil {
			cmd.Env = append(os.Environ(), "LEGALIZE_LOCAL_ROOT="+root)
		} else if !errors.Is(err, os.ErrNotExist) {
			return source{}, err
		}
	}
	s, err := connect(ctx, cmd)
	if err != nil {
		return source{}, err
	}
	defer s.Close()
	now := time.Now().In(kst)
	text, err := call(ctx, s, "laws_article", map[string]string{
		"law_name": law, "article_no": number, "date": now.Format(time.DateOnly), "semantic": "시행일자",
	})
	if err != nil {
		return source{}, err
	}
	return articleSource(text, law, number, now)
}

func articleSource(text, law, number string, now time.Time) (source, error) {
	var result struct {
		Kind, Status, Content string
		Version               struct {
			Semantic  string
			Requested string `json:"requested_date"`
			Effective string `json:"enforcement_date"`
		}
		Warnings []struct{ Code string }
		Source   struct {
			URL string `json:"github_url"`
		}
	}
	data := []byte(text)
	if err := json.Unmarshal(data, &result); err != nil {
		return source{}, fmt.Errorf("decode Legalize KR article: %w", err)
	}
	if result.Kind != "laws.article" ||
		result.Status != "active" || result.Content == "" || !strings.HasPrefix(result.Source.URL, "https://github.com/legalize-kr/") {
		return source{}, errors.New("expected an active Legalize KR article with a source link")
	}
	v := result.Version
	if _, err := time.Parse(time.DateOnly, v.Effective); err != nil || v.Semantic != "시행일자" || v.Requested != now.Format(time.DateOnly) {
		return source{}, errors.New("unexpected Legalize KR version or effective date")
	}
	label := fmt.Sprintf("%s %s (기준일 %s, 파일 시행일 %s, 조문별 시행일·경과조치 별도 확인)", law, number, v.Requested, v.Effective)
	for _, warning := range result.Warnings {
		if warning.Code == "LOCAL_SNAPSHOT" {
			label += " · 로컬 복제본 기준, 이후 개정 미확인"
		}
	}
	hash := checksum(data)
	if err := cache(filepath.Join(".copilot", "sources", hash+".json"), data); err != nil {
		return source{}, err
	}
	return source{URL: result.Source.URL, Text: result.Content, CollectedAt: now.Format(time.RFC3339), Hash: hash, Label: label}, nil
}
