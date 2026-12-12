package serve

import (
	"encoding/json"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jmylchreest/colophon/internal/linked"
)

// One private file per listener. A heartbeat bounds stale entries after a
// crash without probing ports or sending requests to unrelated processes.
const heartbeat = 2 * time.Second

type preview struct {
	Public  string
	Address string
	Paths   map[string]string
}

func registryDir(addr net.Addr) string {
	tcp, ok := addr.(*net.TCPAddr)
	if !ok || (!tcp.IP.IsLoopback() && !tcp.IP.IsUnspecified()) {
		return ""
	}
	root, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	dir := filepath.Join(root, "colophon", "previews")
	if os.MkdirAll(dir, 0700) != nil {
		return ""
	}
	return dir
}

func localAddress(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return ""
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return ""
	}
	if ip.IsUnspecified() {
		host = "127.0.0.1"
	} else if !ip.IsLoopback() {
		return ""
	}
	return net.JoinHostPort(host, port)
}

func (s *Server) register() func() {
	if s.registry == "" {
		return func() {}
	}
	file, err := os.CreateTemp(s.registry, "preview-*.json")
	if err != nil {
		return func() {}
	}
	name := file.Name()
	_ = file.Close()
	var last []byte
	update := func() {
		s.mu.RLock()
		entry := preview{Public: strings.TrimRight(s.cfg.Sites[0].BaseURL, "/"), Address: localAddress(s.addr), Paths: map[string]string{}}
		for _, t := range s.targets {
			entry.Paths[t.name] = t.prefix
		}
		s.mu.RUnlock()
		data, err := json.Marshal(entry)
		if err != nil {
			return
		}
		now := time.Now()
		if string(last) == string(data) && os.Chtimes(name, now, now) == nil {
			return
		}
		if os.WriteFile(name, data, 0600) == nil {
			last = data
		}
	}
	update()
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(heartbeat)
		defer tick.Stop()
		for {
			select {
			case <-tick.C:
				update()
			case <-stop:
				return
			}
		}
	}()
	return func() { close(stop); <-done; _ = os.Remove(name) }
}

func (s *Server) previewLinks(remote, env string) linked.Bases {
	links := linked.Bases{}
	s.mu.RLock()
	cfg := s.cfg
	s.mu.RUnlock()
	if s.registry != "" && localAddress(remote) != "" {
		public := strings.TrimRight(cfg.Sites[0].BaseURL, "/")
		files, _ := os.ReadDir(s.registry)
		for _, f := range files {
			if !strings.HasPrefix(f.Name(), "preview-") || !strings.HasSuffix(f.Name(), ".json") || !f.Type().IsRegular() {
				continue
			}
			file := filepath.Join(s.registry, f.Name())
			info, err := f.Info()
			if err != nil || info.Size() > 65536 {
				continue
			}
			if age := time.Since(info.ModTime()); age > 3*heartbeat {
				if age > 24*time.Hour {
					_ = os.Remove(file)
				}
				continue
			}
			data, err := os.ReadFile(file)
			var peer preview
			if err != nil || json.Unmarshal(data, &peer) != nil || peer.Public == public || peer.Paths[env] == "" {
				continue
			}
			addr := localAddress(peer.Address)
			u, err := url.Parse(peer.Public)
			if addr == "" || addr == localAddress(s.addr) || err != nil || u.Host == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
				continue
			}
			if _, exists := links[peer.Public]; exists {
				links[peer.Public] = ""
			} else {
				links[peer.Public] = "http://" + addr + "/" + strings.TrimLeft(peer.Paths[env], "/")
			}
		}
	}
	for _, site := range cfg.LinkedSites {
		if site.Serve == "" {
			continue
		}
		origin := strings.TrimSuffix(site.Origin, "/")
		for root := range links {
			if strings.HasPrefix(root, origin+"/") {
				delete(links, root)
			}
		}
		links[origin] = strings.ReplaceAll(site.Serve, "{environment}", url.PathEscape(env))
	}
	return links
}
