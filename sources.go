package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var (
	kst         = time.FixedZone("KST", 9*3600)
	identifier  = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	hashPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)
)

type source struct {
	Label       string `json:"label"`
	URL         string `json:"source_url"`
	CollectedAt string `json:"collected_at"`
	Hash        string `json:"content_sha256"`
	Text        string `json:"text"`
}

func checksum(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

func writeNew(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}

func cache(path string, data []byte) error {
	err := writeNew(path, data)
	if errors.Is(err, os.ErrExist) {
		old, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if bytes.Equal(old, data) {
			return nil
		}
	}
	return err
}

func loadSource(name string) (source, error) {
	if !filepath.IsLocal(name) || filepath.Base(name) != name || filepath.Ext(name) != ".md" {
		return source{}, errors.New("expected a Markdown filename in the results directory")
	}
	root, err := os.OpenRoot("보관함/결과")
	if err != nil {
		return source{}, err
	}
	defer root.Close()
	data, err := root.ReadFile(name)
	if err != nil {
		return source{}, err
	}
	content := strings.ReplaceAll(string(data), "\r\n", "\n")
	header, body, ok := strings.Cut(content, "\n---\n")
	if !ok || !strings.HasPrefix(header, "---\n") || strings.TrimSpace(body) == "" || len(body) > 100000 {
		return source{}, errors.New("expected frontmatter and 1–100000 bytes of evidence")
	}
	fields := map[string]string{}
	for line := range strings.SplitSeq(header, "\n") {
		key, value, ok := strings.Cut(line, ":")
		if ok {
			fields[key] = strings.Trim(strings.TrimSpace(value), `"'`)
		}
	}
	s := source{name, fields["source_url"], fields["collected_at"], fields["content_sha256"], body}
	u, err := url.Parse(s.URL)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || strings.ContainsAny(s.URL, "<> \t") || !hashPattern.MatchString(s.Hash) {
		return source{}, errors.New("invalid source URL or SHA-256")
	}
	if _, err := time.Parse(time.RFC3339, s.CollectedAt); err != nil || !strings.HasSuffix(s.CollectedAt, "+09:00") {
		return source{}, errors.New("invalid KST collection date")
	}
	return s, nil
}

func prepare(ctx context.Context, r request) (*assignment, error) {
	if err := r.validate(); err != nil {
		return nil, err
	}
	location, err := os.ReadFile("location.txt")
	if err != nil {
		return nil, err
	}
	task := &assignment{
		Question: r.Question, Input: r.Input, Location: strings.TrimSpace(string(location)),
		Skill: r.Skill, Law: r.Law, Article: r.Article, Sources: []source{},
	}
	if r.Skill != "" {
		if !identifier.MatchString(r.Skill) || r.Skill == "team" {
			return nil, errors.New("invalid project skill")
		}
		task.guide, err = instructions(filepath.Join(".agents", "skills", r.Skill, "SKILL.md"))
		if err != nil {
			return nil, err
		}
	}
	for _, name := range r.Sources {
		s, err := loadSource(name)
		if err != nil {
			return nil, err
		}
		task.Sources = append(task.Sources, s)
	}
	if r.Law != "" {
		if strings.ContainsAny(r.Law+r.Article, `/\<>?#:`+"\r\n") {
			return nil, errors.New("invalid law or article")
		}
		s, err := article(ctx, r.Law, r.Article)
		if err != nil {
			return nil, err
		}
		task.Sources = append(task.Sources, s)
	}
	task.Prior, err = lookupWiki(ctx, r.Question)
	if err != nil {
		return nil, err
	}
	return task, nil
}
