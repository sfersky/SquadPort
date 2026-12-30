// The installer runs this program only in its private staging directory.
package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"squadport/internal/payload"
	"time"
)

func get() (io.ReadCloser, error) {
	if len(os.Args) > 1 {
		f, e := os.Open(filepath.Join(os.Args[1], payload.Archive))
		if e == nil {
			return f, nil
		}
	}
	c := http.Client{Timeout: 180 * time.Second, CheckRedirect: func(r *http.Request, prev []*http.Request) error {
		if len(prev) > 5 || r.URL.Scheme != "https" {
			return fmt.Errorf("redirect")
		}
		return nil
	}}
	resp, e := c.Get(payload.URL)
	if e != nil {
		return nil, e
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		return nil, fmt.Errorf("upstream %d", resp.StatusCode)
	}
	return resp.Body, nil
}
func main() {
	// An update can reuse the four unmodified files already installed.
	// Code 20 is distinct from a new download extracted into the staging dir.
	if len(os.Args) == 3 && payload.Verify(os.Args[2]) == nil {
		os.Exit(20)
	}
	f, e := get()
	if e != nil {
		os.Exit(10)
	}
	data, e := io.ReadAll(io.LimitReader(f, 60<<20))
	f.Close()
	if e != nil {
		os.Exit(11)
	}
	path, e := os.Executable()
	if e != nil {
		os.Exit(12)
	}
	if e = payload.Extract(data, filepath.Join(filepath.Dir(path), "network")); e != nil {
		os.Exit(13)
	}
}
