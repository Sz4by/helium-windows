package main

import (
	_ "embed"
	"encoding/json"
	"net/http"
	"sync"
)

//go:embed panel.html
var panelHTML []byte

// gxServer serves the sidebar panel's config API on 127.0.0.1 only
// (never shown in the UI) and applies every saved change through
// the apply callback (Job Object limits on Windows). Settings
// persist in Profile/gx.json.
type gxServer struct {
	profile string
	apply   func(GXConfig)
	mu      sync.Mutex
	cfg     GXConfig
}

func newGXServer(profile string, apply func(GXConfig)) *gxServer {
	return &gxServer{profile: profile, apply: apply, cfg: loadGXConfig(profile)}
}

func (s *gxServer) config() GXConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg
}

func (s *gxServer) set(c GXConfig) GXConfig {
	c = clampGX(c)
	s.mu.Lock()
	s.cfg = c
	s.mu.Unlock()
	_ = saveGXConfig(s.profile, c)
	if s.apply != nil {
		s.apply(c)
	}
	return c
}

func (s *gxServer) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(panelHTML)
	})
	mux.HandleFunc("/api/config", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			var c GXConfig
			if json.NewDecoder(r.Body).Decode(&c) != nil {
				http.Error(w, "hibás kérés", http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(s.set(c))
			return
		}
		_ = json.NewEncoder(w).Encode(s.config())
	})
	mux.HandleFunc("/api/reset", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "csak POST", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(s.set(defaultGXConfig()))
	})
	return mux
}
