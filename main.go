package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func run(ctx context.Context) error {
	var r request
	flag.Func("source", "reviewed Markdown filename under 보관함/결과 (repeatable)", func(name string) error {
		r.Sources = append(r.Sources, name)
		return nil
	})
	flag.StringVar(&r.Input, "input", "", "text to revise or review")
	flag.StringVar(&r.Skill, "skill", "", "analysis or writing skill name")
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
		if flag.NArg() < 2 || flag.NArg() > 3 {
			return errors.New("usage: politics-agents save SHA256 [TITLE]")
		}
		ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()
		return save(ctx, flag.Arg(1), flag.Arg(2))
	}
	app := newApplication(nil)
	if len(os.Args) == 2 && os.Args[1] == "civic" {
		err := app.server().Run(ctx, &mcp.StdioTransport{})
		return errors.Join(err, app.close())
	}
	_, out, err := app.draft(ctx, nil, r)
	if err = errors.Join(err, app.close()); err != nil {
		return err
	}
	fmt.Print(out.Draft)
	return nil
}

type application chan *workflow

func newApplication(w *workflow) application {
	a := make(application, 1)
	a <- w
	return a
}

func (a application) close() error {
	w, ok := <-a
	if !ok {
		return nil
	}
	close(a)
	if w == nil {
		return nil
	}
	return w.close()
}

// A request owns the sessions from first startup through the last revision.
func (a application) run(ctx context.Context, task *assignment) ([]byte, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case w, ok := <-a:
		if !ok {
			return nil, errors.New("application closed")
		}
		defer func() { a <- w }()
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if w == nil {
			runtime, err := startRuntime(ctx)
			if err != nil {
				return nil, err
			}
			w = newWorkflow(runtime)
		}
		return w.run(ctx, task)
	}
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
