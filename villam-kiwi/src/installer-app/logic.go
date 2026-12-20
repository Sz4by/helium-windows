package main

// Platform-independent install logic for the VANTA installer app.
// Mirrors src/installer.nsi (the NSIS installer kept as fallback).

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	_ "image/png" // logo.png decoder; without this image.Decode fails and no logo is drawn
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// decodeLogo decodes the embedded VANTA logo PNG.
func decodeLogo(png []byte) (image.Image, error) {
	img, _, err := image.Decode(bytes.NewReader(png))
	return img, err
}

const (
	appName    = "VANTA"
	appVersion = "0.23.4.1"
	publisher  = "Szaby"
)

// rootFiles are refreshed on every install, exactly like the NSIS script.
var rootFiles = []string{
	"Vanta.exe",
	"AdGuard bekapcsolasa.exe",
	"Bitwarden bekapcsolasa.exe",
	"Vanta-Gaming.exe",
	"Vanta.ico",
	"Vanta.png",
	"OLVASD-EL.txt",
	"VERZIO.txt",
	"Frissites.ps1",
}

// programDirs are removed and re-extracted on every install.
var programDirs = []string{"Browser", "Extensions", "Szurok"}

// Status steps in display order (Hungarian, shown in the window).
var installSteps = []string{
	"Ellenőrzés…",
	"VANTA telepítése…",
	"Böngészőmotor és bővítmények telepítése…",
	"Profil átköltöztetése…",
	"Parancsikonok létrehozása…",
	"Kész.",
}

type paths struct {
	InstallDir string // %LOCALAPPDATA%\VANTA
	OldDir     string // %LOCALAPPDATA%\VillamKiwi
	Desktop    string
	Programs   string // Start menu Programs
}

func defaultPaths(localAppData, desktop, programs string) paths {
	return paths{
		InstallDir: filepath.Join(localAppData, "VANTA"),
		OldDir:     filepath.Join(localAppData, "VillamKiwi"),
		Desktop:    desktop,
		Programs:   programs,
	}
}

type profileAction int

const (
	profileKeep    profileAction = iota // existing VANTA profile: never touch
	profileMigrate                      // copy old VillamKiwi profile
	profileFresh                        // extract stage profile from payload
)

func dirHasFiles(dir string) bool {
	entries, err := os.ReadDir(dir)
	return err == nil && len(entries) > 0
}

// decideProfile mirrors the NSIS logic: existing profile wins, then
// migration from the old VillamKiwi profile, then the stage profile.
func decideProfile(p paths) profileAction {
	if dirHasFiles(filepath.Join(p.InstallDir, "Profile")) {
		return profileKeep
	}
	if dirHasFiles(filepath.Join(p.OldDir, "Profile")) {
		return profileMigrate
	}
	return profileFresh
}

// browserExePaths are the executables whose lock means "browser running".
func browserExePaths(p paths) []string {
	return []string{
		filepath.Join(p.InstallDir, "Browser", "VantaBrowser.exe"),
		filepath.Join(p.OldDir, "Browser", "VillamKiwiBrowser.exe"),
	}
}

// fileLocked reports whether an existing file cannot be opened for
// append (a running browser locks its exe on Windows).
func fileLocked(path string) bool {
	if _, err := os.Stat(path); err != nil {
		return false
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		return true
	}
	f.Close()
	return false
}

func runningBrowser(p paths) string {
	for _, exe := range browserExePaths(p) {
		if fileLocked(exe) {
			return exe
		}
	}
	return ""
}

// progressFn receives 0..100 percent and a Hungarian status line.
type progressFn func(percent int, status string)

// ---------- install log ----------
// The 2026-12-20 deterministic extraction stop on the user's PC could
// not be diagnosed from the window: the error panel showed only the
// retry line. The installer now logs every step and the full error
// with file path to telepito-naplo.txt in the install folder
// (TEMP fallback), so any failure is diagnosable afterwards.
var (
	logMu   sync.Mutex
	logFile *os.File
	logPath string
)

func openInstallLog(p paths) string {
	logMu.Lock()
	defer logMu.Unlock()
	if logFile != nil {
		return logPath
	}
	candidates := []string{filepath.Join(p.InstallDir, "telepito-naplo.txt"),
		filepath.Join(os.TempDir(), "vanta-telepito-naplo.txt")}
	for _, c := range candidates {
		os.MkdirAll(filepath.Dir(c), 0o755)
		if f, err := os.OpenFile(c, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
			logFile, logPath = f, c
			fmt.Fprintf(f, "\n=== VANTA telepítő %s ===\n", time.Now().Format("2006-01-02 15:04:05"))
			return c
		}
	}
	return ""
}

