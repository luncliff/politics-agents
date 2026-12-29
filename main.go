package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/url"
	"os"
	"os/signal"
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

func digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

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
		if digest(old) == digest(data) {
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

type report struct {
	Title string
	Facts []struct {
		Text     string
		Source   int
		Evidence string
	}
	Interpretation string
	Limits         string
}

func render(raw string, sources []source) ([]byte, error) {
	var r report
	raw = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(raw), "```json"), "```"))
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		return nil, fmt.Errorf("editor response: %w", err)
	}
	if !regexp.MustCompile(`[가-힣]`).MatchString(r.Title) || strings.ContainsAny(r.Title, "\r\n") ||
		r.Facts == nil || strings.TrimSpace(r.Interpretation) == "" || strings.TrimSpace(r.Limits) == "" || strings.Contains(raw, "://") {
		return nil, errors.New("invalid report structure or unverified URL")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n## 사실\n\n", r.Title)
	if len(r.Facts) == 0 {
		b.WriteString("확인된 사실 없음.\n")
	}
	for _, fact := range r.Facts {
		if fact.Source < 1 || fact.Source > len(sources) || strings.TrimSpace(fact.Text) == "" || strings.ContainsAny(fact.Text, "\r\n") {
			return nil, errors.New("invalid fact or missing source")
		}
		s := sources[fact.Source-1]
		span := strings.TrimSpace(fact.Evidence)
		offset := strings.Index(s.Text, span)
		if len([]rune(span)) < 5 || offset < 0 {
			return nil, fmt.Errorf("evidence does not match source %d", fact.Source)
		}
		line := 1 + strings.Count(s.Text[:offset], "\n")
		fmt.Fprintf(&b, "- %s [근거 %d](<%s>) (본문 %d행)\n", strings.TrimSpace(fact.Text), fact.Source, s.URL, line)
	}
	fmt.Fprintf(&b, "\n## 해석\n\n%s\n\n## 확인 범위\n\n%s\n", r.Interpretation, r.Limits)
	for i, s := range sources {
		fmt.Fprintf(&b, "\n- 근거 %d: %s · <%s> · collected_at: %s · content_sha256: %s\n", i+1, s.Label, s.URL, s.CollectedAt, s.Hash)
	}
	return []byte(b.String()), nil
}

func save(ctx context.Context, id string) error {
	if !hashPattern.MatchString(id) {
		return errors.New("expected the reviewed draft's SHA-256")
	}
	data, err := os.ReadFile(filepath.Join(".copilot", "drafts", id+".md"))
	if err != nil {
		return err
	}
	if digest(data) != id || !strings.HasPrefix(string(data), "# ") {
		return errors.New("draft changed or invalid")
	}
	title, body, _ := strings.Cut(string(data[2:]), "\n")
	path := "concepts/" + id + ".md"
	if _, err := os.Lstat(filepath.Join(".wiki", "wiki", path)); !errors.Is(err, os.ErrNotExist) {
		return errors.New("wiki destination already exists or is inaccessible")
	}
	result, err := wiki(ctx, "wiki_write_page", map[string]string{
		"pagePath": path, "title": title, "type": "concept", "body": body,
	})
	if err != nil {
		return err
	}
	fmt.Println(result)
	return nil
}

func run(ctx context.Context) error {
	var sources []source
	flag.Func("source", "reviewed Markdown filename under 보관함/결과 (repeatable)", func(name string) error {
		s, err := loadSource(name)
		if err == nil {
			sources = append(sources, s)
		}
		return err
	})
	skill := flag.String("skill", "", "research skill name")
	law := flag.String("law", "", "Korean law name")
	number := flag.String("article", "", "article number")
	flag.Parse()
	query := strings.TrimSpace(strings.Join(flag.Args(), " "))
	if len(os.Args) == 2 && os.Args[1] == "wiki" {
		cmd, err := wikiCommand(ctx)
		if err != nil {
			return err
		}
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		return cmd.Run()
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	if len(os.Args) > 1 && os.Args[1] == "save" {
		if flag.NArg() != 2 {
			return errors.New("usage: politics-agents save SHA256")
		}
		return save(ctx, flag.Arg(1))
	}
	if query == "" || (*law == "") != (*number == "") {
		return errors.New("usage: politics-agents [-source file] [-skill name] [-law name -article number] question | save SHA256")
	}
	location, err := os.ReadFile("location.txt")
	if err != nil {
		return err
	}
	if *law != "" {
		if strings.ContainsAny(*law+*number, `/\<>?#:`+"\r\n") {
			return errors.New("invalid law or article")
		}
		s, err := article(ctx, *law, *number)
		if err != nil {
			return err
		}
		sources = append(sources, s)
	}
	var prior string
	if _, err := os.Stat(".wiki/wiki"); err == nil {
		prior, err = wiki(ctx, "wiki_query", map[string]string{"query": query})
		if err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	input, err := json.Marshal(map[string]any{"question": query, "location": strings.TrimSpace(string(location)), "sources": sources, "priorWiki": prior})
	if err != nil {
		return err
	}
	raw, err := research(ctx, string(input), *skill)
	if err != nil {
		return err
	}
	data, err := render(raw, sources)
	if err != nil {
		return err
	}
	id := digest(data)
	path := filepath.Join(".copilot", "drafts", id+".md")
	if err := cache(path, data); err != nil {
		return err
	}
	fmt.Print(string(data))
	fmt.Fprintln(os.Stderr, "draft:", path)
	return nil
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
