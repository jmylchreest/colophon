package publish

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/jmylchreest/colophon/internal/publish/compat"
	"github.com/jmylchreest/colophon/internal/retry"
)

// VerifyAssets checks the public read path independently of the upload credentials.
// Include unchanged files so a broken domain cannot pass on a no-op deploy.
func VerifyAssets(ctx context.Context, tree fs.FS, assetURL func(string) string) (int, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	client := &http.Client{Timeout: 10 * time.Second}
	jobs := make(chan string)
	var workers sync.WaitGroup
	for range 4 {
		workers.Go(func() {
			for raw := range jobs {
				if err := checkAsset(ctx, client, raw); err != nil {
					cancel(err)
					return
				}
			}
		})
	}
	count := 0
	err := fs.WalkDir(tree, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || name == compat.Path {
			return err
		}
		raw := assetURL(name)
		if raw == "" {
			return fmt.Errorf("no public URL for routed asset %s", name)
		}
		select {
		case <-ctx.Done():
			return context.Cause(ctx)
		case jobs <- raw:
			count++
			return nil
		}
	})
	if err != nil {
		cancel(err)
	}
	close(jobs)
	workers.Wait()
	if err := context.Cause(ctx); err != nil {
		return 0, err
	}
	return count, nil
}

func checkAsset(ctx context.Context, client *http.Client, raw string) error {
	// Cap the overall wait even if the CDN sends a long Retry-After.
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil || req.URL.User != nil || req.URL.Hostname() == "" || (req.URL.Scheme != "https" && req.URL.Scheme != "http") {
		return fmt.Errorf("public asset URL must use HTTP or HTTPS without credentials")
	}
	// A small GET exercises the reader's path even on hosts that reject HEAD.
	req.Header.Set("Range", "bytes=0-511")
	policy := retry.Policy{MaxAttempts: 3, Base: time.Second, Max: 3 * time.Second}
	err = retry.Do(ctx, policy, func() error {
		resp, err := client.Do(req)
		if err != nil {
			return retry.FromDoErr(err)
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
			err := fmt.Errorf("HTTP %d", resp.StatusCode)
			if resp.StatusCode == http.StatusNotFound {
				return retry.Transient(err)
			}
			return retry.FromStatus(resp.StatusCode, retry.RetryAfter(resp.Header), err)
		}
		sample, err := io.ReadAll(io.LimitReader(resp.Body, 512))
		if err != nil {
			return retry.Transient(fmt.Errorf("read response: %w", err))
		}
		if len(sample) == 0 {
			return fmt.Errorf("empty public response")
		}
		// A CDN may serve a branded error or sign-in page with status 200.
		path := strings.ToLower(req.URL.Path)
		if !strings.HasSuffix(path, ".html") && !strings.HasSuffix(path, ".htm") && strings.HasPrefix(http.DetectContentType(sample), "text/html") {
			return fmt.Errorf("unexpected HTML")
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("GET %s returned %w", raw, err)
	}
	return nil
}
