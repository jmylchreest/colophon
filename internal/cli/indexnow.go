package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

type indexPlan struct {
	base, key, state string
	pages            map[string]string
}

func prepareIndex(dir, base, key, state string) (*indexPlan, error) {
	if !regexp.MustCompile("^[a-zA-Z0-9_-]{8,128}$").MatchString(key) {
		return nil, fmt.Errorf("invalid indexnow_key")
	}
	p := &indexPlan{strings.TrimRight(base, "/") + "/", key, state, map[string]string{}}
	home, err := visitSitemap(dir, func(loc string, page []byte) { p.pages[loc] = fmt.Sprintf("%x", sha256.Sum256(page)) })
	if err != nil {
		return nil, err
	}
	if home != p.base {
		return nil, fmt.Errorf("IndexNow base URL does not match sitemap root %q", home)
	}
	f, err := os.OpenFile(filepath.Join(dir, key+".txt"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return nil, err
	}
	_, err = f.WriteString(key)
	closeErr := f.Close()
	if err != nil {
		return nil, err
	}
	return p, closeErr
}

// Notify only after the page host has accepted the deployment. Retain the
// previous snapshot on failure so the next publish retries outstanding URLs.
func (p *indexPlan) notify(ctx context.Context, endpoint string) (int, error) {
	var old map[string]string
	if data, err := os.ReadFile(p.state); err == nil {
		if json.Unmarshal(data, &old) != nil {
			old = nil
		}
	}
	var urls []string
	for loc, sum := range p.pages {
		if old[loc] != sum {
			urls = append(urls, loc)
		}
	}
	for loc := range old {
		if strings.HasPrefix(loc, p.base) && p.pages[loc] == "" {
			urls = append(urls, loc)
		}
	}
	if len(urls) == 0 {
		return 0, nil
	}
	slices.Sort(urls)
	u, _ := url.Parse(p.base)
	client := http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for batch := range slices.Chunk(urls, 10000) {
		payload, err := json.Marshal(map[string]any{"host": u.Hostname(), "key": p.key, "keyLocation": p.base + p.key + ".txt", "urlList": batch})
		if err != nil {
			return 0, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
		if err != nil {
			return 0, err
		}
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
		res, err := client.Do(req)
		if err != nil {
			return 0, err
		}
		_ = res.Body.Close()
		if res.StatusCode != 200 && res.StatusCode != 202 {
			return 0, fmt.Errorf("IndexNow: %s", res.Status)
		}
	}
	return len(urls), writePublishJSON(p.state, p.pages)
}
