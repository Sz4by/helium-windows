package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProfileDecision(t *testing.T) {
	base := t.TempDir()
	p := defaultPaths(base, filepath.Join(base, "Desktop"), filepath.Join(base, "Programs"))
	if got := decideProfile(p); got != profileFresh {
		t.Fatalf("empty: want fresh, got %v", got)
	}
	os.MkdirAll(filepath.Join(p.OldDir, "Profile", "Default"), 0o755)
	os.WriteFile(filepath.Join(p.OldDir, "Profile", "Default", "Preferences"), []byte("{}"), 0o644)
	if got := decideProfile(p); got != profileMigrate {
		t.Fatalf("old profile: want migrate, got %v", got)
	}
	os.MkdirAll(filepath.Join(p.InstallDir, "Profile", "Default"), 0o755)
	os.WriteFile(filepath.Join(p.InstallDir, "Profile", "Default", "Preferences"), []byte("{}"), 0o644)
	if got := decideProfile(p); got != profileKeep {
		t.Fatalf("existing profile: want keep, got %v", got)
	}
}

func TestPathsAndShortcuts(t *testing.T) {
	p := defaultPaths(`C:\Users\Szaby\AppData\Local`, `C:\Users\Szaby\Desktop`, `C:\Start\Programs`)
	if !strings.HasSuffix(p.InstallDir, filepath.Join("Local", "VANTA")) {
		t.Fatalf("install dir: %s", p.InstallDir)
	}
	sc := shortcuts(p)
	if len(sc) != 7 {
		t.Fatalf("want 7 shortcuts, got %d", len(sc))
	}
	names := map[string]bool{}
	for _, s := range sc {
		names[filepath.Base(s.LinkPath)] = true
		if !strings.HasPrefix(s.Target, p.InstallDir) {
			t.Fatalf("target outside install dir: %s", s.Target)
		}
	}
	for _, want := range []string{"VANTA.lnk", "VANTA Gaming.lnk", "AdGuard bekapcsolása.lnk", "VANTA Jelszóval.lnk", "Eltávolítás.lnk"} {
		if !names[want] {
			t.Fatalf("missing shortcut %s", want)
		}
	}
	reg := registryValues(p, 565016)
	if reg["DisplayName"] != "VANTA" || reg["Publisher"] != "Szaby" || reg["NoModify"] != 1 {
		t.Fatalf("registry values: %v", reg)
	}
}

func TestInstallStepsOrder(t *testing.T) {
	want := []string{"Ellenőrzés", "telepítése", "Böngészőmotor", "Profil", "Parancsikonok", "Kész"}
	if len(installSteps) != len(want) {
		t.Fatalf("steps: %v", installSteps)
	}
	for i, w := range want {
		if !strings.Contains(installSteps[i], w) {
			t.Fatalf("step %d: want %q in %q", i, w, installSteps[i])
		}
	}
}

func loadPayload(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("payload.zip")
	if err != nil {
		t.Skipf("payload.zip not generated yet: %v", err)
	}
	return b
}

func TestPayloadIntegrity(t *testing.T) {
	payload := loadPayload(t)
	files, total, err := payloadInfo(payload)
	if err != nil {
		t.Fatal(err)
	}
	if files < 500 || total < 500<<20 {
		t.Fatalf("payload too small: %d files, %d bytes", files, total)
	}
	r, err := zip.NewReader(bytes.NewReader(payload), int64(len(payload)))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	var launcherHash string
	for _, f := range r.File {
		seen[f.Name] = true
		if f.Name == "Vanta.exe" {
			rc, _ := f.Open()
			buf := new(bytes.Buffer)
			buf.ReadFrom(rc)
			rc.Close()
			h := sha256.Sum256(buf.Bytes())
			launcherHash = hex.EncodeToString(h[:])
		}
	}
	for _, want := range append(append([]string{}, rootFiles...),
		"Browser/VantaBrowser.exe", "Browser/chrome.dll",
		"Extensions/VantaNTP/manifest.json", "Extensions/VantaTheme/manifest.json",
		"Profile/Default/Preferences") {
		if !seen[want] {
			t.Fatalf("payload missing %s", want)
		}
	}
	stage, err := os.ReadFile(filepath.Join("..", "..", "build", "VANTA-PC", "Vanta.exe"))
	if err == nil {
		h := sha256.Sum256(stage)
		if hex.EncodeToString(h[:]) != launcherHash {
			t.Fatal("launcher hash mismatch vs stage")
		}
	}
}