func logf(format string, args ...interface{}) {
	logMu.Lock()
	defer logMu.Unlock()
	if logFile == nil {
		return
	}
	fmt.Fprintf(logFile, "%s "+format+"\n", append([]interface{}{time.Now().Format("15:04:05")}, args...)...)
	logFile.Sync()
}

func closeInstallLog() {
	logMu.Lock()
	defer logMu.Unlock()
	if logFile != nil {
		logFile.Close()
		logFile, logPath = nil, ""
	}
}

// retryDelay is shortened in tests.
var retryDelay = 400 * time.Millisecond

// makeWritable clears read-only attributes that block overwriting.
func makeWritable(path string) {
	if st, err := os.Stat(path); err == nil && !st.IsDir() {
		os.Chmod(path, 0o666)
	}
}

// removeDirRobust removes a program dir even when a file inside is
// transiently locked (Defender scanning chrome.dll right after the
// previous extraction is the prime suspect for the deterministic
// retry failure: RemoveAll hit the locked file, auto-close found no
// own process, retry hit the same lock). Rename-aside first: a
// locked file can usually be renamed even when it cannot be deleted
// or truncated; the aside copy is then deleted best-effort.
func removeDirRobust(dir string) error {
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return nil
	}
	aside := fmt.Sprintf("%s.regi-%d", dir, time.Now().UnixNano())
	for attempt := 0; attempt < 6; attempt++ {
		if err := os.Rename(dir, aside); err == nil {
			logf("mappa félretéve: %s", aside)
			go os.RemoveAll(aside)
			return nil
		}
		filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() {
				os.Chmod(path, 0o666)
			}
			return nil
		})
		time.Sleep(retryDelay)
	}
	var lastErr error
	for attempt := 0; attempt < 6; attempt++ {
		if lastErr = os.RemoveAll(dir); lastErr == nil {
			return nil
		}
		logf("mappa törlése sikertelen (%d): %s: %v", attempt+1, dir, lastErr)
		time.Sleep(retryDelay)
	}
	return fmt.Errorf("%s törlése nem sikerült: %w", dir, lastErr)
}

// payloadInfo summarises the embedded zip for tests and sizing.
func payloadInfo(payload []byte) (files int, totalBytes int64, err error) {
	r, err := zip.NewReader(bytes.NewReader(payload), int64(len(payload)))
	if err != nil {
		return 0, 0, err
	}
	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			continue
		}
		files++
		totalBytes += int64(f.UncompressedSize64)
	}
	return files, totalBytes, nil
}

// corruptPayloadMessage is shown when the embedded payload fails the
// pre-install integrity check (the user's download was corrupted:
// "flate: corrupt input" mid-extraction, then a NUL-byte path).
const corruptPayloadMessage = "A letöltött telepítő sérült. Töltsd le újra a VANTA-Setup.exe fájlt."

// verifyPayload decompresses every payload entry and checks its CRC
// and size BEFORE anything is touched on disk, so a corrupted
// download stops with a clear message instead of half-installing
// over a working VANTA. Entry names with NUL bytes are rejected.
func verifyPayload(payload []byte, prog progressFn) error {
	r, err := zip.NewReader(bytes.NewReader(payload), int64(len(payload)))
	if err != nil {
		logf("HIBA payload ellenőrzés: %v", err)
		return fmt.Errorf("%s (%v)", corruptPayloadMessage, err)
	}
	var total, done int64
	for _, f := range r.File {
		if !f.FileInfo().IsDir() {
			total += int64(f.UncompressedSize64)
		}
	}
	for _, f := range r.File {
		if strings.ContainsRune(f.Name, '\x00') {
			logf("HIBA payload ellenőrzés: null bájtos fájlnév a csomagban")
			return fmt.Errorf("%s (null bájtos fájlnév)", corruptPayloadMessage)
		}
		if f.FileInfo().IsDir() {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			logf("HIBA payload ellenőrzés: %s: %v", f.Name, err)
			return fmt.Errorf("%s (%s: %v)", corruptPayloadMessage, f.Name, err)
		}
		n, copyErr := io.Copy(io.Discard, rc)
		rc.Close()
		if copyErr != nil {
			logf("HIBA payload ellenőrzés: %s: %v", f.Name, copyErr)
			return fmt.Errorf("%s (%s: %v)", corruptPayloadMessage, f.Name, copyErr)
		}
		if n != int64(f.UncompressedSize64) {
			logf("HIBA payload ellenőrzés: %s: méret %d, várt %d", f.Name, n, f.UncompressedSize64)
			return fmt.Errorf("%s (%s: mérethiba)", corruptPayloadMessage, f.Name)
		}
		done += n
		if prog != nil && total > 0 {
			prog(int(2*done/total), installSteps[0])
		}
	}
	logf("payload ellenőrzés rendben: %d fájl, %d bájt", len(r.File), total)
	return nil
}

