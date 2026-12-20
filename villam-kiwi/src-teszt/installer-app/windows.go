//go:build windows

package main

// Raw Win32 GUI + COM shortcuts + registry for the VANTA installer.
// No external dependencies: user32/gdi32/ole32/shell32/advapi32 via syscall.

import (
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

//go:embed payload.zip
var payloadZip []byte

//go:embed logo.png
var logoPNG []byte

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")
	msimg32  = syscall.NewLazyDLL("msimg32.dll")
)

func proc(d *syscall.LazyDLL, name string) *syscall.LazyProc { return d.NewProc(name) }

func utf16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

// ---------- known folders ----------

type guid struct {
	a    uint32
	b, c uint16
	d    [8]byte
}

var (
	folderDesktop  = guid{0xB4BFCC3A, 0xDB2C, 0x424C, [8]byte{0xB0, 0xC7, 0x7F, 0xE9, 0x9A, 0x87, 0xC6, 0x41}}
	folderPrograms = guid{0xA77F5D77, 0x2E2B, 0x44C3, [8]byte{0xA6, 0xA2, 0xAB, 0xA6, 0x01, 0x05, 0x4A, 0x51}}
)

func knownFolder(g guid, fallback string) string {
	var out *uint16
	r, _, _ := proc(shell32, "SHGetKnownFolderPath").Call(
		uintptr(unsafe.Pointer(&g)), 0, 0, uintptr(unsafe.Pointer(&out)))
	if r == 0 && out != nil {
		s := syscall.UTF16ToString((*[512]uint16)(unsafe.Pointer(out))[:])
		proc(ole32, "CoTaskMemFree").Call(uintptr(unsafe.Pointer(out)))
		if s != "" {
			return s
		}
	}
	return fallback
}

func windowsPaths() paths {
	local := os.Getenv("LOCALAPPDATA")
	home, _ := os.UserHomeDir()
	desktop := knownFolder(folderDesktop, filepath.Join(home, "Desktop"))
	programs := knownFolder(folderPrograms, filepath.Join(os.Getenv("APPDATA"), "Microsoft", "Windows", "Start Menu", "Programs"))
	return defaultPaths(local, desktop, programs)
}

// ---------- registry ----------

const (
	hkeyCurrentUser  = 0x80000001
	hkeyLocalMachine = 0x80000002
	keyAllAccess     = 0xF003F
	regSZ            = 1
	regDWORD         = 4
)

func regSetString(subkey, name, value string) error {
	return regSetStringRoot(hkeyCurrentUser, subkey, name, value)
}

func regSetStringRoot(root uintptr, subkey, name, value string) error {
	var key uintptr
	r, _, _ := proc(advapi32, "RegCreateKeyExW").Call(root,
		uintptr(unsafe.Pointer(utf16(subkey))), 0, 0, 0, keyAllAccess, 0,
		uintptr(unsafe.Pointer(&key)), 0)
	if r != 0 {
		return fmt.Errorf("registry kulcs nem hozható létre: %s", subkey)
	}
	defer proc(advapi32, "RegCloseKey").Call(key)
	v := utf16(value)
	r, _, _ = proc(advapi32, "RegSetValueExW").Call(key,
		uintptr(unsafe.Pointer(utf16(name))), 0, regSZ,
		uintptr(unsafe.Pointer(v)), uintptr((len(value)+1)*2))
	if r != 0 {
		return fmt.Errorf("registry érték nem írható: %s", name)
	}
	return nil
}

func regSetDWORD(subkey, name string, value uint32) error {
	return regSetDWORDRoot(hkeyCurrentUser, subkey, name, value)
}

func regSetDWORDRoot(root uintptr, subkey, name string, value uint32) error {
	var key uintptr
	r, _, _ := proc(advapi32, "RegCreateKeyExW").Call(root,
		uintptr(unsafe.Pointer(utf16(subkey))), 0, 0, 0, keyAllAccess, 0,
		uintptr(unsafe.Pointer(&key)), 0)
	if r != 0 {
		return fmt.Errorf("registry kulcs nem hozható létre: %s", subkey)
	}
	defer proc(advapi32, "RegCloseKey").Call(key)
	r, _, _ = proc(advapi32, "RegSetValueExW").Call(key,
		uintptr(unsafe.Pointer(utf16(name))), 0, regDWORD,
		uintptr(unsafe.Pointer(&value)), 4)
	if r != 0 {
		return fmt.Errorf("registry érték nem írható: %s", name)
	}
	return nil
}

