package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// Gaming mode (VillamKiwi-Gaming.exe or --gaming):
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
	// MemorySaverModeState kEnabled=2, Aggressiveness kAggressive=2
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
	browser := filepath.Join(root, "Browser", "VillamKiwiBrowser.exe")
	profile := filepath.Join(root, "Profile")
	// uBlock Origin is embedded in the browser engine; theme + new tab + Bitwarden load here.
	exts := []string{
		filepath.Join(root, "Extensions", "VillamKiwiTheme"),
		filepath.Join(root, "Extensions", "VillamKiwiNTP"),
		filepath.Join(root, "Extensions", "Bitwarden"),
	}
	gaming := strings.Contains(strings.ToLower(filepath.Base(exe)), "gaming")
	args := []string{}
	for _, a := range os.Args[1:] {
		if a == "--adguard" {
			exts = append(exts, filepath.Join(root, "Extensions", "AdGuard"))
			continue
		}
		if a == "--gaming" {
			gaming = true
			continue
		}
		args = append(args, a)
	}
	if strings.Contains(strings.ToLower(filepath.Base(exe)), "adguard") {
		exts = append(exts, filepath.Join(root, "Extensions", "AdGuard"))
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
	}
	browserArgs = append(browserArgs, args...)
	cmd := exec.Command(browser, browserArgs...)
	cmd.Dir = root
	if cmd.Start() == nil && gaming && cmd.Process != nil {
		setBelowNormalPriority(cmd.Process.Pid)
	}
}