// extractPayload writes payload entries under dest. include decides per
// entry (slash-separated zip name); progress is reported by bytes.
func extractPayload(payload []byte, dest string, include func(name string) bool, from, to int, status string, prog progressFn) error {
	r, err := zip.NewReader(bytes.NewReader(payload), int64(len(payload)))
	if err != nil {
		return fmt.Errorf("a telepítőcsomag sérült: %w", err)
	}
	var total int64
	for _, f := range r.File {
		if !f.FileInfo().IsDir() && include(f.Name) {
			total += int64(f.UncompressedSize64)
		}
	}
	var done int64
	for _, f := range r.File {
		if f.FileInfo().IsDir() || !include(f.Name) {
			continue
		}
		if strings.ContainsRune(f.Name, '\x00') {
			logf("HIBA kicsomagolás: null bájtos fájlnév a csomagban")
			return fmt.Errorf("%s (null bájtos fájlnév)", corruptPayloadMessage)
		}
		target := filepath.Join(dest, filepath.FromSlash(f.Name))
		if !strings.HasPrefix(target, filepath.Clean(dest)+string(os.PathSeparator)) {
			return fmt.Errorf("érvénytelen fájlútvonal a csomagban: %s", f.Name)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return fmt.Errorf("%s: %w", f.Name, err)
		}
		// Per-file retry with backoff: a transient lock (Defender
		// scanning a just-written file) must not kill the install.
		// A locked existing file is renamed aside and rewritten.
		var lastErr error
		var written int64
		for attempt := 0; attempt < 6; attempt++ {
			makeWritable(target)
			rc, err := f.Open()
			if err != nil {
				lastErr = err
			} else {
				out, oerr := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
				if oerr != nil {
					rc.Close()
					lastErr = oerr
					aside := fmt.Sprintf("%s.regi-%d", target, time.Now().UnixNano())
					if rerr := os.Rename(target, aside); rerr == nil {
						logf("zárolt fájl félretéve: %s", target)
						go os.Remove(aside)
					}
				} else {
					buf := make([]byte, 1<<20)
					written = 0
					for {
						n, rerr := rc.Read(buf)
						if n > 0 {
							if _, werr := out.Write(buf[:n]); werr != nil {
								lastErr = werr
								break
							}
							written += int64(n)
							if prog != nil && total > 0 {
								prog(from+int(int64(to-from)*(done+written)/total), status)
							}
						}
						if rerr != nil {
							if rerr != io.EOF {
								lastErr = rerr
							} else {
								lastErr = nil
							}
							break
						}
					}
					rc.Close()
					if cerr := out.Close(); cerr != nil && lastErr == nil {
						lastErr = cerr
					}
					if lastErr == nil {
						break
					}
				}
			}
			logf("fájl írása sikertelen (%d/6): %s: %v", attempt+1, f.Name, lastErr)
			time.Sleep(retryDelay * time.Duration(attempt+1))
		}
		if lastErr != nil {
			return fmt.Errorf("%s kicsomagolása nem sikerült: %w", f.Name, lastErr)
		}
		done += written
	}
	return nil
}

// copyTreeProgress copies a tree in chunks, reporting byte progress so
// profile migration also keeps the bar moving.
func copyTreeProgress(src, dest string, from, to int, status string, prog progressFn) error {
	var total, done int64
	filepath.Walk(src, func(_ string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			total += info.Size()
		}
		return nil
	})
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dest, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			logf("HIBA profil másolás mappa: %s: %v", rel, err)
			return fmt.Errorf("%s: %w", rel, err)
		}
		makeWritable(target)
		out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		buf := make([]byte, 1<<20)
		var copyErr error
		for {
			var n int
			n, copyErr = in.Read(buf)
			if n > 0 {
				if _, werr := out.Write(buf[:n]); werr != nil {
					copyErr = werr
					break
				}
				done += int64(n)
				if prog != nil && total > 0 {
					prog(from+int(int64(to-from)*done/total), status)
				}
			}
			if copyErr != nil {
				break
			}
		}
		closeErr := out.Close()
		if copyErr != nil && copyErr != io.EOF {
			return copyErr
		}
		return closeErr
	})
}

