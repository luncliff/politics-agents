package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/luncliff/politics-agents/cmd/internal/archive"
	"github.com/temoto/robotstxt"
)

const origin = "https://www.sncouncil.go.kr"

var detail = regexp.MustCompile(`^https://www\.sncouncil\.go\.kr/record/recordView\.do\?key=([a-f0-9]{1,256})$`)

func collect(parent context.Context, address, key string) error {
	ctx, cancel := context.WithTimeout(parent, 40*time.Second)
	defer cancel()
	if err := chromedp.Do(ctx, chromedp.Navigate(address), chromedp.WaitVisible("#canvas")); err != nil {
		return err
	}
	text, err := chromedp.Run(ctx, chromedp.Poll[string](`document.querySelector('#canvas').innerText.trim().length > 100 && document.querySelector('#canvas').innerText`))
	if err != nil {
		return err
	}
	location, err := chromedp.Run(ctx, chromedp.Location())
	if err != nil {
		return err
	}
	if location != address || len([]rune(strings.TrimSpace(text))) <= 100 {
		return fmt.Errorf("unexpected page for %s", key)
	}
	path := filepath.Join("보관함", "다운로드", "www.sncouncil.go.kr", key+".txt")
	if err := archive.Store(path, address, strings.NewReader(text)); err != nil {
		return err
	}
	fmt.Println(path)
	return nil
}

func run() error {
	if len(os.Args) != 2 {
		return fmt.Errorf("usage: minutes records.jsonl")
	}
	f, err := os.Open(os.Args[1])
	if err != nil {
		return err
	}
	defer f.Close()
	var records []string
	seen := map[string]bool{}
	scan := bufio.NewScanner(f)
	for scan.Scan() {
		var r struct{ URL string }
		if err := json.Unmarshal(scan.Bytes(), &r); err != nil || !detail.MatchString(r.URL) {
			return fmt.Errorf("invalid council record URL")
		}
		if !seen[r.URL] {
			records = append(records, r.URL)
			seen[r.URL] = true
		}
	}
	if err := scan.Err(); err != nil {
		return err
	}
	if len(records) == 0 {
		return fmt.Errorf("no council records")
	}
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Get(origin + "/robots.txt")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("robots.txt: %s", resp.Status)
	}
	rules, err := robotstxt.FromResponse(resp)
	if err != nil {
		return err
	}
	ctx, cancel := chromedp.NewContext(context.Background())
	defer cancel()
	if err := chromedp.Do(ctx); err != nil {
		return err
	}
	for _, address := range records {
		if !rules.TestAgent(strings.TrimPrefix(address, origin), "*") {
			return fmt.Errorf("robots.txt denies %s", address)
		}
		time.Sleep(time.Second)
		if err := collect(ctx, address, detail.FindStringSubmatch(address)[1]); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
