package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGXConfigPersistAndClamp(t *testing.T) {
	dir := t.TempDir()
	c := GXConfig{Enabled: true, RamMB: 2048, CpuPercent: 50, NetMbps: 10, Gaming: true}
	if err := saveGXConfig(dir, c); err != nil {
		t.Fatal(err)
	}
	if got := loadGXConfig(dir); got != c {
		t.Fatalf("persist: %+v != %+v", got, c)
	}
	bad := clampGX(GXConfig{RamMB: -5, CpuPercent: 1, NetMbps: 99999})
	if bad.RamMB != 0 || bad.CpuPercent != 10 || bad.NetMbps != 1000 {
		t.Fatalf("clamp: %+v", bad)
	}
	if len(gxWarnings(GXConfig{Enabled: true, RamMB: 512, CpuPercent: 10, NetMbps: 1})) != 3 {
		t.Fatal("warnings missing for tight limits")
	}
	if len(gxWarnings(defaultGXConfig())) != 0 {
		t.Fatal("defaults must not warn")
	}
}

func TestGXPanelAPI(t *testing.T) {
	dir := t.TempDir()
	var applied []GXConfig
	s := newGXServer(dir, func(c GXConfig) { applied = append(applied, c) })
	h := s.handler()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Erőforrások") {
		t.Fatalf("panel: %d", rec.Code)
	}
	body := strings.NewReader(`{"enabled":true,"ram_mb":1024,"cpu_percent":25,"net_mbps":5,"gaming":false}`)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", "/api/config", body))
	if rec.Code != 200 {
		t.Fatalf("post: %d", rec.Code)
	}
	var got GXConfig
	if json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.RamMB != 1024 || got.CpuPercent != 25 {
		t.Fatalf("post body: %+v", got)
	}
	if len(applied) != 1 || applied[0].NetMbps != 5 {
		t.Fatalf("apply callback: %+v", applied)
	}
	// Restart persistence: a fresh server on the same profile.
	s2 := newGXServer(dir, nil)
	if s2.config().RamMB != 1024 {
		t.Fatalf("restart persist: %+v", s2.config())
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", "/api/reset", nil))
	if loadGXConfig(dir) != defaultGXConfig() {
		t.Fatal("reset did not restore defaults")
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("reset code %d", rec.Code)
	}
}

func TestGamingPreset(t *testing.T) {
	g := gamingGXConfig()
	if !g.Gaming || g.RamMB != 2048 || g.CpuPercent != 50 {
		t.Fatalf("gaming preset: %+v", g)
	}
}