// shortcut describes one .lnk the installer creates.
type shortcut struct {
	LinkPath string
	Target   string
	IconPath string
}

func shortcuts(p paths) []shortcut {
	start := filepath.Join(p.Programs, "VANTA")
	icon := filepath.Join(p.InstallDir, "Vanta.ico")
	mk := func(dir, name, target string) shortcut {
		return shortcut{filepath.Join(dir, name), filepath.Join(p.InstallDir, target), icon}
	}
	return []shortcut{
		mk(p.Desktop, "VANTA.lnk", "Vanta.exe"),
		mk(start, "VANTA.lnk", "Vanta.exe"),
		mk(p.Desktop, "VANTA Gaming.lnk", "Vanta-Gaming.exe"),
		mk(start, "VANTA Gaming.lnk", "Vanta-Gaming.exe"),
		mk(start, "AdGuard bekapcsolása.lnk", "AdGuard bekapcsolasa.exe"),
		mk(start, "VANTA Jelszóval.lnk", "Bitwarden bekapcsolasa.exe"),
		{filepath.Join(start, "Eltávolítás.lnk"), filepath.Join(p.InstallDir, "Uninstall.exe"), icon},
	}
}

func oldShortcuts(p paths) []string {
	return []string{
		filepath.Join(p.Desktop, "Villám Kiwi.lnk"),
		filepath.Join(p.Desktop, "Villám Kiwi Gaming.lnk"),
		filepath.Join(p.Programs, "Villám Kiwi"),
	}
}

// registryValues mirrors the NSIS uninstall registry entries.
func registryValues(p paths, estimatedSizeKB int) map[string]interface{} {
	return map[string]interface{}{
		"DisplayName":          appName,
		"UninstallString":      `"` + filepath.Join(p.InstallDir, "Uninstall.exe") + `"`,
		"QuietUninstallString": `"` + filepath.Join(p.InstallDir, "Uninstall.exe") + `" /S`,
		"DisplayIcon":          filepath.Join(p.InstallDir, "Vanta.ico"),
		"DisplayVersion":       appVersion,
		"Publisher":            publisher,
		"EstimatedSize":        estimatedSizeKB,
		"NoModify":             1,
		"NoRepair":             1,
	}
}

// installFiles performs the file part of the install (everything except
// shortcuts/registry, which are Windows-specific). It is also what the
// self-install simulation test runs on Linux.
func installFiles(payload []byte, p paths, prog progressFn) error {
	return installFilesVerified(payload, p, prog, false)
}

// installFilesVerified runs the install; unless the caller already
// verified the payload, integrity is checked first, before any
// existing folder is renamed aside or file overwritten.
func installFilesVerified(payload []byte, p paths, prog progressFn, verified bool) error {
	logf("telepítés indul: %s", p.InstallDir)
	if !verified {
		if prog != nil {
			prog(0, installSteps[0])
		}
		if err := verifyPayload(payload, prog); err != nil {
			return err
		}
	}
	if prog != nil {
		prog(2, installSteps[1])
	}
	if err := os.MkdirAll(p.InstallDir, 0o755); err != nil {
		logf("HIBA telepítési mappa: %v", err)
		return err
	}
	logf("gyökérfájlok kicsomagolása indul")
	rootSet := map[string]bool{}
	for _, f := range rootFiles {
		rootSet[f] = true
	}
	if err := extractPayload(payload, p.InstallDir, func(name string) bool {
		return rootSet[name]
	}, 2, 6, installSteps[1], prog); err != nil {
		logf("HIBA gyökérfájlok: %v", err)
		return err
	}
	logf("gyökérfájlok kész")

	if prog != nil {
		prog(6, installSteps[2])
	}
	for _, dir := range programDirs {
		if err := removeDirRobust(filepath.Join(p.InstallDir, dir)); err != nil {
			logf("HIBA program mappa: %v", err)
			return err
		}
	}
	logf("program mappák tiszták, kicsomagolás indul")
	if err := extractPayload(payload, p.InstallDir, func(name string) bool {
		for _, dir := range programDirs {
			if strings.HasPrefix(name, dir+"/") {
				return true
			}
		}
		return false
	}, 6, 88, installSteps[2], prog); err != nil {
		logf("HIBA kicsomagolás: %v", err)
		return err
	}
	logf("kicsomagolás kész")

	if prog != nil {
		prog(88, installSteps[3])
	}
	switch decideProfile(p) {
	case profileKeep:
		// Never overwrite user data.
	case profileMigrate:
		if err := copyTreeProgress(filepath.Join(p.OldDir, "Profile"), filepath.Join(p.InstallDir, "Profile"), 88, 94, installSteps[3], prog); err != nil {
			return fmt.Errorf("a profil átköltöztetése nem sikerült: %w", err)
		}
	case profileFresh:
		if err := extractPayload(payload, p.InstallDir, func(name string) bool {
			return strings.HasPrefix(name, "Profile/")
		}, 88, 94, installSteps[3], prog); err != nil {
			return err
		}
	}
	if prog != nil {
		prog(94, installSteps[4])
	}
	return nil
}

