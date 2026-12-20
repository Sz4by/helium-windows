package main

// Platform-independent install logic for the VANTA installer app.
// Mirrors src/installer.nsi (the NSIS installer kept as fallback).

import (
	"archive/zip"
	"bytes"
	"fmt"
	"image"
	_ "image/png" // logo.png decoder; without this image.Decode fails and no logo is drawn
	"io"
	"os"
	"path/filepath"
	"strings"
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
		target := filepath.Join(dest, filepath.FromSlash(f.Name))
		if !strings.HasPrefix(target, filepath.Clean(dest)+string(os.PathSeparator)) {
			return fmt.Errorf("érvénytelen fájlútvonal a csomagban: %s", f.Name)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
		if err != nil {
			rc.Close()
			return err
		}
		// Chunked copy: a single io.Copy of chrome.dll (hundreds of MB)
		// would freeze the progress bar for the whole file.
		buf := make([]byte, 1<<20)
		var copyErr error
		for {
			var n int
			n, copyErr = rc.Read(buf)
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
		rc.Close()
		closeErr := out.Close()
		if copyErr != nil && copyErr != io.EOF {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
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
			return err
		}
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
	if prog != nil {
		prog(2, installSteps[1])
	}
	if err := os.MkdirAll(p.InstallDir, 0o755); err != nil {
		return err
	}
	rootSet := map[string]bool{}
	for _, f := range rootFiles {
		rootSet[f] = true
	}
	if err := extractPayload(payload, p.InstallDir, func(name string) bool {
		return rootSet[name]
	}, 2, 6, installSteps[1], prog); err != nil {
		return err
	}

	if prog != nil {
		prog(6, installSteps[2])
	}
	for _, dir := range programDirs {
		if err := os.RemoveAll(filepath.Join(p.InstallDir, dir)); err != nil {
			return err
		}
	}
	if err := extractPayload(payload, p.InstallDir, func(name string) bool {
		for _, dir := range programDirs {
			if strings.HasPrefix(name, dir+"/") {
				return true
			}
		}
		return false
	}, 6, 88, installSteps[2], prog); err != nil {
		return err
	}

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
				if err := os.RemoveAll(filepath.Join(p.InstallDir, dir)); err != nil {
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
