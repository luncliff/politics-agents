// Package archive preserves original downloads for the minutes and panel commands.
package archive

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

type Metadata struct {
	URL         string `json:"source_url"`
	CollectedAt string `json:"collected_at"`
	Hash        string `json:"content_sha256"`
}

// Link only complete downloads into the immutable archive, never replacing a file.
func Store(path, url string, data io.Reader) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, hash), data)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	if n == 0 {
		return errors.New("empty response")
	}
	m := Metadata{url, time.Now().In(time.FixedZone("KST", 9*3600)).Format(time.RFC3339), fmt.Sprintf("%x", hash.Sum(nil))}
	if err := os.Link(f.Name(), path); err != nil {
		if !errors.Is(err, os.ErrExist) {
			return err
		}
		old, readErr := Read(path)
		if readErr != nil {
			return readErr
		}
		if old.Hash != m.Hash || old.URL != url {
			return fmt.Errorf("archive conflict: %s", path)
		}
		return nil
	}
	sidecar, err := os.OpenFile(path+".meta.json", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	return errors.Join(json.NewEncoder(sidecar).Encode(m), sidecar.Close())
}

func Read(path string) (Metadata, error) {
	var m Metadata
	data, err := os.ReadFile(path + ".meta.json")
	if err != nil {
		return m, err
	}
	var record struct {
		Metadata
		LegacyHash string `json:"sha256"`
	}
	if err := json.Unmarshal(data, &record); err != nil {
		return m, err
	}
	m = record.Metadata
	if m.Hash == "" {
		m.Hash = record.LegacyHash
	}
	if m.URL == "" || m.CollectedAt == "" || len(m.Hash) != 64 {
		return m, fmt.Errorf("incomplete metadata for %s", path)
	}
	return m, nil
}