// uninstallFiles removes program files but keeps Profile, like NSIS.
func uninstallFiles(p paths, prog progressFn) error {
	steps := []struct {
		percent int
		status  string
		fn      func() error
	}{
		{10, "Böngészőmotor eltávolítása…", func() error {
			for _, dir := range programDirs {
				if err := removeDirRobust(filepath.Join(p.InstallDir, dir)); err != nil {
					return err
				}
			}
			return nil
		}},
		{70, "Fájlok eltávolítása…", func() error {
			for _, f := range append(append([]string{}, rootFiles...), "Uninstall.exe") {
				if err := os.Remove(filepath.Join(p.InstallDir, f)); err != nil && !os.IsNotExist(err) {
					return err
				}
			}
			return nil
		}},
		{90, "Parancsikonok eltávolítása…", func() error {
			os.Remove(filepath.Join(p.Desktop, "VANTA.lnk"))
			os.Remove(filepath.Join(p.Desktop, "VANTA Gaming.lnk"))
			return os.RemoveAll(filepath.Join(p.Programs, "VANTA"))
		}},
	}
	for _, s := range steps {
		if prog != nil {
			prog(s.percent, s.status)
		}
		if err := s.fn(); err != nil {
			return err
		}
	}
	// Removes install dir only if empty (Profile kept => dir stays).
	os.Remove(p.InstallDir)
	if prog != nil {
		prog(100, "Eltávolítva. A profilod megmaradt.")
	}
	return nil
}

// ---------- installer UI state machine ----------
// Strict states: while working there are NO buttons, only logo, title,
// feature line, status text and the progress bar. Buttons exist only in
// running/error (Ismét + Bezárás), done (launch + Bezárás) and the
// uninstall confirm. Retry returns to working immediately. A generation
// counter makes stale goroutine callbacks from a previous attempt
// harmless, and beginWork refuses a second concurrent install
// (double-clicked Ismét must not extract twice into the same folder).

type uiState int

const (
	uiWorking uiState = iota
	uiRunning         // browser running, ask retry
	uiDone
	uiError
	uiConfirmUninstall
)

type uiButton struct {
	Label   string
	ID      string
	Primary bool
	Width   int
}

type uiModel struct {
	State     uiState
	Percent   int
	Status    string
	ErrText   string
	Uninstall bool
	Gen       int
}

func newUIModel(uninstall bool) uiModel {
	m := uiModel{State: uiWorking, Uninstall: uninstall}
	if uninstall {
		m.State = uiConfirmUninstall
	}
	return m
}

// beginWork enters working state. It returns ok=false when an install
// is already running, so a double retry click cannot start a second one.
func (m *uiModel) beginWork() (gen int, ok bool) {
	if m.State == uiWorking && m.Gen > 0 {
		return m.Gen, false
	}
	m.Gen++
	m.State = uiWorking
	m.Percent = 0
	m.ErrText = ""
	if m.Uninstall {
		m.Status = "Eltávolítás…"
	} else {
		m.Status = installSteps[0]
	}
	return m.Gen, true
}

// progress applies a progress callback only for the current attempt
// while working; stale callbacks after error/done are dropped, so the
// bar stays stopped in the error state.
func (m *uiModel) progress(gen, percent int, status string) bool {
	if gen != m.Gen || m.State != uiWorking {
		return false
	}
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	if percent > m.Percent {
		m.Percent = percent
	}
	if strings.TrimSpace(status) != "" {
		m.Status = status
	}
	return true
}

func (m *uiModel) markRunning(gen int) bool {
	if gen != m.Gen || m.State != uiWorking {
		return false
	}
	m.State = uiRunning
	m.Percent = 0
	return true
}

// lockedBrowserMessage is shown when even the automatic close could
// not free the files.
const lockedBrowserMessage = "A VANTA még fut. Zárd be teljesen a böngészőt, majd nyomd meg az Ismét gombot."

