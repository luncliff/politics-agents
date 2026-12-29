package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/luncliff/politics-agents/cmd/internal/archive"
	"github.com/parquet-go/parquet-go"
)

const (
	dataset = "nvidia/Nemotron-Personas-Korea"
	dir     = "보관함/다운로드/huggingface.co/datasets/" + dataset
)

type card struct {
	Age        int64  `parquet:"age" json:"age"`
	Sex        string `parquet:"sex" json:"sex"`
	Province   string `parquet:"province" json:"province"`
	District   string `parquet:"district" json:"district"`
	Occupation string `parquet:"occupation" json:"occupation"`
	Family     string `parquet:"family_type" json:"family_type"`
	Education  string `parquet:"education_level" json:"education_level"`
	Persona    string `parquet:"persona" json:"persona"`
}

func get(address string) (io.ReadCloser, error) {
	r, err := (&http.Client{Timeout: 30 * time.Minute}).Get(address)
	if err != nil {
		return nil, err
	}
	if r.StatusCode != http.StatusOK {
		r.Body.Close()
		return nil, fmt.Errorf("%s: %s", address, r.Status)
	}
	return r.Body, nil
}

func fetch() error {
	body, err := get("https://huggingface.co/api/datasets/" + dataset)
	if err != nil {
		return err
	}
	defer body.Close()
	var info struct {
		SHA      string
		Siblings []struct{ RFilename string }
	}
	if err := json.NewDecoder(body).Decode(&info); err != nil {
		return err
	}
	found := false
	for _, file := range info.Siblings {
		name := file.RFilename
		if !strings.HasSuffix(name, ".parquet") {
			continue
		}
		if !fs.ValidPath(name) || strings.Contains(name, `\`) || len(info.SHA) != 40 {
			return errors.New("invalid shard path or revision")
		}
		found = true
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err == nil {
			if _, err := archive.Read(path); err != nil {
				return err
			}
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		time.Sleep(time.Second)
		address := "https://huggingface.co/datasets/" + dataset + "/resolve/" + info.SHA + "/" + name
		body, err := get(address)
		if err != nil {
			return err
		}
		if err := errors.Join(archive.Store(path, address, body), body.Close()); err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, path)
	}
	if !found {
		return errors.New("no Parquet shards")
	}
	return nil
}

func sample(paths []string, location string, size int, seed uint64) ([]card, error) {
	rng := rand.New(rand.NewPCG(seed, 1))
	type bucket struct {
		count int
		rows  []card
	}
	groups := map[string]*bucket{}
	var keys []string
	for _, path := range paths {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		r := parquet.NewGenericReader[card](f)
		rows := make([]card, 512)
		for {
			n, err := r.Read(rows)
			for _, c := range rows[:n] {
				if c.Age < 19 || c.Province == "" || c.District == "" {
					continue
				}
				if location != "" && (!strings.Contains(location, c.Province) || !strings.Contains(location, strings.ReplaceAll(c.District, " ", ""))) {
					continue
				}
				key := fmt.Sprintf("%s:%s:%d", c.Province, c.Sex, min(8, max(2, c.Age/10)))
				g := groups[key]
				if g == nil {
					g = &bucket{}
					groups[key] = g
					keys = append(keys, key)
				}
				// Reservoir sampling bounds memory even for million-row shards.
				g.count++
				if len(g.rows) < size {
					g.rows = append(g.rows, c)
				} else if i := rng.IntN(g.count); i < size {
					g.rows[i] = c
				}
			}
			if err != nil {
				if !errors.Is(err, io.EOF) {
					r.Close()
					f.Close()
					return nil, err
				}
				break
			}
		}
		if err := errors.Join(r.Close(), f.Close()); err != nil {
			return nil, err
		}
	}
	rng.Shuffle(len(keys), func(i, j int) { keys[i], keys[j] = keys[j], keys[i] })
	var out []card
	for len(out) < size && len(keys) > 0 {
		for _, key := range keys {
			g := groups[key]
			i := rng.IntN(len(g.rows))
			out = append(out, g.rows[i])
			g.rows = slices.Delete(g.rows, i, i+1)
			if len(out) == size {
				break
			}
		}
		keys = slices.DeleteFunc(keys, func(k string) bool { return len(groups[k].rows) == 0 })
	}
	if len(out) != size {
		return nil, fmt.Errorf("only %d matching records; requested %d", len(out), size)
	}
	return out, nil
}

func run() error {
	download := flag.Bool("fetch", false, "download public dataset shards")
	local := flag.Bool("local", false, "filter by location.txt")
	size := flag.Int("size", 10, "number of cards")
	seed := flag.Uint64("seed", rand.Uint64(), "sampling seed")
	flag.Parse()
	if *download {
		return fetch()
	}
	if *size < 1 || *size > 600 {
		return errors.New("size must be 1–600")
	}
	location := ""
	if *local {
		data, err := os.ReadFile("location.txt")
		if err != nil {
			return err
		}
		location = strings.Join(strings.Fields(string(data)), "")
		if location == "" {
			return errors.New("empty location")
		}
	}
	var paths []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() && filepath.Ext(path) == ".parquet" {
			m, err := archive.Read(path)
			if err != nil {
				return err
			}
			fmt.Fprintln(os.Stderr, m.URL, m.CollectedAt, m.Hash)
			paths = append(paths, path)
		}
		return nil
	})
	if err != nil {
		return err
	}
	rows, err := sample(paths, location, *size, *seed)
	if err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "NVIDIA Nemotron-Personas-Korea (CC BY 4.0), synthetic, seed:", *seed)
	enc := json.NewEncoder(os.Stdout)
	for _, row := range rows {
		if err := enc.Encode(row); err != nil {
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
