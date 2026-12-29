package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/luncliff/politics-agents/internal/civic"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var (
	kst         = time.FixedZone("KST", 9*3600)
	identifier  = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	hashPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)
	koreanTitle = regexp.MustCompile(`[가-힣]`)
)

type source struct {
	Label       string `json:"label"`
	URL         string `json:"source_url"`
	CollectedAt string `json:"collected_at"`
	Hash        string `json:"content_sha256"`
	Text        string `json:"text"`
}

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

func stripFence(raw string) string {
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(raw), "```json"), "```"))
}

func parseReport(raw string) (report, error) {
	var r report
	raw = stripFence(raw)
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		return r, fmt.Errorf("editor response: %w", err)
	}
	if !koreanTitle.MatchString(r.Title) || strings.ContainsAny(r.Title, "\r\n") ||
		r.Facts == nil || strings.TrimSpace(r.Interpretation) == "" || strings.TrimSpace(r.Limits) == "" || strings.Contains(raw, "://") {
		return r, errors.New("invalid report structure or unverified URL")
	}
	return r, nil
}

func (r report) markdown(sources []source) ([]byte, error) {
	var b bytes.Buffer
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
	return b.Bytes(), nil
}

func save(ctx context.Context, id string) error {
	if !hashPattern.MatchString(id) {
		return errors.New("expected the reviewed draft's SHA-256")
	}
	data, err := os.ReadFile(filepath.Join(".copilot", "drafts", id+".md"))
	if err != nil {
		return err
	}
	if civic.Digest(data) != id || !bytes.HasPrefix(data, []byte("# ")) {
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
	var r civic.Request
	flag.Func("source", "reviewed Markdown filename under 보관함/결과 (repeatable)", func(name string) error {
		r.Sources = append(r.Sources, name)
		return nil
	})
	flag.StringVar(&r.Skill, "skill", "", "research skill name")
	flag.StringVar(&r.Law, "law", "", "Korean law name")
	flag.StringVar(&r.Article, "article", "", "article number")
	flag.Parse()
	r.Question = strings.TrimSpace(strings.Join(flag.Args(), " "))
	if len(os.Args) == 2 && os.Args[1] == "wiki" {
		cmd, err := wikiCommand(ctx)
		if err != nil {
			return err
		}
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		return cmd.Run()
	}
	if len(os.Args) > 1 && os.Args[1] == "save" {
		if flag.NArg() != 2 {
			return errors.New("usage: politics-agents save SHA256")
		}
		ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()
		return save(ctx, flag.Arg(1))
	}
	app := newApplication(nil)
	if len(os.Args) == 2 && os.Args[1] == "civic" {
		err := civic.Serve(ctx, app.draft)
		return errors.Join(err, app.close())
	}
	_, out, err := app.draft(ctx, nil, r)
	if err = errors.Join(err, app.close()); err != nil {
		return err
	}
	fmt.Print(out.Draft)
	return nil
}

func prepare(ctx context.Context, r civic.Request) (*assignment, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	location, err := os.ReadFile("location.txt")
	if err != nil {
		return nil, err
	}
	task := &assignment{Question: r.Question, Location: strings.TrimSpace(string(location)), Skill: r.Skill, Law: r.Law, Article: r.Article, Sources: []source{}}
	if r.Skill != "" {
		if !identifier.MatchString(r.Skill) || r.Skill == "team" {
			return nil, errors.New("invalid research skill")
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
	if _, err := os.Stat(".wiki/wiki"); err == nil {
		task.Prior, err = wiki(ctx, "wiki_query", map[string]string{"query": r.Question})
		if err != nil {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return task, nil
}

type application chan *orchestrator

func newApplication(o *orchestrator) application {
	a := make(application, 1)
	a <- o
	return a
}

func (a application) close() error {
	o, ok := <-a
	if !ok {
		return nil
	}
	close(a)
	if o == nil {
		return nil
	}
	return o.close()
}

// A request owns the coordinator from first startup through the last revision.
func (a application) run(ctx context.Context, task *assignment) ([]byte, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case o, ok := <-a:
		if !ok {
			return nil, errors.New("application closed")
		}
		defer func() { a <- o }()
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if o == nil {
			runtime, err := startRuntime(ctx)
			if err != nil {
				return nil, err
			}
			o = newOrchestrator(runtime)
		}
		return o.run(ctx, task)
	}
}

func (a application) draft(ctx context.Context, _ *mcp.CallToolRequest, r civic.Request) (*mcp.CallToolResult, civic.Response, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	var out civic.Response
	task, err := prepare(ctx, r)
	if err != nil {
		return nil, out, err
	}
	data, err := a.run(ctx, task)
	if err != nil {
		return nil, out, err
	}
	id := civic.Digest(data)
	path := filepath.Join(".copilot", "drafts", id+".md")
	if err := cache(path, data); err != nil {
		return nil, out, err
	}
	slog.InfoContext(ctx, "draft", "path", path)
	return nil, civic.Response{Draft: string(data), SHA256: id}, nil
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
