package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writePrefs(t *testing.T, profile, content string) string {
	t.Helper()
	dir := filepath.Join(profile, "Default")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "Preferences")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func readPrefs(t *testing.T, path string) map[string]interface{} {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]interface{}
	if json.Unmarshal(data, &root) != nil {
		t.Fatal("invalid json after sync")
	}
	return root
}

func get(root map[string]interface{}, keys ...string) interface{} {
	cur := interface{}(root)
	for _, k := range keys {
		m, ok := cur.(map[string]interface{})
		if !ok {
			return nil
		}
		cur = m[k]
	}
	return cur
}

// The user's migrated profile: sparse prefs, no search provider,
// no homepage/helium/session, empty theme id. Black frame theme
// forced (user choice 2026-12-20: black frame, blue accent).
func TestSparseProfileGetsDefaults(t *testing.T) {
	profile := t.TempDir()
	path := writePrefs(t, profile, `{
		"browser": {"theme": {"color_scheme2": 2}},
		"extensions": {"theme": {"id": ""}},
		"profile": {"name": ""},
		"big": 13442158366352893
	}`)
	syncProfileDefaults(profile)
	root := readPrefs(t, path)
	checks := []struct {
		keys []string
		want interface{}
	}{
		{[]string{"default_search_provider_data", "template_url_data", "short_name"}, "Google"},
		{[]string{"homepage"}, "https://szaby.pages.dev/"},
		{[]string{"homepage_is_newtabpage"}, false},
		{[]string{"browser", "show_home_button"}, true},
		{[]string{"session", "restore_on_startup"}, float64(5)},
		{[]string{"helium", "browser", "layout"}, float64(0)},
		{[]string{"helium", "browser", "rounded_frame"}, false},
		{[]string{"bookmark_bar", "show_on_all_tabs"}, true},
		{[]string{"ntp", "shortcuts_visible"}, false},
		{[]string{"browser", "check_default_browser"}, false},
		{[]string{"profile", "name"}, "VANTA"},
		{[]string{"extensions", "theme", "id"}, "onoepoolmacfbajgnbkdmlaeaifddmfp"},
		{[]string{"browser", "theme", "is_grayscale2"}, true},
		{[]string{"browser", "theme", "follows_system_colors"}, false},
		{[]string{"webkit", "webprefs", "force_dark_mode_enabled"}, true},
		{[]string{"profile", "content_settings", "exceptions", "popups", "https://mindjart.megnezed.com,*", "setting"}, float64(1)},
	}
	for _, c := range checks {
		if got := get(root, c.keys...); got != c.want {
			t.Errorf("%v = %v, want %v", c.keys, got, c.want)
		}
	}
	if got := get(root, "extensions", "chrome_url_overrides", "newtab"); got != nil {
		t.Errorf("newtab override present, built-in NTP expected: %v", got)
	}
	// Large integer preserved exactly (not float-rounded).
	raw, _ := os.ReadFile(path)
	if !contains(string(raw), "13442158366352893") {
		t.Errorf("large int not preserved: %s", raw)
	}
}

// Deliberate user settings survive; only DuckDuckGo/missing search
// and the black frame theme is forced.
func TestDeliberateSettingsKept(t *testing.T) {
	profile := t.TempDir()
	path := writePrefs(t, profile, `{
		"browser": {"theme": {"color_scheme2": 1}},
		"default_search_provider_data": {"template_url_data": {"short_name": "Bing", "keyword": "bing.com"}},
		"homepage": "https://example.com/",
		"session": {"restore_on_startup": 1},
		"helium": {"browser": {"layout": 3, "rounded_frame": true}},
		"profile": {"name": "Szaby"}
	}`)
	syncProfileDefaults(profile)
	root := readPrefs(t, path)
	if got := get(root, "default_search_provider_data", "template_url_data", "short_name"); got != "Bing" {
		t.Errorf("search overwritten: %v", got)
	}
	if got := get(root, "homepage"); got != "https://example.com/" {
		t.Errorf("homepage overwritten: %v", got)
	}
	if got := get(root, "session", "restore_on_startup"); got != float64(1) {
		t.Errorf("startup overwritten: %v", got)
	}
	if got := get(root, "helium", "browser", "layout"); got != float64(3) {
		t.Errorf("layout overwritten: %v", got)
	}
	if got := get(root, "profile", "name"); got != "Szaby" {
		t.Errorf("profile name overwritten: %v", got)
	}
	// Light appearance: pages stay original.
	if got := get(root, "webkit", "webprefs", "force_dark_mode_enabled"); got != false {
		t.Errorf("light mode force_dark = %v, want false", got)
	}
}