// Self-install simulation: clean target and migrated-profile target.
func TestSelfInstallSimulation(t *testing.T) {
	payload := loadPayload(t)

	// Clean install
	base := t.TempDir()
	p := defaultPaths(base, filepath.Join(base, "Desktop"), filepath.Join(base, "Programs"))
	var lastPercent int
	var statuses []string
	err := installFiles(payload, p, func(percent int, status string) {
		if percent < lastPercent {
			t.Errorf("percent went backwards: %d < %d", percent, lastPercent)
		}
		lastPercent = percent
		if len(statuses) == 0 || statuses[len(statuses)-1] != status {
			statuses = append(statuses, status)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Vanta.exe", "Browser/VantaBrowser.exe",
		"Extensions/VantaNTP/ntp.html", "Profile/Default/Preferences", "Vanta.ico"} {
		if _, err := os.Stat(filepath.Join(p.InstallDir, filepath.FromSlash(want))); err != nil {
			t.Fatalf("clean install missing %s", want)
		}
	}

	// Migrated profile: old profile must win, stage profile must not overwrite
	base2 := t.TempDir()
	p2 := defaultPaths(base2, filepath.Join(base2, "Desktop"), filepath.Join(base2, "Programs"))
	marker := filepath.Join(p2.OldDir, "Profile", "Default", "Preferences")
	os.MkdirAll(filepath.Dir(marker), 0o755)
	os.WriteFile(marker, []byte(`{"marker":"regi-profil"}`), 0o644)
	if err := installFiles(payload, p2, nil); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(p2.InstallDir, "Profile", "Default", "Preferences"))
	if err != nil || !strings.Contains(string(got), "regi-profil") {
		t.Fatalf("migration failed: %s %v", got, err)
	}
	// old folder stays as backup
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("old profile backup removed")
	}

	// Reinstall keeps existing profile
	os.WriteFile(filepath.Join(p2.InstallDir, "Profile", "Default", "Preferences"),
		[]byte(`{"marker":"meglevo"}`), 0o644)
	if err := installFiles(payload, p2, nil); err != nil {
		t.Fatal(err)
	}
	got, _ = os.ReadFile(filepath.Join(p2.InstallDir, "Profile", "Default", "Preferences"))
	if !strings.Contains(string(got), "meglevo") {
		t.Fatalf("reinstall overwrote profile: %s", got)
	}

	// Uninstall keeps profile, removes program
	if err := uninstallFiles(p2, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(p2.InstallDir, "Browser")); !os.IsNotExist(err) {
		t.Fatal("Browser dir still exists after uninstall")
	}
	if _, err := os.Stat(filepath.Join(p2.InstallDir, "Profile", "Default", "Preferences")); err != nil {
		t.Fatal("profile removed by uninstall")
	}
}

// Progress must move in small steps even inside one huge file
// (chrome.dll): chunked copy, not one io.Copy per file.
func TestProgressDensity(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range rootFiles {
		w, _ := zw.Create(name)
		w.Write([]byte("x"))
	}
	w, _ := zw.Create("Browser/big.bin")
	chunk := bytes.Repeat([]byte{0xAB}, 1<<20)
	for i := 0; i < 24; i++ { // 24 MB single file
		w.Write(chunk)
	}
	w, _ = zw.Create("Profile/Default/Preferences")
	w.Write([]byte("{}"))
	zw.Close()

	base := t.TempDir()
	p := defaultPaths(base, filepath.Join(base, "Desktop"), filepath.Join(base, "Programs"))
	var events []int
	err := installFiles(buf.Bytes(), p, func(percent int, status string) {
		if status == installSteps[2] {
			events = append(events, percent)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(events) < 15 {
		t.Fatalf("too few progress events inside big file: %d (%v)", len(events), events)
	}
	for i := 1; i < len(events); i++ {
		if events[i] < events[i-1] {
			t.Fatalf("percent went backwards: %v", events)
		}
		if events[i]-events[i-1] > 6 {
			t.Fatalf("percent jumped %d -> %d (bar would look frozen)", events[i-1], events[i])
		}
	}
}

// The embedded logo must actually decode (PNG decoder registered)
// and contain the white V.
func TestLogoDecodes(t *testing.T) {
	b, err := os.ReadFile("logo.png")
	if err != nil {
		t.Skipf("logo.png missing: %v", err)
	}
	img, err := decodeLogo(b)
	if err != nil {
		t.Fatalf("logo does not decode: %v", err)
	}
	bounds := img.Bounds()
	white := 0
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, bl, a := img.At(x, y).RGBA()
			if a > 0x8000 && r > 0xE000 && g > 0xE000 && bl > 0xE000 {
				white++
			}
		}
	}
	if white < 500 {
		t.Fatalf("white V pixels: %d, logo would be invisible", white)
	}
}
