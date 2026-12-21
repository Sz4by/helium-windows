package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
)

// applyGamingPrefs merges aggressive Memory Saver prefs into
// Profile\Local State before launch (works on upgrades too, existing
// profile is not overwritten). Only rewrites when something changes.
func applyGamingPrefs(profile string) {
	path := filepath.Join(profile, "Local State")
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var root map[string]interface{}
	if json.Unmarshal(data, &root) != nil {
		return
	}
	pt, _ := root["performance_tuning"].(map[string]interface{})
	if pt == nil {
		pt = map[string]interface{}{}
		root["performance_tuning"] = pt
	}
	// MemorySaverModeState kEnabled=2, Aggressiveness kAggressive=2.
	hem, _ := pt["high_efficiency_mode"].(map[string]interface{})
	hw, _ := root["hardware_acceleration_mode"].(map[string]interface{})
	if hem != nil && hem["state"] == float64(2) && hem["aggressiveness"] == float64(2) &&
		hem["time_before_discard_in_minutes"] == float64(5) &&
		hw != nil && hw["enabled"] == true {
		return
	}
	pt["high_efficiency_mode"] = map[string]interface{}{
		"state":                          2,
		"aggressiveness":                 2,
		"time_before_discard_in_minutes": 5,
	}
	root["hardware_acceleration_mode"] = map[string]interface{}{"enabled": true}
	out, err := json.Marshal(root)
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if os.WriteFile(tmp, out, 0644) == nil {
		_ = os.Rename(tmp, path)
	}
}

const themeExtensionID = "onoepoolmacfbajgnbkdmlaeaifddmfp"
const ntpExtensionID = "knlffjnejkpglmicabokhnakelcemckg"

