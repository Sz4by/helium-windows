//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

// windowsAppsDark reports whether Windows itself is in dark mode
// (HKCU\...\Themes\Personalize, AppsUseLightTheme=0). Only used when
// the browser appearance is set to follow the system.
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

// writeSearchPolicy stamps the mandatory Google default-search
// policy into HKCU before every start (same as the installer), so
// the omnibox searches Google even though Windows resets externally
// written search prefs (HMAC tracked pref, DuckDuckGo fallback).
// HKCU policy needs no admin; failures are ignored.
func writeSearchPolicy() {
	advapi32 := syscall.NewLazyDLL("advapi32.dll")
	regCreate := advapi32.NewProc("RegCreateKeyExW")
	regSet := advapi32.NewProc("RegSetValueExW")
	regClose := advapi32.NewProc("RegCloseKey")
	const hkeyCurrentUser = uintptr(0x80000001)
	const keyWrite = 0x20006
	set := func(base, name string, value interface{}) {
		subkey, err := syscall.UTF16PtrFromString(base)
		if err != nil {
			return
		}
		var key uintptr
		r, _, _ := regCreate.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(subkey)),
			0, 0, 0, keyWrite, 0, uintptr(unsafe.Pointer(&key)), 0)
		if r != 0 {
			return
		}
		defer regClose.Call(key)
		namePtr, err := syscall.UTF16PtrFromString(name)
		if err != nil {
			return
		}
		switch v := value.(type) {
		case uint32:
			regSet.Call(key, uintptr(unsafe.Pointer(namePtr)), 0, 4,
				uintptr(unsafe.Pointer(&v)), 4)
		case string:
			u16, err := syscall.UTF16FromString(v)
			if err != nil {
				return
			}
			regSet.Call(key, uintptr(unsafe.Pointer(namePtr)), 0, 1,
				uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)*2))
		}
	}
	for _, base := range []string{`Software\Policies\Chromium`, `Software\Policies\Helium`} {
		set(base, "DefaultSearchProviderEnabled", uint32(1))
		set(base, "DefaultSearchProviderName", "Google")
		set(base, "DefaultSearchProviderKeyword", "google.com")
		set(base, "DefaultSearchProviderSearchURL", "https://www.google.com/search?q={searchTerms}&hl=hu")
		set(base, "DefaultSearchProviderSuggestURL", "https://www.google.com/complete/search?client=chrome&q={searchTerms}&hl=hu")
		set(base, "DefaultSearchProviderIconURL", "https://www.google.com/favicon.ico")
		// Built-in password manager + address autofill on
		// (audit 2026-12-21: Helium enforces
		// credentials_enable_service=false by default policy,
		// the save-offer toggle was locked off).
		set(base, "PasswordManagerEnabled", uint32(1))
		set(base, "AutofillAddressEnabled", uint32(1))
	}
}

// maybeImportChromePasswords offers the one-time automatic
// takeover of the passwords saved in Chrome on this PC into
// VANTA's built-in password manager (user request 2026-12-20:
// no CSV export). Asked once, only when Chrome has saved logins
// and VANTA has none yet; the decision is remembered either way.
func maybeImportChromePasswords(profile string) {
	localAppData := os.Getenv("LOCALAPPDATA")
	if localAppData == "" {
		return
	}
	chromeDir := chromeUserDataDir(localAppData)
	if !chromeImportNeeded(profile, chromeDir) {
		return
	}
	user32 := syscall.NewLazyDLL("user32.dll")
	messageBox := user32.NewProc("MessageBoxW")
	text, err := syscall.UTF16PtrFromString(
		"A Chrome-ban mentett jelszavaidat átvegye a VANTA saját jelszókezelője?\n\n" +
			"Exportálás nem kell, a jelszavak a gépeden maradnak, és bejelentkezésnél " +
			"a VANTA automatikusan kitölti őket.")
	if err != nil {
		return
	}
	title, err := syscall.UTF16PtrFromString("VANTA jelszavak")
	if err != nil {
		return
	}
	const mbYesNo = 0x00000004
	const mbIconQuestion = 0x00000020
	const idYes = 6
	r, _, _ := messageBox.Call(0, uintptr(unsafe.Pointer(text)),
		uintptr(unsafe.Pointer(title)), mbYesNo|mbIconQuestion)
	if r == idYes {
		_ = importChromePasswords(profile, chromeDir)
	}
	markChromeImportDone(profile)
}

func main() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	root := filepath.Dir(exe)
	browser := filepath.Join(root, "Browser", "VantaBrowser.exe")
	profile := filepath.Join(root, "Profile")
	// uBlock Origin is embedded in the browser engine; the black
	// frame theme and the new tab (with the QR dark-mode fix) load
	// here. User choice 2026-12-20: black frame with the default
	// blue/lavender accent, instead of the light accent with the
	// grey-teal frame. Bitwarden is deliberately NOT loaded by
	// default: measured on the same engine version it costs roughly
	// 0.4s of startup and about 200 MB RAM (58 MB extension, 3.5 MB
	// background script + WASM), while theme + new tab together are
	// within measurement noise. Password sessions use the separate
	// "Bitwarden bekapcsolasa.exe" launcher (or --bitwarden), same
	// pattern as AdGuard. The browser must be fully closed before
	// switching, otherwise the running process keeps the extension
	// set it started with.
	// VantaNTP always loads; the black VantaTheme only in dark mode
	// (decided by syncProfileDefaults below, before start). In light
	// mode the native light UI must show, otherwise the black theme
	// forces dark even when the user picks Világos (user report
	// 2026-12-20). Mode switches apply after a full restart.
	exts := []string{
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
	writeSearchPolicy()
	maybeImportChromePasswords(profile)
	if syncProfileDefaults(profile) {
		exts = append([]string{filepath.Join(root, "Extensions", "VantaTheme")}, exts...)
	}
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
		// Invisible speed (user request 2026-12-21 "gyorsabb is
		// legyen"): larger disk/media cache so repeat visits skip
		// the network, parallel downloading for big files, no
		// hyperlink auditing pings. QUIC/HTTP3 is on by default.
		// Gaming mode keeps its aggressive Memory Saver on top.
		"--disk-cache-size=268435456",
		"--media-cache-size=67108864",
		"--enable-features=ParallelDownloading",
		"--no-pings",
	}
	start := func(extra []string) *exec.Cmd {
		cmd := exec.Command(browser, append(append([]string{}, browserArgs...), extra...)...)
		cmd.Dir = root
		if cmd.Start() != nil {
			return nil
		}
		return cmd
	}
	if len(args) > 0 {
		// Explicit URL/flags (link opening etc.): single phase, as before.
		cmd := start(args)
		if cmd != nil && gaming && cmd.Process != nil {
			setBelowNormalPriority(cmd.Process.Pid)
		}
		return
	}
	// Plain start: the VANTA new tab is built into the browser
	// (resources.pak native NTP resource patched by src/ntp_patch.py,
	// user requirement 2026-12-20), so the startup tab and Ctrl+T
	// show the tiled VANTA page with no extension override race.
	cmd := start(nil)
	if cmd != nil && gaming && cmd.Process != nil {
		setBelowNormalPriority(cmd.Process.Pid)
	}
}