// isLockedError reports whether an install error is a file lock held
// by a still-running browser process (window closed, process alive
// in the background: the user's 78% screenshot case).
func isLockedError(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	for _, marker := range []string{
		"being used by another process",
		"sharing violation",
		"access is denied",
		"hozzáférés megtagadva",
		"a fájlt egy másik folyamat használja",
	} {
		if strings.Contains(s, marker) {
			return true
		}
	}
	return false
}

// formatInstallError keeps the message short enough to always fit the
// window text box; a long raw path error must never overflow into
// invisibility (the user would see buttons with no explanation).
// Locked-file errors get the concrete Hungarian instruction instead
// of the raw Windows path error.
func formatInstallError(err error) string {
	if err != nil && strings.Contains(err.Error(), corruptPayloadMessage) {
		return corruptPayloadMessage
	}
	if isLockedError(err) {
		return lockedBrowserMessage
	}
	msg := "ismeretlen hiba"
	if err != nil && strings.TrimSpace(err.Error()) != "" {
		msg = strings.TrimSpace(err.Error())
	}
	const maxRunes = 42
	if r := []rune(msg); len(r) > maxRunes {
		msg = string(r[:maxRunes]) + "…"
	}
	return "Hiba történt: " + msg + "\nRészletek a telepito-naplo.txt fájlban.\nNyomd meg az Ismét gombot."
}

