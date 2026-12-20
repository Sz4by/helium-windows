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
//     default, and the accent colour is forced monochrome
//     (grayscale + grey user colour, no blue highlights).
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
func syncProfileDefaults(profile string) {
	path := filepath.Join(profile, "Default", "Preferences")
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber() // keep large integers in Preferences exact
	var root map[string]interface{}
	if dec.Decode(&root) != nil {
		return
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
	// Monochrome accent, measured on Linux same-version (accent-exp):
	// the baseline grayscale scheme's primary is lavender #bac3ff and
	// is_grayscale2=true overrides any user colour back to lavender.
	// The working combination is grayscale OFF + white user colour +
	// neutral variant + extensions.theme.id="user_color_theme_id"
	// (below): toggles/buttons/links become light grey #b8cacd
	// instead of blue/lavender. Pure white is not reachable through
	// prefs (Material neutral primary is fixed tone 80/chroma 12).
	if v, ok := theme["is_grayscale2"].(bool); !ok || v {
		theme["is_grayscale2"] = false
		changed = true
	}
	if v, ok := theme["follows_system_colors"].(bool); !ok || v {
		theme["follows_system_colors"] = false
		changed = true
	}
	// White user colour (SkColor 0xFFFFFFFF as signed int32 = -1)
	// with the neutral colour variant (2).
	if v, ok := theme["user_color2"].(json.Number); !ok || v.String() != "-1" {
		theme["user_color2"] = num("-1")
		changed = true
	}
	if v, ok := theme["color_variant2"].(json.Number); !ok || v.String() != "2" {
		theme["color_variant2"] = num("2")
		changed = true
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
	fill(root, "show_home_button", true)
	fill(getMap(root, "session"), "restore_on_startup", num("5")) // new tab page
	fill(getMap(root, "bookmark_bar"), "show_on_all_tabs", true)
	fill(getMap(root, "ntp"), "shortcuts_visible", false)
	fill(getMap(root, "browser"), "check_default_browser", false)
	profilePrefs := getMap(root, "profile")
	if name, _ := profilePrefs["name"].(string); name == "" {
		profilePrefs["name"] = "VANTA"
		changed = true
	}

	// --- theme + new-tab override registration ---
	extTheme := getMap(getMap(root, "extensions"), "theme")
	// The user colour only takes effect with this id (what the
	// customize UI writes on click); the theme extension id makes
	// the browser drop the user-colour prefs.
	if id, _ := extTheme["id"].(string); id != "user_color_theme_id" {
		extTheme["id"] = "user_color_theme_id"
		changed = true
	}
	fill(extTheme, "system_theme", num("0"))
	overrides := getMap(getMap(root, "extensions"), "chrome_url_overrides")
	// Force the VANTA new tab override active: an existing but
	// inactive/wrong entry (seen on the user's PC: native shortcut
	// new tab instead of the VANTA tiles) must not survive.
	wantEntry := "chrome-extension://" + ntpExtensionID + "/ntp.html"
	list, _ := overrides["newtab"].([]interface{})
	okOverride := false
	for _, item := range list {
		if m, _ := item.(map[string]interface{}); m != nil &&
			m["entry"] == wantEntry && m["active"] == true {
			okOverride = true
		}
	}
	if !okOverride {
		overrides["newtab"] = []interface{}{
			map[string]interface{}{"active": true, "entry": wantEntry},
		}
		changed = true
	}
	// Repair the VantaNTP extension registration: a migrated profile
	// can carry it disabled or pointing at the old install folder,
	// which silently kills both the new tab override and the QR
	// content script (user screenshots 2026-12-20: native new tab,
	// inverted Discord QR). The launcher loads it from
	// <root>\Extensions\VantaNTP; profile is <root>\Profile.
	settings := getMap(getMap(root, "extensions"), "settings")
	ntpSettings, _ := settings[ntpExtensionID].(map[string]interface{})
	if ntpSettings == nil {
		ntpSettings = map[string]interface{}{}
		settings[ntpExtensionID] = ntpSettings
		changed = true
	}
	wantPath := filepath.Join(filepath.Dir(profile), "Extensions", "VantaNTP")
	if ntpSettings["path"] != wantPath {
		ntpSettings["path"] = wantPath
		changed = true
	}
	if v, _ := ntpSettings["state"].(json.Number); v.String() != "1" {
		ntpSettings["state"] = num("1") // enabled
		changed = true
	}
	if dr, _ := ntpSettings["disable_reasons"].([]interface{}); len(dr) > 0 {
		ntpSettings["disable_reasons"] = []interface{}{}
		changed = true
	}
	if _, ok := ntpSettings["location"]; !ok {
		ntpSettings["location"] = num("8") // command line
		changed = true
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

	if !changed {
		return
	}
	out, err := json.Marshal(root)
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if os.WriteFile(tmp, out, 0600) == nil {
		_ = os.Rename(tmp, path)
	}
}
