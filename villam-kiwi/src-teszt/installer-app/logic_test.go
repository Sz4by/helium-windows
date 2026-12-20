package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
	if !strings.HasSuffix(p.InstallDir, filepath.Join("Local", "VANTA-Teszt")) {
		t.Fatalf("install dir: %s", p.InstallDir)
	}
	sc := shortcuts(p)
	if len(sc) != 3 {
		t.Fatalf("want 3 shortcuts, got %d", len(sc))
	}
	names := map[string]bool{}
	for _, s := range sc {
		names[filepath.Base(s.LinkPath)] = true
		if !strings.HasPrefix(s.Target, p.InstallDir) {
			t.Fatalf("target outside install dir: %s", s.Target)
		}
	}
	for _, want := range []string{"VANTA Teszt.lnk", "Eltávolítás.lnk"} {
		if !names[want] {
			t.Fatalf("missing shortcut %s", want)
		}
	}
	reg := registryValues(p, 565016)
	if reg["DisplayName"] != "VANTA Teszt" || reg["Publisher"] != "Szaby" || reg["NoModify"] != 1 {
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
		if f.Name == "Vanta-Teszt.exe" {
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
		"Extensions/VantaGX/gx-button.js", "Extensions/VantaGX/manifest.json",
		"Extensions/VantaNTP/manifest.json", "Extensions/VantaTheme/manifest.json",
		"Profile/Default/Preferences") {
		if !seen[want] {
			t.Fatalf("payload missing %s", want)
		}
	}
	stage, err := os.ReadFile(filepath.Join("..", "..", "build", "VANTA-Teszt-PC", "Vanta-Teszt.exe"))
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
	for _, want := range []string{"Vanta-Teszt.exe", "Browser/VantaBrowser.exe",
		"Extensions/VantaGX/gx-button.js", "Extensions/VantaNTP/ntp.html",
		"Profile/Default/Preferences", "Vanta.ico"} {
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

// State machine: working shows no buttons and a status; error shows
// Ismét+Bezárás with a message and a stopped bar; retry returns to
// working immediately; done shows launch+Bezárás.
func TestUIStateMachine(t *testing.T) {
	m := newUIModel(false)
	gen, ok := m.beginWork()
	if !ok || m.State != uiWorking {
		t.Fatalf("begin: ok=%v state=%v", ok, m.State)
	}
	if len(m.buttons()) != 0 {
		t.Fatalf("working must have no buttons, got %v", m.buttons())
	}
	if strings.TrimSpace(m.message()) == "" {
		t.Fatal("working status must never be empty")
	}
	if m.canClose() {
		t.Fatal("X/Alt+F4 must be disabled while working")
	}
	// Double retry click must not start a second install.
	if _, ok := m.beginWork(); ok {
		t.Fatal("second beginWork while working must be refused")
	}
	if !m.progress(gen, 71, installSteps[2]) || m.Percent != 71 {
		t.Fatalf("progress: %d", m.Percent)
	}
	m.progress(gen, 40, "")
	if m.Percent != 71 || m.message() != installSteps[2] {
		t.Fatal("percent must not go backwards, empty status must not blank the text")
	}
	// Error at 71%: buttons + visible message, bar stopped.
	longErr := &os.PathError{Op: "open", Path: `C:\Users\Szaby\AppData\Local\VANTA\Browser\` + strings.Repeat("nagyonhosszufajlnev", 30) + ".dll", Err: os.ErrPermission}
	if !m.fail(gen, longErr) || m.State != uiError {
		t.Fatal("fail transition")
	}
	btns := m.buttons()
	if len(btns) != 2 || btns[0].Label != "Ismét" || btns[1].Label != "Bezárás" {
		t.Fatalf("error buttons: %v", btns)
	}
	if !strings.Contains(m.message(), "Hiba történt") || len([]rune(m.message())) > 260 {
		t.Fatalf("error message must be visible and fit: %q", m.message())
	}
	if m.progress(gen, 90, installSteps[2]) || m.Percent != 71 {
		t.Fatal("bar must stay stopped in error state")
	}
	if !m.canClose() {
		t.Fatal("close must be allowed in error state")
	}
	// Ismét: immediately back to working, buttons gone, status back.
	gen2, ok := m.beginWork()
	if !ok || gen2 == gen || m.State != uiWorking || m.Percent != 0 {
		t.Fatalf("retry: ok=%v gen %d->%d state=%v pct=%d", ok, gen, gen2, m.State, m.Percent)
	}
	if len(m.buttons()) != 0 || strings.TrimSpace(m.message()) == "" || m.ErrText != "" {
		t.Fatal("retry must hide buttons and restore status at once")
	}
	// Stale callbacks from the failed attempt are dropped.
	if m.progress(gen, 99, "régi") || m.fail(gen, longErr) || m.finish(gen) {
		t.Fatal("stale generation must be ignored")
	}
	if !m.progress(gen2, 100, installSteps[5]) || !m.finish(gen2) {
		t.Fatal("finish transition")
	}
	btns = m.buttons()
	if len(btns) != 2 || btns[0].Label != "VANTA Teszt indítása" || btns[1].Label != "Bezárás" {
		t.Fatalf("done buttons: %v", btns)
	}
	if !strings.Contains(m.message(), "VANTA Teszt kész") || m.Percent != 100 || !m.canClose() {
		t.Fatalf("done message/percent: %q %d", m.message(), m.Percent)
	}
}

// Running-browser state and uninstall flow button visibility.
func TestUIRunningAndUninstall(t *testing.T) {
	m := newUIModel(false)
	gen, _ := m.beginWork()
	if !m.markRunning(gen) || m.State != uiRunning || m.Percent != 0 {
		t.Fatal("running transition")
	}
	if len(m.buttons()) != 2 || m.buttons()[0].Label != "Ismét" {
		t.Fatalf("running buttons: %v", m.buttons())
	}
	if !strings.Contains(m.message(), "még fut") {
		t.Fatalf("running message: %q", m.message())
	}
	if _, ok := m.beginWork(); !ok || len(m.buttons()) != 0 {
		t.Fatal("retry from running must hide buttons")
	}

	u := newUIModel(true)
	if u.State != uiConfirmUninstall || len(u.buttons()) != 2 || u.buttons()[0].Label != "Eltávolítás" {
		t.Fatalf("uninstall confirm: %v %v", u.State, u.buttons())
	}
	if strings.TrimSpace(u.message()) == "" || !u.canClose() {
		t.Fatal("confirm message/close")
	}
	ugen, ok := u.beginWork()
	if !ok || len(u.buttons()) != 0 || u.message() != "Eltávolítás…" || u.canClose() {
		t.Fatal("uninstall working must have no buttons, status, no close")
	}
	if !u.finish(ugen) || len(u.buttons()) != 1 || u.buttons()[0].Label != "Bezárás" {
		t.Fatalf("uninstall done buttons: %v", u.buttons())
	}
	if !strings.Contains(u.message(), "Eltávolítva") {
		t.Fatalf("uninstall done message: %q", u.message())
	}
}

// Installer writes Google search + NetMozi popup allowance into the
// profile at install time (launcher sync alone did not land for the
// user); deliberate other search engines stay untouched.
func TestPatchInstalledProfile(t *testing.T) {
	base := t.TempDir()
	p := defaultPaths(base, filepath.Join(base, "Desktop"), filepath.Join(base, "Programs"))
	prefPath := filepath.Join(p.InstallDir, "Profile", "Default", "Preferences")
	os.MkdirAll(filepath.Dir(prefPath), 0o755)
	os.WriteFile(prefPath, []byte(`{"default_search_provider_data":{"template_url_data":{"short_name":"DuckDuckGo","url":"https://duckduckgo.com/?q={searchTerms}"}},"big":12345678901234567890}`), 0o644)
	if err := patchInstalledProfile(p); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(prefPath)
	if !strings.Contains(string(data), `"short_name":"Google"`) {
		t.Fatalf("Google not written: %s", data)
	}
	for _, origin := range popupAllowOrigins {
		if !strings.Contains(string(data), origin) {
			t.Fatalf("popup allowance missing %s: %s", origin, data)
		}
	}
	if !strings.Contains(string(data), "12345678901234567890") {
		t.Fatal("large int not preserved")
	}
	// Deliberate Bing stays.
	os.WriteFile(prefPath, []byte(`{"default_search_provider_data":{"template_url_data":{"short_name":"Bing"}}}`), 0o644)
	if err := patchInstalledProfile(p); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(prefPath)
	if !strings.Contains(string(data), `"short_name":"Bing"`) {
		t.Fatalf("deliberate search overwritten: %s", data)
	}
	// Missing profile is not an error.
	p2 := defaultPaths(t.TempDir(), base, base)
	if err := patchInstalledProfile(p2); err != nil {
		t.Fatal(err)
	}
}

// Own-process filter: only VANTA/Villam Kiwi exes from the install
// folders may be closed; other browsers/programs never.
func TestOwnProcessFilter(t *testing.T) {
	p := defaultPaths(`C:\Users\Szaby\AppData\Local`, `C:\Users\Szaby\Desktop`, `C:\Start\Programs`)
	procs := []processInfo{
		{100, `C:\Users\Szaby\AppData\Local\VANTA-Teszt\Browser\VantaBrowser.exe`},
		{101, `C:\Users\Szaby\AppData\Local\VANTA-Teszt\Vanta-Teszt.exe`},
		{102, `C:\Users\Szaby\AppData\Local\VANTA\Vanta.exe`},
		{103, `C:\Users\Szaby\AppData\Local\VillamKiwi\Browser\VillamKiwiBrowser.exe`},
		{104, `C:\Program Files\Google\Chrome\Application\chrome.exe`},
		{105, `C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`},
		{106, `C:\Users\Szaby\Downloads\VantaBrowser.exe`},                    // same name, foreign folder
		{107, `C:\Users\Szaby\AppData\Local\VANTA\Uninstall.exe`},             // installer/uninstaller: never
		{108, `C:\Users\Szaby\AppData\Local\VANTA2\Browser\VantaBrowser.exe`}, // prefix trick
		{109, `c:/users/szaby/appdata/local/vanta/browser/vantabrowser.exe`},  // case/slash variant
		{110, ``},
		{111, `C:\Users\Szaby\AppData\Local\VANTA\Browser\chrome.dll`},
	}
	own := selectOwnProcesses(p, procs, 999)
	got := map[int]bool{}
	for _, pr := range own {
		got[pr.PID] = true
	}
	for _, want := range []int{100, 101} {
		if !got[want] {
			t.Fatalf("own process %d not selected: %v", want, own)
		}
	}
	for _, notWant := range []int{102, 103, 104, 105, 106, 107, 108, 109, 110, 111} {
		if got[notWant] {
			t.Fatalf("foreign process %d must never be closed: %v", notWant, own)
		}
	}
	// Installer itself is excluded even if listed.
	if own := selectOwnProcesses(p, procs, 100); len(own) != 1 {
		t.Fatalf("self PID must be excluded: %v", own)
	}
}

// The user's 78% screenshot: error state must carry a visible
// Hungarian message, lines fitting the panel, Ismét+Bezárás.
func TestErrorMessageVisibleAt78(t *testing.T) {
	m := newUIModel(false)
	gen, _ := m.beginWork()
	m.progress(gen, 78, installSteps[2])
	locked := &os.PathError{Op: "open",
		Path: `C:\Users\Szaby\AppData\Local\VANTA\Browser\chrome.dll`,
		Err:  os.ErrPermission}
	// Raw Windows sharing-violation wording:
	lockedErr := &lockedSimError{msg: "open C:\\Users\\Szaby\\AppData\\Local\\VANTA\\Browser\\chrome.dll: The process cannot access the file because it is being used by another process."}
	_ = locked
	if !isLockedError(lockedErr) {
		t.Fatal("sharing violation must be detected as locked")
	}
	if !m.fail(gen, lockedErr) || m.State != uiError || m.Percent != 78 {
		t.Fatalf("fail at 78: state=%v pct=%d", m.State, m.Percent)
	}
	if m.message() != lockedBrowserMessage {
		t.Fatalf("locked message: %q", m.message())
	}
	lines := m.messageLines()
	if len(lines) == 0 || len(lines) > 3 {
		t.Fatalf("message lines: %v", lines)
	}
	for _, line := range lines {
		if strings.TrimSpace(line) == "" || len([]rune(line)) > 64 {
			t.Fatalf("line does not fit panel: %q", line)
		}
	}
	if !strings.Contains(strings.Join(lines, " "), "A VANTA Teszt még fut") {
		t.Fatalf("visible message missing: %v", lines)
	}
	btns := m.buttons()
	if len(btns) != 2 || btns[0].Label != "Ismét" || btns[1].Label != "Bezárás" {
		t.Fatalf("error buttons: %v", btns)
	}
	// Long generic error also wraps into fitting visible lines.
	m2 := newUIModel(false)
	g2, _ := m2.beginWork()
	m2.progress(g2, 78, installSteps[2])
	m2.fail(g2, &lockedSimError{msg: strings.Repeat("nagyonhosszuhibauzenet ", 40)})
	for _, line := range m2.messageLines() {
		if len([]rune(line)) > 64 {
			t.Fatalf("long error line overflow: %q", line)
		}
	}
	if !strings.Contains(m2.message(), "Hiba történt") {
		t.Fatalf("generic error message: %q", m2.message())
	}
}

type lockedSimError struct{ msg string }

func (e *lockedSimError) Error() string { return e.msg }

// Automatic close + retry: locked error closes own processes and
// retries once without Ismét; other errors do not retry.
func TestInstallWithAutoClose(t *testing.T) {
	lockedErr := &lockedSimError{msg: "open chrome.dll: The process cannot access the file because it is being used by another process."}
	attempts, closes := 0, 0
	err := installWithAutoClose(func() error {
		attempts++
		if attempts == 1 {
			return lockedErr
		}
		return nil
	}, func() error { closes++; return nil })
	if err != nil || attempts != 2 || closes != 1 {
		t.Fatalf("auto-close retry: err=%v attempts=%d closes=%d", err, attempts, closes)
	}
	// Non-lock error: no close, no retry.
	attempts, closes = 0, 0
	other := &lockedSimError{msg: "lemez megtelt"}
	err = installWithAutoClose(func() error { attempts++; return other },
		func() error { closes++; return nil })
	if err != other || attempts != 1 || closes != 0 {
		t.Fatalf("non-lock: err=%v attempts=%d closes=%d", err, attempts, closes)
	}
	// Still locked after close+retry: error surfaces for Ismét state.
	attempts = 0
	err = installWithAutoClose(func() error { attempts++; return lockedErr },
		func() error { return nil })
	if !isLockedError(err) || attempts != 2 {
		t.Fatalf("still locked: err=%v attempts=%d", err, attempts)
	}
	if formatInstallError(err) != lockedBrowserMessage {
		t.Fatalf("still-locked message: %q", formatInstallError(err))
	}
}

// Robust extraction: read-only existing file, partial Extensions from
// a stopped install, and reinstall over it must all succeed.
func TestRobustExtractPartialAndReadOnly(t *testing.T) {
	retryDelay = time.Millisecond
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range append(append([]string{}, rootFiles...),
		"Browser/VantaBrowser.exe", "Extensions/AdGuard/assets/fonts/Roboto-Flex-Regular.woff2",
		"Extensions/AdGuard/assets/icons/loading-19.png", "Szurok/x.txt",
		"Profile/Default/Preferences") {
		w, _ := zw.Create(name)
		w.Write([]byte("tartalom-" + name))
	}
	zw.Close()
	base := t.TempDir()
	p := defaultPaths(base, filepath.Join(base, "Desktop"), filepath.Join(base, "Programs"))
	// Partial previous install: 23-file style stop + read-only file.
	partial := filepath.Join(p.InstallDir, "Extensions", "AdGuard", "assets", "fonts", "Roboto-Flex-Regular.woff2")
	os.MkdirAll(filepath.Dir(partial), 0o755)
	os.WriteFile(partial, []byte("regi"), 0o444)
	os.MkdirAll(filepath.Join(p.InstallDir, "Browser"), 0o755)
	os.WriteFile(filepath.Join(p.InstallDir, "Browser", "chrome.dll"), []byte("regi"), 0o444)
	for i := 0; i < 2; i++ {
		if err := installFiles(buf.Bytes(), p, nil); err != nil {
			t.Fatalf("install %d: %v", i, err)
		}
	}
	got, err := os.ReadFile(filepath.Join(p.InstallDir, "Extensions", "AdGuard", "assets", "icons", "loading-19.png"))
	if err != nil || !strings.Contains(string(got), "loading-19") {
		t.Fatalf("file after partial stop missing: %v", err)
	}
}

// Error panel: full error first line visible, long paths wrapped.
func TestErrorLinesLongPath(t *testing.T) {
	err := &lockedSimError{msg: `open C:\Users\Szaby\AppData\Local\VANTA\Extensions\AdGuard\assets\icons\loading-19.png: access denied xyz`}
	lines := wrapMessageLines(formatInstallError(err), 64)
	if len(lines) == 0 || len(lines) > 4 {
		t.Fatalf("lines: %v", lines)
	}
	if !strings.HasPrefix(lines[0], "Hiba történt") {
		t.Fatalf("first line must show the error: %v", lines)
	}
	joined := strings.Join(lines, " ")
	if !strings.Contains(joined, "telepito-naplo.txt") || !strings.Contains(joined, "Ismét") {
		t.Fatalf("log hint / retry missing: %v", lines)
	}
	for _, l := range lines {
		if len([]rune(l)) > 64 {
			t.Fatalf("line overflow: %q", l)
		}
	}
}

// Install log is written with steps and errors.
func TestInstallLogWritten(t *testing.T) {
	base := t.TempDir()
	p := defaultPaths(base, base, base)
	path := openInstallLog(p)
	if path == "" {
		t.Fatal("log not opened")
	}
	logf("teszt lépés")
	closeInstallLog()
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), "teszt lépés") {
		t.Fatalf("log content: %v %q", err, data)
	}
	if filepath.Base(path) != "telepito-naplo.txt" {
		t.Fatalf("log name: %s", path)
	}
}

// Corrupted download simulation: payload bytes flipped mid-stream
// (the user's "flate: corrupt input" log). Verification must stop
// the install before anything existing is renamed or overwritten.
func TestCorruptPayloadStopsBeforeTouching(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("Browser/chrome.dll")
	w.Write(bytes.Repeat([]byte("VANTA"), 200000))
	w2, _ := zw.Create("Vanta.exe")
	w2.Write([]byte("launcher"))
	zw.Close()
	payload := buf.Bytes()
	// Flip bytes inside the compressed chrome.dll stream.
	for i := 100; i < 200 && i < len(payload); i++ {
		payload[i] ^= 0xFF
	}

	base := t.TempDir()
	p := defaultPaths(base, filepath.Join(base, "Desktop"), filepath.Join(base, "Programs"))
	os.MkdirAll(filepath.Join(p.InstallDir, "Browser"), 0o755)
	os.WriteFile(filepath.Join(p.InstallDir, "Browser", "chrome.dll"), []byte("old-working"), 0o644)
	os.WriteFile(filepath.Join(p.InstallDir, "Vanta.exe"), []byte("old-launcher"), 0o644)

	err := installFiles(payload, p, nil)
	if err == nil {
		t.Fatal("corrupt payload: want error, got nil")
	}
	if !strings.Contains(err.Error(), corruptPayloadMessage) {
		t.Fatalf("error should carry the Hungarian message: %v", err)
	}
	if got := formatInstallError(err); got != corruptPayloadMessage {
		t.Fatalf("formatted error: %q", got)
	}
	b, _ := os.ReadFile(filepath.Join(p.InstallDir, "Browser", "chrome.dll"))
	if string(b) != "old-working" {
		t.Fatalf("existing chrome.dll touched: %q", b)
	}
	b, _ = os.ReadFile(filepath.Join(p.InstallDir, "Vanta.exe"))
	if string(b) != "old-launcher" {
		t.Fatalf("existing launcher touched: %q", b)
	}
	entries, _ := os.ReadDir(p.InstallDir)
	for _, e := range entries {
		if strings.Contains(e.Name(), ".regi-") {
			t.Fatalf("folder renamed aside despite corrupt payload: %s", e.Name())
		}
	}

	// NUL-byte entry name is rejected by verification and extraction.
	var buf2 bytes.Buffer
	zw2 := zip.NewWriter(&buf2)
	wn, _ := zw2.Create("Extensions/Bitwarden/content\x00/bootstrap-autofill.js")
	wn.Write([]byte("x"))
	zw2.Close()
	if err := verifyPayload(buf2.Bytes(), nil); err == nil ||
		!strings.Contains(err.Error(), corruptPayloadMessage) {
		t.Fatalf("NUL name verify: %v", err)
	}
	err = extractPayload(buf2.Bytes(), filepath.Join(base, "out"),
		func(string) bool { return true }, 0, 100, "", nil)
	if err == nil || !strings.Contains(err.Error(), corruptPayloadMessage) {
		t.Fatalf("NUL name extract: %v", err)
	}
}

func TestAutoCloseExcludesSelfAndParent(t *testing.T) {
	p := paths{InstallDir: `C:\Users\Szaby\AppData\Local\VANTA-Teszt`}
	procs := []processInfo{
		{PID: 100, ExePath: `C:\Users\Szaby\AppData\Local\VANTA-Teszt\Vanta-Teszt.exe`},
		{PID: 200, ExePath: `C:\Users\Szaby\AppData\Local\VANTA-Teszt\Browser\VantaBrowser.exe`},
		{PID: 300, ExePath: `C:\Users\Szaby\AppData\Local\VANTA-Teszt\Browser\VantaBrowser.exe`},
	}
	got := selectOwnProcesses(p, procs, 100, 200)
	if len(got) != 1 || got[0].PID != 300 {
		t.Fatalf("self+parent must be excluded, got %+v", got)
	}
}

func TestErrorMessageLinesFitPanel(t *testing.T) {
	err := fmt.Errorf("Vanta.exe: open C:\\Users\\Szaby\\AppData\\Local\\VANTA\\Vanta.exe: Access is denied")
	lines := wrapMessageLines(formatInstallError(err), 64)
	if len(lines) > 4 {
		t.Fatalf("error lines overflow panel: %d %q", len(lines), lines)
	}
	if len(lines) == 0 || lines[0] == "" {
		t.Fatalf("first error line missing: %q", lines)
	}
}