func TestDuckDuckGoReplaced(t *testing.T) {
	profile := t.TempDir()
	path := writePrefs(t, profile, `{
		"default_search_provider_data": {"template_url_data": {"short_name": "DuckDuckGo", "keyword": "duckduckgo.com"}}
	}`)
	syncProfileDefaults(profile)
	root := readPrefs(t, path)
	if got := get(root, "default_search_provider_data", "template_url_data", "short_name"); got != "Google" {
		t.Errorf("DDG not replaced: %v", got)
	}
}

// Second run on an already-synced profile must not rewrite the file.
func TestNoRewriteWhenUnchanged(t *testing.T) {
	profile := t.TempDir()
	path := writePrefs(t, profile, `{"browser": {"theme": {"color_scheme2": 2}}}`)
	syncProfileDefaults(profile)
	before, _ := os.Stat(path)
	time.Sleep(20 * time.Millisecond)
	syncProfileDefaults(profile)
	after, _ := os.Stat(path)
	if !before.ModTime().Equal(after.ModTime()) {
		t.Errorf("file rewritten although nothing changed")
	}
}

// Migrated profile with VantaNTP+VantaTheme disabled, old paths,
// inactive override, white user-colour prefs: sync must repair all
// (native new tab + dead QR fix + grey frame on the user's PC,
// 2026-12-20; black frame chosen instead).
func TestDisabledNtpExtensionRepaired(t *testing.T) {
	profile := filepath.Join(t.TempDir(), "VANTA", "Profile")
	path := writePrefs(t, profile, `{
		"browser": {"theme": {"color_scheme2": 2, "is_grayscale2": false, "user_color2": -1, "color_variant2": 2}},
		"extensions": {
			"theme": {"id": "user_color_theme_id"},
			"chrome_url_overrides": {"newtab": [
				{"active": false, "entry": "chrome-extension://knlffjnejkpglmicabokhnakelcemckg/ntp.html"}
			]},
			"settings": {
				"knlffjnejkpglmicabokhnakelcemckg": {
					"state": 0, "disable_reasons": [1],
					"path": "C:\\Users\\Szaby\\AppData\\Local\\VillamKiwi\\Extensions\\VantaNTP"
				},
				"onoepoolmacfbajgnbkdmlaeaifddmfp": {
					"state": 0, "disable_reasons": [1],
					"path": "C:\\Users\\Szaby\\AppData\\Local\\VillamKiwi\\Extensions\\VantaTheme"
				}
			}
		}
	}`)
	syncProfileDefaults(profile)
	root := readPrefs(t, path)
	base := []string{"extensions", "settings", "knlffjnejkpglmicabokhnakelcemckg"}
	if got := get(root, append(base, "state")...); got != float64(1) {
		t.Errorf("ntp state = %v, want 1", got)
	}
	wantPath := filepath.Join(filepath.Dir(profile), "Extensions", "VantaNTP")
	if got := get(root, append(base, "path")...); got != wantPath {
		t.Errorf("ntp path = %v, want %v", got, wantPath)
	}
	if dr, _ := get(root, append(base, "disable_reasons")...).([]interface{}); len(dr) != 0 {
		t.Errorf("disable_reasons not cleared: %v", dr)
	}
	tbase := []string{"extensions", "settings", "onoepoolmacfbajgnbkdmlaeaifddmfp"}
	if got := get(root, append(tbase, "state")...); got != float64(1) {
		t.Errorf("theme state = %v, want 1", got)
	}
	wantThemePath := filepath.Join(filepath.Dir(profile), "Extensions", "VantaTheme")
	if got := get(root, append(tbase, "path")...); got != wantThemePath {
		t.Errorf("theme path = %v, want %v", got, wantThemePath)
	}
	if got := get(root, "extensions", "theme", "id"); got != "onoepoolmacfbajgnbkdmlaeaifddmfp" {
		t.Errorf("theme id = %v", got)
	}
	if got := get(root, "extensions", "theme", "pack"); got != wantThemePath {
		t.Errorf("theme pack = %v, want %v", got, wantThemePath)
	}
	if got := get(root, "browser", "theme", "user_color2"); got != nil {
		t.Errorf("user_color2 not removed: %v", got)
	}
	if got := get(root, "extensions", "chrome_url_overrides", "newtab"); got != nil {
		t.Errorf("stale newtab override not removed: %v", got)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// Light appearance: no black theme forced, pages stay original,
// sync reports light so the launcher skips VantaTheme. Dark again
// re-forces the black theme (mode switch across restarts).
func TestLightDarkSwitch(t *testing.T) {
	profile := t.TempDir()
	path := writePrefs(t, profile, `{"browser":{"theme":{"color_scheme2":1}},
		"extensions":{"theme":{"id":"onoepoolmacfbajgnbkdmlaeaifddmfp"}}}`)
	if syncProfileDefaults(profile) {
		t.Errorf("light scheme reported dark")
	}
	root := readPrefs(t, path)
	if got := get(root, "extensions", "theme", "id"); got != "" {
		t.Errorf("light theme id = %v, want empty", got)
	}
	if got := get(root, "webkit", "webprefs", "force_dark_mode_enabled"); got != false {
		t.Errorf("light force_dark = %v, want false", got)
	}
	writePrefs(t, profile, `{"browser":{"theme":{"color_scheme2":2}},
		"extensions":{"theme":{"id":""}}}`)
	if !syncProfileDefaults(profile) {
		t.Errorf("dark scheme reported light")
	}
	root = readPrefs(t, path)
	if got := get(root, "extensions", "theme", "id"); got != "onoepoolmacfbajgnbkdmlaeaifddmfp" {
		t.Errorf("dark theme id = %v", got)
	}
	if got := get(root, "webkit", "webprefs", "force_dark_mode_enabled"); got != true {
		t.Errorf("dark force_dark = %v, want true", got)
	}
}

// Audit 2026-12-21: browser writes false for autofill/credentials
// on first run; sync must force them on, enable search
// suggestions, and put own DoH on migrated profiles too.
func TestForcedAutofillAndDns(t *testing.T) {
	profile := t.TempDir()
	path := writePrefs(t, profile, `{
		"credentials_enable_service": false,
		"credentials_enable_autosignin": false,
		"autofill": {"profile_enabled": false},
		"search": {"suggest_enabled": false},
		"dns_over_https": {"mode": "automatic", "templates": ""}
	}`)
	syncProfileDefaults(profile)
	root := readPrefs(t, path)
	for _, keys := range [][]string{
		{"credentials_enable_service"},
		{"credentials_enable_autosignin"},
		{"autofill", "profile_enabled"},
		{"search", "suggest_enabled"},
	} {
		if got := get(root, keys...); got != true {
			t.Errorf("%v = %v, want true", keys, got)
		}
	}
	if got := get(root, "dns_over_https", "mode"); got != "secure" {
		t.Errorf("doh mode = %v, want secure", got)
	}
	if tpl, _ := get(root, "dns_over_https", "templates").(string); tpl == "" {
		t.Errorf("doh templates empty")
	}
	// Deliberate other DoH provider kept, mode secured.
	writePrefs(t, profile, `{"dns_over_https": {"mode": "automatic", "templates": "https://dns.example/dns-query"}}`)
	syncProfileDefaults(profile)
	root = readPrefs(t, path)
	if got := get(root, "dns_over_https", "templates"); got != "https://dns.example/dns-query" {
		t.Errorf("deliberate doh overwritten: %v", got)
	}
	if got := get(root, "dns_over_https", "mode"); got != "secure" {
		t.Errorf("deliberate doh mode = %v, want secure", got)
	}
}
