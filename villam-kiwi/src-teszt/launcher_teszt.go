//go:build windows

package main

import (
	"net"
	"net/http"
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

// VANTA Teszt launcher: same browser as VANTA, separate install dir
// and profile (%LOCALAPPDATA%\VANTA-Teszt), plus the Opera GX-style
// resource panel as the browser sidebar small window (sidePanel,
// left-aligned; never a page, no local IP shown). This process only
// serves the panel's local config API while the browser runs.
// RAM/CPU limits go through a Windows Job Object; the network
// limit is applied by the VantaGX extension.
func main() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	root := filepath.Dir(exe)
	browser := filepath.Join(root, "Browser", "VantaBrowser.exe")
	profile := filepath.Join(root, "Profile")
	exts := []string{
		filepath.Join(root, "Extensions", "VantaNTP"),
		filepath.Join(root, "Extensions", "VantaGX"),
	}
	args := os.Args[1:]
	writeSearchPolicy()
	dark := syncProfileDefaults(profile)
	if dark {
		exts = append([]string{filepath.Join(root, "Extensions", "VantaTheme")}, exts...)
	}
	job := newGXJob()
	server := newGXServer(profile, func(c GXConfig) {
		job.apply(c)
		if c.Gaming {
			applyGamingPrefs(profile)
		}
	})
	cfg := server.config()
	if cfg.Gaming {
		applyGamingPrefs(profile)
		args = append([]string{"--autoplay-policy=user-gesture-required"}, args...)
	}
	if ln, err := net.Listen("tcp", "127.0.0.1:17331"); err == nil {
		go func() { _ = http.Serve(ln, server.handler()) }()
	}
	browserArgs := []string{
		"--user-data-dir=" + profile,
		"--load-extension=" + strings.Join(exts, ","),
		"--lang=hu",
		"--no-first-run",
		"--no-default-browser-check",
		"--disk-cache-size=268435456",
		"--media-cache-size=67108864",
		"--enable-features=ParallelDownloading",
		"--no-pings",
	}
	cmd := exec.Command(browser, append(browserArgs, args...)...)
	cmd.Dir = root
	if cmd.Start() != nil {
		return
	}
	job.assign(cmd.Process.Pid)
	job.apply(cfg)
	if cfg.Gaming {
		setBelowNormalPriority(cmd.Process.Pid)
	}
	// Stay alive serving the panel API until the browser exits. A second
	// launch hands off to the running browser and exits quickly; the
	// first launcher keeps serving.
	_ = cmd.Wait()
}