func regDeleteTree(subkey string) {
	proc(advapi32, "RegDeleteTreeW").Call(hkeyCurrentUser,
		uintptr(unsafe.Pointer(utf16(subkey))))
}

// writeSearchPolicy writes a MANDATORY default search provider
// policy (Google). Reason: on Windows the default-search pref is
// HMAC-protected (tracked pref); values written externally into
// Preferences are reset as tampering and the fallback is DuckDuckGo
// (user PC evidence 2026-12-20, user: DuckDuckGo must go, only
// Google). A mandatory policy is applied by the browser itself
// above the tracked pref, so the omnibox searches Google and
// DuckDuckGo cannot become default again. Both Chromium and Helium
// policy paths are written; a wrong path is inert. The prepopulated
// DuckDuckGo entry may still exist in the engine list, but it is
// not the default and cannot be selected while the policy stands.
var searchPolicyErr error

func writeSearchPolicy() error {
	// HKLM first: the installer runs elevated, and machine policy is
	// what Chromium-family browsers reliably honour (Linux proof
	// 2026-12-20: machine managed policy flipped the omnibox from
	// DuckDuckGo to Google; HKCU-only did not land on the user PC).
	// HKCU is written too as a fallback.
	var firstErr error
	for _, root := range []uintptr{hkeyLocalMachine, hkeyCurrentUser} {
		for _, base := range []string{`Software\Policies\Chromium`, `Software\Policies\Helium`} {
			for _, w := range []error{
				regSetDWORDRoot(root, base, "DefaultSearchProviderEnabled", 1),
				regSetStringRoot(root, base, "DefaultSearchProviderName", "Google"),
				regSetStringRoot(root, base, "DefaultSearchProviderKeyword", "google.com"),
				regSetStringRoot(root, base, "DefaultSearchProviderSearchURL", "https://www.google.com/search?q={searchTerms}&hl=hu"),
				regSetStringRoot(root, base, "DefaultSearchProviderSuggestURL", "https://www.google.com/complete/search?client=chrome&q={searchTerms}&hl=hu"),
				regSetStringRoot(root, base, "DefaultSearchProviderIconURL", "https://www.google.com/favicon.ico"),
				regSetDWORDRoot(root, base, "PasswordManagerEnabled", 1),
				regSetDWORDRoot(root, base, "AutofillAddressEnabled", 1),
			} {
				if w != nil && firstErr == nil {
					firstErr = w
				}
			}
		}
	}
	if firstErr != nil {
		logf("Google kereső policy részben sikertelen (nem fatális): %v", firstErr)
		return firstErr
	}
	logf("Google kereső policy beírva (HKLM+HKCU)")
	return nil
}

func writeRegistry(p paths) error {
	// Policy failure must never stop the install: log and continue,
	// the done page reports it.
	searchPolicyErr = writeSearchPolicy()
	_, total, _ := payloadInfo(payloadZip)
	estKB := int(total / 1024)
	if err := regSetString(`Software\VANTA-Teszt`, "InstallDir", p.InstallDir); err != nil {
		return err
	}
	sub := `Software\Microsoft\Windows\CurrentVersion\Uninstall\VANTA-Teszt`
	for name, v := range registryValues(p, estKB) {
		switch val := v.(type) {
		case string:
			if err := regSetString(sub, name, val); err != nil {
				return err
			}
		case int:
			if err := regSetDWORD(sub, name, uint32(val)); err != nil {
				return err
			}
		}
	}
	return nil
}

// ---------- COM shortcuts (IShellLinkW) ----------