// wrapMessageLines splits a message into display lines that provably
// fit the 640px message panel at 16px Segoe UI. The GUI draws these
// lines one by one (single-line DrawText), never one word-wrapped
// block: a long multi-line block can overflow its rect and paint
// nothing, which is how the user got Ismét+Bezárás with no message.
func wrapMessageLines(msg string, maxRunes int) []string {
	if maxRunes <= 0 {
		maxRunes = 64
	}
	var lines []string
	for _, para := range strings.Split(msg, "\n") {
		var words []string
		for _, w := range strings.Fields(para) {
			for len([]rune(w)) > maxRunes {
				words = append(words, string([]rune(w)[:maxRunes]))
				w = string([]rune(w)[maxRunes:])
			}
			words = append(words, w)
		}
		if len(words) == 0 {
			continue
		}
		line := words[0]
		for _, w := range words[1:] {
			if len([]rune(line))+1+len([]rune(w)) > maxRunes {
				lines = append(lines, line)
				line = w
			} else {
				line += " " + w
			}
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return []string{"Hiba történt. Nyomd meg az Ismét gombot."}
	}
	if len(lines) > 4 {
		lines = lines[:4]
		lines[3] = strings.TrimSuffix(lines[3], "…") + "…"
	}
	return lines
}

// messageLines is what the GUI paints, line by line.
func (m uiModel) messageLines() []string {
	return wrapMessageLines(m.message(), 64)
}

// ---------- own-process detection (automatic close) ----------
// The browser window can be closed while its processes stay alive in
// the background and lock chrome.dll / the exe (user screenshot:
// installer stopped at 78% with no visible browser). The installer
// therefore closes its own processes itself before installing and
// again on a locked-file error, then continues automatically.

type processInfo struct {
	PID     int
	ExePath string
}

// ownExeNames are the executables the installer may close. Only when
// they run from the install / old-install folder (see isOwnProcess).
var ownExeNames = map[string]bool{
	"vantabrowser.exe":           true,
	"vanta.exe":                  true,
	"vanta-gaming.exe":           true,
	"adguard bekapcsolasa.exe":   true,
	"bitwarden bekapcsolasa.exe": true,
	"villamkiwibrowser.exe":      true,
	"villamkiwi.exe":             true,
	"villamkiwi-gaming.exe":      true,
}

func normalizeWinPath(s string) string {
	s = strings.ReplaceAll(s, "/", `\`)
	s = strings.TrimSpace(s)
	for strings.Contains(s, `\\`) {
		s = strings.ReplaceAll(s, `\\`, `\`)
	}
	return strings.ToLower(strings.TrimSuffix(s, `\`))
}

// isOwnProcess: only processes whose exe lives under the VANTA or old
// VillamKiwi install folder AND whose name is one of ours. A Chrome /
// Edge / other program, or a same-named exe elsewhere, is never closed.
func isOwnProcess(p paths, exePath string) bool {
	norm := normalizeWinPath(exePath)
	if norm == "" {
		return false
	}
	base := norm
	if i := strings.LastIndex(norm, `\`); i >= 0 {
		base = norm[i+1:]
	}
	if !ownExeNames[base] {
		return false
	}
	for _, dir := range []string{p.InstallDir, p.OldDir} {
		d := normalizeWinPath(dir)
		if d != "" && (norm == d || strings.HasPrefix(norm, d+`\`)) {
			return true
		}
	}
	return false
}

// selectOwnProcesses filters a process list to closable own processes,
// never the installer itself.
func selectOwnProcesses(p paths, procs []processInfo, selfPID int, excludePIDs ...int) []processInfo {
	excluded := map[int]bool{selfPID: true}
	for _, pid := range excludePIDs {
		if pid > 0 {
			excluded[pid] = true
		}
	}
	var out []processInfo
	for _, pr := range procs {
		if pr.PID <= 0 || excluded[pr.PID] {
			continue
		}
		if isOwnProcess(p, pr.ExePath) {
			out = append(out, pr)
		}
	}
	return out
}

// installWithAutoClose runs install; on a locked-file error it closes
// the own browser processes and retries once automatically, without
// the user pressing Ismét. Non-lock errors are returned at once.
func installWithAutoClose(install func() error, closeOwn func() error) error {
	err := install()
	if err == nil || !isLockedError(err) {
		return err
	}
	if cerr := closeOwn(); cerr != nil {
		return err
	}
	return install()
}

func (m *uiModel) fail(gen int, err error) bool {
	if gen != m.Gen || m.State != uiWorking {
		return false
	}
	m.State = uiError
	m.ErrText = formatInstallError(err)
	return true
}

func (m *uiModel) finish(gen int) bool {
	if gen != m.Gen || m.State != uiWorking {
		return false
	}
	m.State = uiDone
	m.Percent = 100
	m.ErrText = ""
	if m.Uninstall {
		m.Status = "Eltávolítva. A profilod megmaradt."
	} else {
		m.Status = installSteps[len(installSteps)-1]
	}
	return true
}

func (m uiModel) canClose() bool { return m.State != uiWorking }

// buttons is the single source of truth for button visibility.
func (m uiModel) buttons() []uiButton {
	switch m.State {
	case uiDone:
		if m.Uninstall {
			return []uiButton{{"Bezárás", "close", true, 180}}
		}
		return []uiButton{
			{"VANTA indítása", "launch", true, 220},
			{"Bezárás", "close", false, 160},
		}
	case uiRunning, uiError:
		return []uiButton{
			{"Ismét", "retry", true, 180},
			{"Bezárás", "close", false, 160},
		}
	case uiConfirmUninstall:
		return []uiButton{
			{"Eltávolítás", "uninstall", true, 200},
			{"Mégse", "close", false, 160},
		}
	}
	return nil // uiWorking: no buttons, ever
}

// message is never empty in any state.
func (m uiModel) message() string {
	switch m.State {
	case uiRunning:
		return lockedBrowserMessage + "\nA profilod, beállításaid és szűrőid megmaradnak."
	case uiError:
		if strings.TrimSpace(m.ErrText) != "" {
			return m.ErrText
		}
		return formatInstallError(nil)
	case uiDone:
		if m.Uninstall {
			return "Eltávolítva. A profilod, beállításaid és szűrőid megmaradtak."
		}
		return "VANTA kész. A profilod és beállításaid megmaradtak.\nHa a kereső nem Google: villam://settings/search, Google, Alapértelmezetté tétel (egyszeri lépés)."
	case uiConfirmUninstall:
		return "Eltávolítod a VANTA böngészőt?\nA profilod, beállításaid és szűrőid megmaradnak."
	default: // uiWorking
		if strings.TrimSpace(m.Status) != "" {
			return m.Status
		}
		if m.Uninstall {
			return "Eltávolítás…"
		}
		return installSteps[0]
	}
}

// patchInstalledProfile writes the Google search default and the
// NetMozi/Megnezed popup allowance into the installed profile at
// install time (browser closed, checked before install), not only in
// the launcher sync: if the user starts Browser\VantaBrowser.exe or an
// old pinned shortcut, the launcher sync is skipped, and on the user's
// PC the sync visibly did not land (DuckDuckGo omnibox, NetMozi links
// not opening). Same rules as src/sync.go: Google replaces only a
// missing/DuckDuckGo default, deliberate other search engines stay.
func patchInstalledProfile(p paths) error {
	path := filepath.Join(p.InstallDir, "Profile", "Default", "Preferences")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil // no profile yet: seed profile already carries both
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var root map[string]interface{}
	if dec.Decode(&root) != nil {
		return nil // never break the install over a profile we cannot parse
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
	num := func(n string) json.Number { return json.Number(n) }

	dsp := getMap(root, "default_search_provider_data")
	tud, _ := dsp["template_url_data"].(map[string]interface{})
	shortName := ""
	if tud != nil {
		shortName, _ = tud["short_name"].(string)
	}
	if tud == nil || shortName == "" || shortName == "DuckDuckGo" {
		google := googleTemplateURLData()
		dsp["template_url_data"] = google
		// Mirror must match template exactly (Windows tamper check
		// resets the search engine on mismatch -> DuckDuckGo).
		mirror := make(map[string]interface{}, len(google))
		for k, v := range google {
			mirror[k] = v
		}
		dsp["mirrored_template_url_data"] = mirror
		if dspGuid := getMap(root, "default_search_provider"); dspGuid != nil {
			delete(dspGuid, "guid")
		}
		changed = true
	}

	// Black frame + blue/lavender accent (user choice 2026-12-20,
	// same as src/sync.go): VantaTheme manifest paints frame
	// #000000 / toolbar #050505, accent stays default lavender.
	// User-colour prefs must go, they fight the theme.
	theme := getMap(getMap(root, "browser"), "theme")
	setIf := func(parent map[string]interface{}, key string, value interface{}) {
		if parent[key] != value {
			parent[key] = value
			changed = true
		}
	}
	setIf(theme, "is_grayscale2", true)
	setIf(theme, "follows_system_colors", false)
	for _, k := range []string{"user_color2", "color_variant2"} {
		if _, ok := theme[k]; ok {
			delete(theme, k)
			changed = true
		}
	}
	if _, ok := theme["color_scheme2"]; !ok {
		theme["color_scheme2"] = num("2")
		changed = true
	}
	const themeExtensionID = "onoepoolmacfbajgnbkdmlaeaifddmfp"
	extTheme := getMap(getMap(root, "extensions"), "theme")
	// Light appearance (color_scheme2=1): no black theme, native
	// light UI (launcher also skips loading VantaTheme then).
	// System (0) keeps the theme id; launcher sync decides by the
	// Windows setting at every start.
	if scheme, _ := theme["color_scheme2"].(json.Number); scheme.String() == "1" {
		setIf(extTheme, "id", "")
	} else {
		setIf(extTheme, "id", themeExtensionID)
		setIf(extTheme, "pack", filepath.Join(p.InstallDir, "Extensions", "VantaTheme"))
	}
	if _, ok := extTheme["system_theme"]; !ok {
		extTheme["system_theme"] = num("0")
		changed = true
	}

	// VANTA theme + new tab + QR fix reliability (same repair as
	// src/sync.go): force the newtab override active and both
	// extension registrations enabled with the current install
	// path. A migrated profile can carry them disabled or pointing
	// at the old folder, which kills the black frame, the custom
	// new tab and the QR content script.
	const ntpExtensionID = "knlffjnejkpglmicabokhnakelcemckg"
	// Built-in VANTA new tab (resources.pak): remove stale
	// extension newtab override, same as src/sync.go.
	overrides := getMap(getMap(root, "extensions"), "chrome_url_overrides")
	if _, ok := overrides["newtab"]; ok {
		delete(overrides, "newtab")
		changed = true
	}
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
		wantPath := filepath.Join(p.InstallDir, "Extensions", ext.dir)
		if st["path"] != wantPath {
			st["path"] = wantPath
			changed = true
		}
		if v, _ := st["state"].(json.Number); v.String() != "1" {
			st["state"] = num("1")
			changed = true
		}
		if dr, _ := st["disable_reasons"].([]interface{}); len(dr) > 0 {
			st["disable_reasons"] = []interface{}{}
			changed = true
		}
		if _, ok := st["location"]; !ok {
			st["location"] = num("8")
			changed = true
		}
	}

	profilePrefs := getMap(root, "profile")
	popups := getMap(getMap(getMap(profilePrefs,
		"content_settings"), "exceptions"), "popups")
	for _, origin := range popupAllowOrigins {
		entry, _ := popups[origin].(map[string]interface{})
		if entry == nil || entry["setting"] != num("1") {
			popups[origin] = map[string]interface{}{"setting": num("1")}
			changed = true
		}
	}
	if !changed {
		return nil
	}
	out, err := json.Marshal(root)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, out, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

var popupAllowOrigins = []string{
	"https://mindjart.megnezed.com,*",
	"https://netmozi.com,*",
	"https://www.netmozi.com,*",
}

func googleTemplateURLData() map[string]interface{} {
	num := func(n string) json.Number { return json.Number(n) }
	return map[string]interface{}{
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
}
