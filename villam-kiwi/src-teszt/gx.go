package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// GXConfig is the Opera GX-style resource control settings for the
// VANTA Teszt variant only. 0 means unlimited for RAM/network;
// CpuPercent 100 means unlimited.
type GXConfig struct {
	Enabled    bool `json:"enabled"`
	RamMB      int  `json:"ram_mb"`
	CpuPercent int  `json:"cpu_percent"`
	NetMbps    int  `json:"net_mbps"`
	Gaming     bool `json:"gaming"`
}

func defaultGXConfig() GXConfig {
	return GXConfig{Enabled: true, RamMB: 0, CpuPercent: 100, NetMbps: 0, Gaming: false}
}

// gamingGXConfig is the one-click gaming preset: modest RAM cap,
// half CPU, network untouched (games need bandwidth too), plus the
// aggressive Memory Saver prefs applied by the launcher.
func gamingGXConfig() GXConfig {
	return GXConfig{Enabled: true, RamMB: 2048, CpuPercent: 50, NetMbps: 0, Gaming: true}
}

func clampGX(c GXConfig) GXConfig {
	if c.RamMB < 0 {
		c.RamMB = 0
	}
	if c.RamMB > 16384 {
		c.RamMB = 16384
	}
	if c.CpuPercent < 10 {
		c.CpuPercent = 10
	}
	if c.CpuPercent > 100 {
		c.CpuPercent = 100
	}
	if c.NetMbps < 0 {
		c.NetMbps = 0
	}
	if c.NetMbps > 1000 {
		c.NetMbps = 1000
	}
	return c
}

// gxWarnings returns Hungarian warnings for dangerously tight
// limits (tabs may crash / pages may crawl).
func gxWarnings(c GXConfig) []string {
	var w []string
	if !c.Enabled {
		return w
	}
	if c.RamMB > 0 && c.RamMB < 1024 {
		w = append(w, "A RAM korlát nagyon szűk: fülek összeomolhatnak. Ajánlott legalább 1024 MB.")
	}
	if c.CpuPercent < 25 {
		w = append(w, "A CPU korlát nagyon szűk: az oldalak lassúak lesznek. Ajánlott legalább 25%.")
	}
	if c.NetMbps > 0 && c.NetMbps < 2 {
		w = append(w, "A hálózat korlát nagyon szűk: videók akadozhatnak.")
	}
	return w
}

func gxConfigPath(profile string) string {
	return filepath.Join(profile, "gx.json")
}

func loadGXConfig(profile string) GXConfig {
	data, err := os.ReadFile(gxConfigPath(profile))
	if err != nil {
		return defaultGXConfig()
	}
	c := defaultGXConfig()
	if json.Unmarshal(data, &c) != nil {
		return defaultGXConfig()
	}
	return clampGX(c)
}

func saveGXConfig(profile string, c GXConfig) error {
	c = clampGX(c)
	if err := os.MkdirAll(profile, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", " ")
	if err != nil {
		return err
	}
	tmp := gxConfigPath(profile) + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, gxConfigPath(profile))
}
