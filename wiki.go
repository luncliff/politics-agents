package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	wikiURL  = "https://raw.githubusercontent.com/microsoft/llmwiki/504891fae83f796ecf3ab295413dc125c61d8d02/plugin/server/llmwiki-mcp.cjs"
	wikiHash = "8f48e94c9177260a1f6802eebc7065bd32b3eac1e18d95e15bde565e0f9bbfa3"
)

func wikiCommand(ctx context.Context) (*exec.Cmd, error) {
	path := filepath.Join(".cache", "wiki", "llmwiki-mcp.cjs")
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, wikiURL, nil)
		if err != nil {
			return nil, err
		}
		resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("LLM Wiki: %s", resp.Status)
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if err != nil {
			return nil, err
		}
		if checksum(data) != wikiHash {
			return nil, errors.New("downloaded LLM Wiki checksum mismatch")
		}
		if err := writeNew(path, data); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if checksum(data) != wikiHash {
		return nil, errors.New("cached LLM Wiki checksum mismatch")
	}
	return exec.CommandContext(ctx, "node", path), nil
}

func openWiki(ctx context.Context, tool string) (*mcp.ClientSession, error) {
	root, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	cmd, err := wikiCommand(ctx)
	if err != nil {
		return nil, err
	}
	s, err := connect(ctx, cmd)
	if err != nil {
		return nil, err
	}
	if _, err := call(ctx, s, tool, map[string]string{"path": root}); err != nil {
		return nil, errors.Join(err, s.Close())
	}
	return s, nil
}

type wikiPage struct {
	Path  string `json:"path"`
	Title string `json:"title"`
	Body  string `json:"body"`
}

func lookupWiki(ctx context.Context, query string) (*wikiPage, error) {
	dir, err := os.Stat(filepath.Join(".wiki", "wiki"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !dir.IsDir() {
		return nil, errors.New("expected a wiki directory")
	}
	s, err := openWiki(ctx, "wiki_open")
	if err != nil {
		return nil, err
	}
	defer s.Close()
	raw, err := call(ctx, s, "wiki_query", map[string]string{"query": query})
	if err != nil {
		return nil, err
	}
	var hits struct {
		Results []struct{ Path, Title string }
	}
	if err := json.Unmarshal([]byte(raw), &hits); err != nil {
		return nil, fmt.Errorf("wiki_query: %w", err)
	}
	if hits.Results == nil {
		return nil, errors.New("wiki_query: missing results")
	}
	if len(hits.Results) == 0 {
		return nil, nil
	}
	top := hits.Results[0]
	raw, err = call(ctx, s, "wiki_read_page", map[string]string{"path": top.Path})
	if err != nil {
		return nil, err
	}
	var page struct{ Body string }
	if err := json.Unmarshal([]byte(raw), &page); err != nil {
		return nil, fmt.Errorf("wiki_read_page: %w", err)
	}
	if strings.TrimSpace(page.Body) == "" {
		return nil, errors.New("wiki_read_page: missing body")
	}
	return &wikiPage{Path: top.Path, Title: top.Title, Body: page.Body}, nil
}

func save(ctx context.Context, id, title string) error {
	if !hashPattern.MatchString(id) {
		return errors.New("expected the reviewed draft's SHA-256")
	}
	data, err := os.ReadFile(filepath.Join(".copilot", "drafts", id+".md"))
	if err != nil {
		return err
	}
	body := string(data)
	if checksum(data) != id || strings.TrimSpace(body) == "" {
		return errors.New("draft changed or invalid")
	}
	// Index heading-free answers without adding a heading to the approved body.
	if title == "" {
		title, _, _ = strings.Cut(strings.TrimSpace(body), "\n")
		title = fmt.Sprintf("%.100s", strings.TrimPrefix(strings.TrimSuffix(title, "\r"), "# "))
	}
	if strings.TrimSpace(title) == "" || strings.ContainsAny(title, "\r\n") {
		return errors.New("expected a single-line wiki title")
	}
	path := "concepts/" + id + ".md"
	if _, err := os.Lstat(filepath.Join(".wiki", "wiki", path)); !errors.Is(err, os.ErrNotExist) {
		return errors.New("wiki destination already exists or is inaccessible")
	}
	s, err := openWiki(ctx, "wiki_init")
	if err != nil {
		return err
	}
	defer s.Close()
	result, err := call(ctx, s, "wiki_write_page", map[string]string{
		"pagePath": path, "title": title, "type": "concept", "body": body,
	})
	if err != nil {
		return err
	}
	fmt.Println(result)
	return nil
}
