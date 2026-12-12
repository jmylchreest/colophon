// Command setup installs a verified Colophon release on an Actions runner.
// It runs as one standard-library source file outside the consumer's module.
package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

const latestReleaseURL = "https://api.github.com/repos/jmylchreest/colophon/releases/latest"

var client = http.Client{Timeout: 2 * time.Minute}

func download(url string, dst io.Writer) error {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	if token := os.Getenv("COLOPHON_RELEASE_TOKEN"); url == latestReleaseURL && token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", url, resp.Status)
	}
	_, err = io.Copy(dst, resp.Body)
	return err
}

func releaseTag(tag string) (string, error) {
	if tag == "latest" {
		var body bytes.Buffer
		if err := download(latestReleaseURL, &body); err != nil {
			return "", err
		}
		var release struct {
			Tag        string `json:"tag_name"`
			Draft      bool   `json:"draft"`
			Prerelease bool   `json:"prerelease"`
		}
		if err := json.Unmarshal(body.Bytes(), &release); err != nil {
			return "", err
		}
		if release.Draft || release.Prerelease {
			return "", fmt.Errorf("expected a stable release")
		}
		tag = release.Tag
	}
	if !regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`).MatchString(tag) {
		return "", fmt.Errorf("expected latest or a stable release tag, got %q", tag)
	}
	return tag, nil
}

func verify(manifest, archive, digest string) error {
	pattern := regexp.MustCompile(`(?m)^([[:xdigit:]]{64}) [ *]` + regexp.QuoteMeta(archive) + `\r?$`)
	matches := pattern.FindAllStringSubmatch(manifest, 2)
	if len(matches) != 1 || !strings.EqualFold(matches[0][1], digest) {
		return fmt.Errorf("missing, ambiguous or mismatched SHA-256 for %s", archive)
	}
	return nil
}

// Only copy the expected regular file. Archive paths never become output paths.
func extract(src *os.File, name string, dst io.Writer) error {
	if name == "colophon.exe" {
		info, err := src.Stat()
		if err != nil {
			return err
		}
		z, err := zip.NewReader(src, info.Size())
		if err != nil {
			return err
		}
		for _, f := range z.File {
			if f.Name != name || !f.Mode().IsRegular() {
				continue
			}
			r, err := f.Open()
			if err != nil {
				return err
			}
			defer func() { _ = r.Close() }()
			_, err = io.Copy(dst, r)
			return err
		}
	} else {
		if _, err := src.Seek(0, io.SeekStart); err != nil {
			return err
		}
		gz, err := gzip.NewReader(src)
		if err != nil {
			return err
		}
		defer func() { _ = gz.Close() }()
		tr := tar.NewReader(gz)
		for {
			h, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return err
			}
			if h.Name == name && h.Typeflag == tar.TypeReg {
				_, err = io.Copy(dst, tr)
				return err
			}
		}
	}
	return fmt.Errorf("archive does not contain regular file %s", name)
}

func install() error {
	tag, err := releaseTag(os.Getenv("COLOPHON_VERSION"))
	if err != nil {
		return err
	}
	name, ext := "colophon", "tar.gz"
	if runtime.GOOS == "windows" {
		name, ext = "colophon.exe", "zip"
	}
	archive := fmt.Sprintf("colophon_%s_%s_%s.%s", tag[1:], runtime.GOOS, runtime.GOARCH, ext)
	base := "https://github.com/jmylchreest/colophon/releases/download/" + tag + "/"
	var manifest strings.Builder
	if err = download(base+"checksums.txt", &manifest); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(os.Getenv("RUNNER_TEMP"), "colophon-archive-*")
	if err != nil {
		return err
	}
	defer func() { _ = tmp.Close(); _ = os.Remove(tmp.Name()) }()
	hash := sha256.New()
	if err = download(base+archive, io.MultiWriter(tmp, hash)); err != nil {
		return err
	}
	if err = verify(manifest.String(), archive, fmt.Sprintf("%x", hash.Sum(nil))); err != nil {
		return err
	}

	dir, err := os.MkdirTemp(os.Getenv("RUNNER_TEMP"), "colophon-bin-*")
	if err != nil {
		return err
	}
	installed := false
	defer func() {
		if !installed {
			_ = os.RemoveAll(dir)
		}
	}()
	binary, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0755)
	if err != nil {
		return err
	}
	extractErr := extract(tmp, name, binary)
	closeErr := binary.Close()
	if extractErr != nil {
		return extractErr
	}
	if closeErr != nil {
		return closeErr
	}
	path, err := os.OpenFile(os.Getenv("GITHUB_PATH"), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0600)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(path, dir)
	closeErr = path.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	installed = true
	fmt.Printf("Installed Colophon %s (%s/%s)\n", tag, runtime.GOOS, runtime.GOARCH)
	return nil
}

func main() {
	if err := install(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
