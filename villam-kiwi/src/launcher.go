//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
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

func main() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	root := filepath.Dir(exe)
	browser := filepath.Join(root, "Browser", "VantaBrowser.exe")
	profile := filepath.Join(root, "Profile")
	// uBlock Origin is embedded in the browser engine; the new tab (with
	// the QR dark-mode fix) loads here. The VantaTheme extension is
	// deliberately NOT loaded: loading it reactivates the theme and the
	// browser drops the white/grey user-colour prefs, bringing back the
	// blue/lavender accent. Colours come from browser.theme prefs
	// (sync.go): white user colour + neutral variant. Bitwarden is deliberately NOT loaded by default: measured on
	// the same engine version it costs roughly 0.4s of startup and about
	// 200 MB RAM (58 MB extension, 3.5 MB background script + WASM), while
	// theme + new tab together are within measurement noise. Password
	// sessions use the separate "Bitwarden bekapcsolasa.exe" launcher (or
	// --bitwarden), same pattern as AdGuard. The browser must be fully
	// closed before switching, otherwise the running process keeps the
	// extension set it started with.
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
	syncProfileDefaults(profile)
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
	// Two-phase start so the first tab is the VANTA new tab page, not
	// the built-in one: the startup tab is created before command-line
	// extensions register their chrome_url_overrides, so a plain start
	// shows the native new tab (huge V logo) and only Ctrl+T gets the
	// VANTA page. Starting windowless first lets the extension system
	// come up; the second invocation then opens the new tab page with
	// the override active. Verified on the same engine version
	// (Linux): plain start = native NTP, two-phase = VANTA NTP with
	// tiles, already at a 400 ms gap. 900 ms leaves headroom for a
	// slower Windows disk. If the browser is already running, phase 1
	// is a no-op forward and phase 2 opens a fresh VANTA tab.
	cmd := start([]string{"--no-startup-window"})
	if cmd != nil && gaming && cmd.Process != nil {
		setBelowNormalPriority(cmd.Process.Pid)
	}
	time.Sleep(900 * time.Millisecond)
	start([]string{"chrome://newtab/"})
}