// syncProfileDefaults runs before every launch and repairs the
// profile defaults that a migrated/older profile may be missing
// (found on the user's PC 2026-12-19: DuckDuckGo search, no
// homepage/startup/helium layout prefs, empty theme id, blue accent
// colour). Rules:
//   - Only missing values are filled in; deliberate user settings
//     are never overwritten. Two exceptions the user explicitly
//     asked for: Google search replaces a missing/DuckDuckGo
//     default, and the black frame theme is forced (user choice
//     2026-12-20: black frame, blue/lavender accent).
//   - Web pages follow the appearance: dark mode darkens light-only
//     sites (force_dark_mode_enabled), light mode keeps pages
//     original. Appearance is browser.theme.color_scheme2
//     (0=system, 1=light, 2=dark); missing is seeded dark, VANTA's
//     default. Switching appearance takes effect on pages after a
//     full browser restart, because the sync runs before start.
//   - Popup allowance for the NetMozi/Megnezed link pages, whose
//     "Lejátszás" buttons open player hosts in a new tab.
//   - The file is written only when something actually changed,
//     and large integers in Preferences are preserved exactly
//     (json.Decoder.UseNumber).
//
// Returns whether dark appearance is active (theme loading decision).
func syncProfileDefaults(profile string) bool {
	path := filepath.Join(profile, "Default", "Preferences")
	data, err := os.ReadFile(path)
	if err != nil {
		return true
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber() // keep large integers in Preferences exact
	var root map[string]interface{}
	if dec.Decode(&root) != nil {
		return true
	}
	changed := false
	getMap := func(parent map[string]interface{}, key string) map[string]interface{} {
		m, _ := parent[key].(map[string]interface{})
		if m == nil {
			m = map[string]interface{}{}
			parent[key] = m
			changed = true
		}
		return m
	}
	// fill sets key only when it is missing.
	fill := func(parent map[string]interface{}, key string, value interface{}) {
		if _, ok := parent[key]; !ok {
			parent[key] = value
			changed = true
		}
	}
	num := func(n string) json.Number { return json.Number(n) }

	// --- appearance + monochrome accent + page darkening ---
	theme := getMap(getMap(root, "browser"), "theme")
	scheme, hasScheme := theme["color_scheme2"].(json.Number)
	dark := true
	if !hasScheme {
		theme["color_scheme2"] = num("2")
		changed = true
	} else {
		switch scheme.String() {
		case "1": // light
			dark = false
		case "0": // follow Windows
			dark = windowsAppsDark()
		default: // 2 = dark
			dark = true
		}
	}
	// Black frame + blue/lavender accent (user choice 2026-12-20,
	// black-exp p-themeblack): the VantaTheme extension manifest
	// paints frame #000000 / toolbar #050505, and the accent stays
	// the browser default lavender #bac3ff. The previous white
	// user-colour combination gave a light accent but a grey-teal
	// frame; the user picked the black frame instead. User-colour
	// prefs must go, otherwise they fight the theme.
	if v, ok := theme["is_grayscale2"].(bool); !ok || !v {
		theme["is_grayscale2"] = true
		changed = true
	}
	if v, ok := theme["follows_system_colors"].(bool); !ok || v {
		theme["follows_system_colors"] = false
		changed = true
	}
	for _, k := range []string{"user_color2", "color_variant2"} {
		if _, ok := theme[k]; ok {
			delete(theme, k)
			changed = true
		}
	}
	webprefs := getMap(getMap(root, "webkit"), "webprefs")
	if current, ok := webprefs["force_dark_mode_enabled"].(bool); !ok || current != dark {
		webprefs["force_dark_mode_enabled"] = dark
		changed = true
	}

	// --- layout / homepage / startup / bars (fill missing only) ---
	heliumBrowser := getMap(getMap(root, "helium"), "browser")
	fill(heliumBrowser, "layout", num("0")) // Classic
	fill(heliumBrowser, "rounded_frame", false)
	fill(heliumBrowser, "zen_mode", false)
	fill(heliumBrowser, "centered_location_bar", false)
	fill(root, "homepage", "https://szaby.pages.dev/")
	fill(root, "homepage_is_newtabpage", false)
	fill(getMap(root, "browser"), "show_home_button", true)       // real pref path (audit 2026-12-21: top-level was ignored)
	fill(getMap(root, "session"), "restore_on_startup", num("5")) // new tab page
	fill(getMap(root, "bookmark_bar"), "show_on_all_tabs", true)
	// GX resource panel is the browser sidebar small window on the
	// LEFT (Opera GX style, user request 2026-12-21: not a page,
	// no local IP). Chromium's side panel defaults to the right;
	// is_right_aligned=false moves it to the left corner. Fill
	// only, so a deliberate later move to the right survives.
	fill(getMap(root, "side_panel"), "is_right_aligned", false)
	fill(getMap(root, "ntp"), "shortcuts_visible", false)
	fill(getMap(root, "browser"), "check_default_browser", false)
	profilePrefs := getMap(root, "profile")
	if name, _ := profilePrefs["name"].(string); name == "" {
		profilePrefs["name"] = "VANTA"
		changed = true
	}

	// --- theme + new-tab override registration ---
	extTheme := getMap(getMap(root, "extensions"), "theme")
	// The VantaTheme extension paints the black frame; its id must
	// be the active theme (not user_color_theme_id, which gave the
	// grey-teal frame) and pack must point at the current install
	// folder so a migrated profile lands it.
	// Dark: black VantaTheme active. Light: no theme extension, the
	// native light UI shows (black theme forced dark in light mode,
	// user report 2026-12-20); launcher also skips loading it.
	wantThemeID := ""
	if dark {
		wantThemeID = themeExtensionID
	}
	if id, _ := extTheme["id"].(string); id != wantThemeID {
		extTheme["id"] = wantThemeID
		changed = true
	}
	wantPack := filepath.Join(filepath.Dir(profile), "Extensions", "VantaTheme")
	if dark && extTheme["pack"] != wantPack {
		extTheme["pack"] = wantPack
		changed = true
	}
	fill(extTheme, "system_theme", num("0"))
	// The VANTA new tab is built into the browser (resources.pak),
	// not an extension override (user requirement 2026-12-20):
	// remove any stale VantaNTP newtab override so Ctrl+T opens the
	// built-in page. VantaNTP keeps only the QR content script.
	overrides := getMap(getMap(root, "extensions"), "chrome_url_overrides")
	if _, ok := overrides["newtab"]; ok {
		delete(overrides, "newtab")
		changed = true
	}
	// Repair the VantaTheme + VantaNTP registrations: a migrated
	// profile can carry them disabled or pointing at the old install
	// folder, which silently kills the black frame, the new tab
	// override and the QR content script (user screenshots
	// 2026-12-20). The launcher loads them from
	// <root>\Extensions\...; profile is <root>\Profile.
	settings := getMap(getMap(root, "extensions"), "settings")
	for _, ext := range []struct{ id, dir string }{
		{themeExtensionID, "VantaTheme"},
		{ntpExtensionID, "VantaNTP"},
	} {
		st, _ := settings[ext.id].(map[string]interface{})
		if st == nil {
			st = map[string]interface{}{}
			settings[ext.id] = st
			changed = true
		}
		wantPath := filepath.Join(filepath.Dir(profile), "Extensions", ext.dir)
		if st["path"] != wantPath {
			st["path"] = wantPath
			changed = true
		}
		if v, _ := st["state"].(json.Number); v.String() != "1" {
			st["state"] = num("1") // enabled
			changed = true
		}
		if dr, _ := st["disable_reasons"].([]interface{}); len(dr) > 0 {
			st["disable_reasons"] = []interface{}{}
			changed = true
		}
		if _, ok := st["location"]; !ok {
			st["location"] = num("8") // command line
			changed = true
		}
	}

	// --- Google search (missing or DuckDuckGo only) ---
	dsp := getMap(root, "default_search_provider_data")
	tud, _ := dsp["template_url_data"].(map[string]interface{})
	shortName := ""
	if tud != nil {
		shortName, _ = tud["short_name"].(string)
	}
	if tud == nil || shortName == "" || shortName == "DuckDuckGo" {
		google := map[string]interface{}{
			"short_name":                  "Google",
			"keyword":                     "google.com",
			"url":                         "https://www.google.com/search?q={searchTerms}&hl=hu",
			"suggestions_url":             "https://www.google.com/complete/search?client=chrome&q={searchTerms}&hl=hu",
			"favicon_url":                 "https://www.google.com/favicon.ico",
			"input_encodings":             []interface{}{"UTF-8"},
			"safe_for_autoreplace":        true,
			"prepopulate_id":              num("1"),
			"is_active":                   num("1"),
			"id":                          "1",
			"sync_guid":                   "",
			"created_from_play_api":       false,
			"enforced_by_policy":          false,
			"featured_by_policy":          false,
			"image_url":                   "",
			"new_tab_url":                 "",
			"search_url_post_params":      "",
			"suggestions_url_post_params": "",
			"starter_pack_id":             num("0"),
		}
		dsp["template_url_data"] = google
		// Mirror must match template exactly: on Windows/macOS the
		// browser treats a template/mirror mismatch as tampering
		// and resets the default search engine (fallback DuckDuckGo).
		mirror := make(map[string]interface{}, len(google))
		for k, v := range google {
			mirror[k] = v
		}
		dsp["mirrored_template_url_data"] = mirror
		// Old engine guid must go, the browser stamps a fresh one.
		if dspGuid := getMap(root, "default_search_provider"); dspGuid != nil {
			delete(dspGuid, "guid")
		}
		changed = true
	}

	// --- built-in password manager (own, like Google's) ---
	// Save offer + autofill on by default (user request
	// 2026-12-20). Only missing values are filled, so a deliberate
	// off in settings survives.
	fill(profilePrefs, "password_manager_enabled", true)
	// Forced on (audit 2026-12-21): the browser itself writes
	// false for autofill/credentials on first run, so fill-only
	// never enabled them and the built-in password manager /
	// address autofill stayed off. User wants Google-like
	// behaviour: save offer + autofill + auto sign-in on.
	forceTrue := func(parent map[string]interface{}, key string) {
		if v, ok := parent[key].(bool); !ok || !v {
			parent[key] = true
			changed = true
		}
	}
	autofill := getMap(root, "autofill")
	// Force-on only once (audit 2026-12-21): after the marker is
	// set, a deliberate user off in settings is respected instead
	// of being overwritten on every launch.
	vantaPrefs := getMap(root, "vanta")
	if vantaPrefs["defaults_applied"] != true {
		forceTrue(root, "credentials_enable_service")
		forceTrue(root, "credentials_enable_autosignin")
		forceTrue(autofill, "profile_enabled")
		forceTrue(getMap(root, "search"), "suggest_enabled")
		vantaPrefs["defaults_applied"] = true
		changed = true
	} else {
		fill(root, "credentials_enable_service", true)
		fill(root, "credentials_enable_autosignin", true)
		fill(autofill, "profile_enabled", true)
		fill(getMap(root, "search"), "suggest_enabled", true)
	}
	fill(autofill, "credit_card_enabled", false)
	// Hungarian spellcheck (audit 2026-12-21: only en-US seeded).
	spell := getMap(root, "spellcheck")
	if dicts, _ := spell["dictionaries"].([]interface{}); len(dicts) == 0 {
		spell["dictionaries"] = []interface{}{"hu", "en-US"}
		changed = true
	} else {
		hasHu := false
		for _, d := range dicts {
			if d == "hu" {
				hasHu = true
			}
		}
		if !hasHu && len(dicts) == 1 && dicts[0] == "en-US" {
			spell["dictionaries"] = []interface{}{"hu", "en-US"}
			changed = true
		}
	}
	// Own DNS over HTTPS also on migrated profiles (audit
	// 2026-12-21: only the fresh seed carried it). A deliberate
	// other DoH provider is kept; missing/automatic gets ours.
	// NOTE: real hostname is scrubbed to a placeholder on GitHub.
	doh := getMap(root, "dns_over_https")
	if tpl, _ := doh["templates"].(string); tpl == "" {
		doh["templates"] = "https://SAJAT-DNS.example/dns-query"
		doh["mode"] = "secure"
		changed = true
	} else if mode, _ := doh["mode"].(string); mode == "" || mode == "automatic" {
		doh["mode"] = "secure"
		changed = true
	}

	// --- speed: network prediction/preconnect + no background
	// process after close (speed audit 2026-12-21; migrated
	// profiles may miss the seed values) ---
	netPrefs := getMap(root, "net")
	fill(netPrefs, "network_prediction_options", num("2")) // never: uBlock enforces 2 anyway (audit 2026-12-21)
	fill(netPrefs, "compression_dictionary_transport_enabled", true)
	fill(getMap(root, "background_mode"), "enabled", false)

	// --- NetMozi/Megnezed popup allowance ---
	popups := getMap(getMap(getMap(profilePrefs,
		"content_settings"), "exceptions"), "popups")
	for _, origin := range []string{
		"https://mindjart.megnezed.com,*",
		"https://netmozi.com,*",
		"https://www.netmozi.com,*",
	} {
		entry, _ := popups[origin].(map[string]interface{})
		if entry == nil || entry["setting"] != num("1") {
			popups[origin] = map[string]interface{}{"setting": num("1")}
			changed = true
		}
	}

	applyDohLocalState(profile)
	if changed {
		if out, err := json.Marshal(root); err == nil {
			tmp := path + ".tmp"
			if os.WriteFile(tmp, out, 0600) == nil {
				_ = os.Rename(tmp, path)
			}
		}
	}
	return dark
}

// applyDohLocalState writes the own DNS-over-HTTPS into Local
// State, where Chromium 159 actually reads dns_over_https
// (audit 2026-12-21: the Preferences copy was ignored, UI showed
// automatic/off). A deliberate other provider is kept.
// NOTE: real hostname is scrubbed to a placeholder on GitHub.
func applyDohLocalState(profile string) {
	path := filepath.Join(profile, "Local State")
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var root map[string]interface{}
	if dec.Decode(&root) != nil {
		return
	}
	doh, _ := root["dns_over_https"].(map[string]interface{})
	if doh == nil {
		doh = map[string]interface{}{}
		root["dns_over_https"] = doh
	}
	changed := false
	if tpl, _ := doh["templates"].(string); tpl == "" {
		doh["templates"] = "https://SAJAT-DNS.example/dns-query"
		doh["mode"] = "secure"
		changed = true
	} else if mode, _ := doh["mode"].(string); mode == "" || mode == "automatic" {
		doh["mode"] = "secure"
		changed = true
	}
	if changed {
		if out, err := json.Marshal(root); err == nil {
			tmp := path + ".tmp"
			if os.WriteFile(tmp, out, 0600) == nil {
				_ = os.Rename(tmp, path)
			}
		}
	}
}