var (
	clsidShellLink = guid{0x00021401, 0x0000, 0x0000, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidShellLinkW  = guid{0x000214F9, 0x0000, 0x0000, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidPersistFile = guid{0x0000010B, 0x0000, 0x0000, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
)

func comCall(obj uintptr, index int, args ...uintptr) uintptr {
	vtbl := *(*uintptr)(unsafe.Pointer(obj))
	fn := *(*uintptr)(unsafe.Pointer(vtbl + uintptr(index)*unsafe.Sizeof(uintptr(0))))
	all := append([]uintptr{obj}, args...)
	r, _, _ := syscall.SyscallN(fn, all...)
	return r
}

func createShortcut(s shortcut) error {
	proc(ole32, "CoInitializeEx").Call(0, 2) // COINIT_APARTMENTTHREADED
	defer proc(ole32, "CoUninitialize").Call()
	var link uintptr
	r, _, _ := proc(ole32, "CoCreateInstance").Call(
		uintptr(unsafe.Pointer(&clsidShellLink)), 0, 1, // CLSCTX_INPROC_SERVER
		uintptr(unsafe.Pointer(&iidShellLinkW)), uintptr(unsafe.Pointer(&link)))
	if r != 0 || link == 0 {
		return fmt.Errorf("parancsikon nem hozható létre (COM hiba %d)", r)
	}
	defer comCall(link, 2) // Release
	// IShellLinkW: SetPath=20, SetWorkingDirectory=9, SetIconLocation=17
	comCall(link, 20, uintptr(unsafe.Pointer(utf16(s.Target))))
	comCall(link, 9, uintptr(unsafe.Pointer(utf16(filepath.Dir(s.Target)))))
	if s.IconPath != "" {
		comCall(link, 17, uintptr(unsafe.Pointer(utf16(s.IconPath))), 0)
	}
	var persist uintptr
	r = comCall(link, 0, uintptr(unsafe.Pointer(&iidPersistFile)), uintptr(unsafe.Pointer(&persist)))
	if r != 0 || persist == 0 {
		return fmt.Errorf("parancsikon mentése nem sikerült (COM hiba %d)", r)
	}
	defer comCall(persist, 2)
	if err := os.MkdirAll(filepath.Dir(s.LinkPath), 0o755); err != nil {
		return err
	}
	// IPersistFile::Save = 6
	r = comCall(persist, 6, uintptr(unsafe.Pointer(utf16(s.LinkPath))), 1)
	if r != 0 {
		return fmt.Errorf("parancsikon mentése nem sikerült: %s", s.LinkPath)
	}
	return nil
}

func createShortcuts(p paths) error {
	for _, old := range oldShortcuts(p) {
		os.RemoveAll(old)
	}
	for _, s := range shortcuts(p) {
		if err := createShortcut(s); err != nil {
			return err
		}
	}
	return nil
}

// ---------- install / uninstall orchestration ----------

func copySelfTo(dest string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if strings.EqualFold(self, dest) {
		return nil
	}
	in, err := os.Open(self)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	buf := make([]byte, 1<<20)
	for {
		n, rerr := in.Read(buf)
		if n > 0 {
			if _, werr := out.Write(buf[:n]); werr != nil {
				out.Close()
				return werr
			}
		}
		if rerr != nil {
			break
		}
	}
	return out.Close()
}

// ---------- automatic close of own browser processes ----------
// The browser window may be closed while VANTA processes stay alive
// in the background and lock chrome.dll (installer stopped at 78%).
// The user authorized the installer to close its own processes:
// graceful WM_CLOSE first, terminate what remains, wait for the file
// locks to clear, then continue automatically. Only processes from
// the install / old-install folder are touched (isOwnProcess).

var kernel32dll = kernel32

func listProcesses() []processInfo {
	const th32csSnapProcess = 0x00000002
	snap, _, _ := proc(kernel32dll, "CreateToolhelp32Snapshot").Call(th32csSnapProcess, 0)
	if snap == 0 || snap == ^uintptr(0) {
		return nil
	}
	defer proc(kernel32dll, "CloseHandle").Call(snap)
	type processEntry struct {
		size          uint32
		cntUsage      uint32
		pid           uint32
		defaultHeapID uintptr
		moduleID      uint32
		cntThreads    uint32
		parentPID     uint32
		priClassBase  int32
		flags         uint32
		exeFile       [260]uint16
	}
	var out []processInfo
	entry := processEntry{size: uint32(unsafe.Sizeof(processEntry{}))}
	r, _, _ := proc(kernel32dll, "Process32FirstW").Call(snap, uintptr(unsafe.Pointer(&entry)))
	for r != 0 {
		pid := int(entry.pid)
		if exe := processExePath(pid); exe != "" {
			out = append(out, processInfo{PID: pid, ExePath: exe})
		}
		entry = processEntry{size: uint32(unsafe.Sizeof(processEntry{}))}
		r, _, _ = proc(kernel32dll, "Process32NextW").Call(snap, uintptr(unsafe.Pointer(&entry)))
	}
	return out
}

func processExePath(pid int) string {
	const processQueryLimited = 0x1000
	h, _, _ := proc(kernel32dll, "OpenProcess").Call(processQueryLimited, 0, uintptr(pid))
	if h == 0 {
		return ""
	}
	defer proc(kernel32dll, "CloseHandle").Call(h)
	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	r, _, _ := proc(kernel32dll, "QueryFullProcessImageNameW").Call(h, 0,
		uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:size])
}

// closeOwnBrowsers closes VANTA/Villam Kiwi processes from the install
// folders and waits until their file locks are released.
func closeOwnBrowsers(p paths, prog progressFn) error {
	own := selectOwnProcesses(p, listProcesses(), os.Getpid(), os.Getppid())
	if len(own) == 0 && runningBrowser(p) == "" {
		return nil
	}
	if prog != nil {
		prog(1, "Futó VANTA Teszt bezárása…")
	}
	// Graceful: WM_CLOSE to their top-level windows.
	pids := map[int]bool{}
	for _, pr := range own {
		pids[pr.PID] = true
	}
	cb := syscall.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
		var pid uint32
		proc(user32, "GetWindowThreadProcessId").Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if pids[int(pid)] {
			proc(user32, "PostMessageW").Call(hwnd, wmClose, 0, 0)
		}
		return 1
	})
	proc(user32, "EnumWindows").Call(cb, 0)
	// Wait briefly for graceful exit, then terminate what remains.
	for i := 0; i < 30; i++ {
		if len(selectOwnProcesses(p, listProcesses(), os.Getpid(), os.Getppid())) == 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	for _, pr := range selectOwnProcesses(p, listProcesses(), os.Getpid(), os.Getppid()) {
		const processTerminate = 0x0001
		h, _, _ := proc(kernel32dll, "OpenProcess").Call(processTerminate, 0, uintptr(pr.PID))
		if h != 0 {
			proc(kernel32dll, "TerminateProcess").Call(h, 0)
			proc(kernel32dll, "CloseHandle").Call(h)
		}
	}
	// Wait for processes and file locks to clear (max ~10s).
	for i := 0; i < 100; i++ {
		if len(selectOwnProcesses(p, listProcesses(), os.Getpid(), os.Getppid())) == 0 && runningBrowser(p) == "" {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	if runningBrowser(p) != "" {
		return fmt.Errorf("a VANTA Teszt még fut, a fájlok zárolva vannak: %s", runningBrowser(p))
	}
	return nil
}

func doInstall(p paths, prog progressFn) error {
	openInstallLog(p)
	defer closeInstallLog()
	logf("telepítő indul, cél: %s", p.InstallDir)
	// Integrity first: a corrupted download must stop before the
	// running browser is closed or any folder is touched.
	if prog != nil {
		prog(0, installSteps[0])
	}
	if err := verifyPayload(payloadZip, prog); err != nil {
		return err
	}
	// Close background VANTA processes ourselves first; on a locked
	// file mid-install, close again and retry once automatically.
	closeOwn := func() error { return closeOwnBrowsers(p, prog) }
	logf("futó VANTA Teszt folyamatok bezárása indul")
	if err := closeOwn(); err != nil {
		logf("HIBA futó VANTA Teszt bezárása: %v", err)
		return err
	}
	logf("futó VANTA Teszt bezárása kész")
	if err := installWithAutoClose(func() error {
		return installFilesVerified(payloadZip, p, prog, true)
	}, closeOwn); err != nil {
		return err
	}
	if prog != nil {
		prog(95, installSteps[4])
	}
	// Search + popup defaults into the profile now (browser closed),
	// not only via the launcher sync.
	if err := patchInstalledProfile(p); err != nil {
		logf("HIBA profil: %v", err)
		return err
	}
	if prog != nil {
		prog(96, installSteps[4])
	}
	logf("profil beállítása kész, eltávolító másolása indul")
	if err := copySelfTo(filepath.Join(p.InstallDir, "Uninstall.exe")); err != nil {
		logf("HIBA eltávolító másolása: %v", err)
		return fmt.Errorf("az eltávolító másolása nem sikerült: %w", err)
	}
	logf("parancsikonok létrehozása indul")
	if err := createShortcuts(p); err != nil {
		logf("HIBA parancsikon: %v", err)
		return err
	}
	logf("registry és kereső policy írása indul")
	if err := writeRegistry(p); err != nil {
		logf("HIBA registry: %v", err)
		return err
	}
	logf("telepítés kész")
	if prog != nil {
		prog(100, installSteps[5])
	}
	return nil
}

func doUninstall(p paths, prog progressFn) error {
	openInstallLog(p)
	defer closeInstallLog()
	logf("eltávolítás indul")
	if err := uninstallFiles(p, prog); err != nil {
		return err
	}
	regDeleteTree(`Software\Microsoft\Windows\CurrentVersion\Uninstall\VANTA-Teszt`)
	regDeleteTree(`Software\VANTA-Teszt`)
	return nil
}

// launchVanta starts the browser WITHOUT the installer's elevated
// token: the installer requests administrator rights (manifest), but
// the browser must run as the normal user, otherwise profile files
// end up admin-owned and drag-and-drop breaks. The shell (explorer)
// token is medium integrity; duplicate it for the child process.
// Falls back to a plain start if any step fails.
func launchVanta(p paths) {
	exe := filepath.Join(p.InstallDir, "Vanta-Teszt.exe")
	if launchUnelevated(exe, p.InstallDir) {
		return
	}
	cmd := exec.Command(exe)
	cmd.Dir = p.InstallDir
	cmd.Start()
}

func launchUnelevated(exe, dir string) bool {
	shell, _, _ := proc(user32, "GetShellWindow").Call()
	if shell == 0 {
		return false
	}
	var pid uint32
	proc(user32, "GetWindowThreadProcessId").Call(shell, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return false
	}
	const processQueryLimited = 0x1000
	procHandle, _, _ := proc(kernel32, "OpenProcess").Call(processQueryLimited, 0, uintptr(pid))
	if procHandle == 0 {
		return false
	}
	defer proc(kernel32, "CloseHandle").Call(procHandle)
	var token uintptr
	const tokenDuplicateQueryAssign = 0x0002 | 0x0008 | 0x0001
	r, _, _ := proc(advapi32, "OpenProcessToken").Call(procHandle, tokenDuplicateQueryAssign, uintptr(unsafe.Pointer(&token)))
	if r == 0 || token == 0 {
		return false
	}
	defer proc(kernel32, "CloseHandle").Call(token)
	var dup uintptr
	// DuplicateTokenEx: SecurityImpersonation=2, TokenPrimary=1
	r, _, _ = proc(advapi32, "DuplicateTokenEx").Call(token, 0xF01FF, 0, 2, 1, uintptr(unsafe.Pointer(&dup)))
	if r == 0 || dup == 0 {
		return false
	}
	defer proc(kernel32, "CloseHandle").Call(dup)
	type startupInfo struct {
		cb         uint32
		_          [7]uintptr
		flags      uint32
		showWindow uint16
		_          uint16
		_          [3]uintptr
	}
	type processInfo struct {
		process, thread uintptr
		pid, tid        uint32
	}
	si := startupInfo{cb: 104}
	var pi processInfo
	cmdLine := utf16(`"` + exe + `"`)
	r, _, _ = proc(advapi32, "CreateProcessWithTokenW").Call(dup, 0,
		uintptr(unsafe.Pointer(utf16(exe))), uintptr(unsafe.Pointer(cmdLine)),
		0, 0, uintptr(unsafe.Pointer(utf16(dir))),
		uintptr(unsafe.Pointer(&si)), uintptr(unsafe.Pointer(&pi)))
	if r == 0 {
		return false
	}
	proc(kernel32, "CloseHandle").Call(pi.process)
	proc(kernel32, "CloseHandle").Call(pi.thread)
	return true
}
