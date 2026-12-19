package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

// Gaming mode (Vanta-Gaming.exe or --gaming):
//   - merges aggressive Memory Saver prefs into Profile\Local State before
//     launch (works on upgrades too, existing profile is not overwritten),
//   - starts the browser process with BELOW_NORMAL priority class so a
//     running PC game keeps CPU priority; the active tab stays usable,
//     inactive tabs are discarded by Memory Saver and reload on click.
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
	// Only rewrite Local State when something actually changes, so a
	// normal gaming launch does no disk write before the browser starts.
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

// windowsAppsDark reports whether Windows itself is in dark mode
// (HKCU\...\Themes\Personalize, AppsUseLightTheme=0). Only used when the
// browser appearance is set to follow the system.
func windowsAppsDark() bool {
	advapi32 := syscall.NewLazyDLL("advapi32.dll")
	regOpen := advapi32.NewProc("RegOpenKeyExW")
	regQuery := advapi32.NewProc("RegQueryValueExW")
	regClose := advapi32.NewProc("RegCloseKey")
	const hkeyCurrentUser = uintptr(0x80000001)
	const keyRead = 0x20019
	subkey, err := syscall.UTF16PtrFromString(`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`)
	if err != nil {
		return true
	}
	var key uintptr
	r, _, _ := regOpen.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(subkey)), 0, keyRead, uintptr(unsafe.Pointer(&key)))
	if r != 0 {
		return true
	}
	defer regClose.Call(key)
	name, err := syscall.UTF16PtrFromString("AppsUseLightTheme")
	if err != nil {
		return true
	}
	var value uint32
	size := uint32(4)
	r, _, _ = regQuery.Call(key, uintptr(unsafe.Pointer(name)), 0, 0,
		uintptr(unsafe.Pointer(&value)), uintptr(unsafe.Pointer(&size)))
	if r != 0 {
		return true
	}
	return value == 0
}

// syncWebpageDarkMode makes web pages follow the browser appearance:
// in dark mode Chromium's own auto-dark rendering darkens light-only
// sites too (webkit.webprefs.force_dark_mode_enabled), in light mode
// pages stay in their original light form. The appearance lives in
// browser.theme.color_scheme2 (0=system, 1=light, 2=dark); profiles
// from older packages have no value stored, and VANTA's default
// appearance is dark, so a missing value is seeded as dark. Switching
// appearance inside the browser takes effect on the pages after the
// browser is fully closed and reopened, because the launcher syncs
// the page-darkening switch before start.
func syncWebpageDarkMode(profile string) {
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
	getMap := func(parent map[string]interface{}, key string) map[string]interface{} {
		m, _ := parent[key].(map[string]interface{})
		if m == nil {
			m = map[string]interface{}{}
			parent[key] = m
		}
		return m
	}
	theme := getMap(getMap(root, "browser"), "theme")
	scheme, hasScheme := theme["color_scheme2"].(json.Number)
	dark := true
	changed := false
	if !hasScheme {
		// Older package: appearance was never stored. Seed dark,
		// which is VANTA's default look.
		theme["color_scheme2"] = json.Number("2")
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
	webprefs := getMap(getMap(root, "webkit"), "webprefs")
	if current, ok := webprefs["force_dark_mode_enabled"].(bool); !ok || current != dark {
		webprefs["force_dark_mode_enabled"] = dark
		changed = true
	}
	// Popup allowance for the NetMozi/Megnezed link pages: their
	// "Lejátszás" buttons open the player hosts (voe.sx, mxdrop.click)
	// in a new tab/window, which Chromium's popup blocker otherwise
	// swallows silently. Scoped to these origins only; popups stay
	// blocked everywhere else. Synced here so migrated profiles get
	// it too, written only when something actually changes.
	popups := getMap(getMap(getMap(getMap(root, "profile"),
		"content_settings"), "exceptions"), "popups")
	for _, origin := range []string{
		"https://mindjart.megnezed.com,*",
		"https://netmozi.com,*",
		"https://www.netmozi.com,*",
	} {
		entry, _ := popups[origin].(map[string]interface{})
		if entry == nil || entry["setting"] != json.Number("1") {
			popups[origin] = map[string]interface{}{"setting": json.Number("1")}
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

func setBelowNormalPriority(pid int) {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	openProcess := kernel32.NewProc("OpenProcess")
	setPriorityClass := kernel32.NewProc("SetPriorityClass")
	closeHandle := kernel32.NewProc("CloseHandle")
	const processSetInformation = 0x0200
	const belowNormalPriorityClass = 0x00004000
	handle, _, _ := openProcess.Call(uintptr(processSetInformation), 0, uintptr(pid))
	if handle == 0 {
		return
	}
	defer closeHandle.Call(handle)
	setPriorityClass.Call(handle, uintptr(belowNormalPriorityClass))
}

func main() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	root := filepath.Dir(exe)
	browser := filepath.Join(root, "Browser", "VantaBrowser.exe")
	profile := filepath.Join(root, "Profile")
	// uBlock Origin is embedded in the browser engine; theme + new tab load
	// here. Bitwarden is deliberately NOT loaded by default: measured on
	// the same engine version it costs roughly 0.4s of startup and about
	// 200 MB RAM (58 MB extension, 3.5 MB background script + WASM), while
	// theme + new tab together are within measurement noise. Password
	// sessions use the separate "Bitwarden bekapcsolasa.exe" launcher (or
	// --bitwarden), same pattern as AdGuard. The browser must be fully
	// closed before switching, otherwise the running process keeps the
	// extension set it started with.
	exts := []string{
		filepath.Join(root, "Extensions", "VantaTheme"),
		filepath.Join(root, "Extensions", "VantaNTP"),
	}
	exeName := strings.ToLower(filepath.Base(exe))
	gaming := strings.Contains(exeName, "gaming")
	bitwarden := strings.Contains(exeName, "bitwarden") || strings.Contains(exeName, "jelszo")
	args := []string{}
	for _, a := range os.Args[1:] {
		if a == "--adguard" {
			exts = append(exts, filepath.Join(root, "Extensions", "AdGuard"))
			continue
		}
		if a == "--bitwarden" {
			bitwarden = true
			continue
		}
		if a == "--gaming" {
			gaming = true
			continue
		}
		args = append(args, a)
	}
	if strings.Contains(exeName, "adguard") {
		exts = append(exts, filepath.Join(root, "Extensions", "AdGuard"))
	}
	if bitwarden {
		exts = append(exts, filepath.Join(root, "Extensions", "Bitwarden"))
	}
	syncWebpageDarkMode(profile)
	if gaming {
		applyGamingPrefs(profile)
		// No autoplay media eating CPU/data next to a game; click plays.
		args = append([]string{"--autoplay-policy=user-gesture-required"}, args...)
	}
	browserArgs := []string{
		"--user-data-dir=" + profile,
		"--load-extension=" + strings.Join(exts, ","),
		"--lang=hu",
		"--no-first-run",
		"--no-default-browser-check",
	}
	browserArgs = append(browserArgs, args...)
	cmd := exec.Command(browser, browserArgs...)
	cmd.Dir = root
	if cmd.Start() == nil && gaming && cmd.Process != nil {
		setBelowNormalPriority(cmd.Process.Pid)
	}
}
