package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
)

// Built-in VANTA password manager (user request 2026-12-20: like
// Google's, but own, no Bitwarden account, no CSV export).
//
// Chromium's password manager stores logins in Profile\Default\
// Login Data (SQLite), encrypted with the OSCrypt key in
// Profile\Local State (os_crypt.encrypted_key, DPAPI-wrapped on
// Windows for the same user). Chrome on the same PC uses the same
// scheme, so a one-time copy of Chrome's Login Data plus merging
// Chrome's os_crypt key into VANTA's Local State makes the saved
// passwords appear in VANTA's built-in manager
// (villam://password-manager) with autofill, no export needed.
// Entries Chrome encrypted with app-bound encryption (v20, bound
// to Chrome's own identity) may not decrypt in VANTA; v10 entries
// do. CSV import in the password manager stays as the fallback.
//
// The import runs once, only with the user's consent (launcher
// prompt), only when VANTA has no meaningful Login Data yet, and
// never overwrites existing VANTA passwords. Backups of the
// replaced files are kept next to them (.vanta-backup).

const chromeImportMarker = ".vanta-chrome-passwords-imported"

// chromeUserDataDir is where Chrome keeps its profile on Windows.
func chromeUserDataDir(localAppData string) string {
	return filepath.Join(localAppData, "Google", "Chrome", "User Data")
}

// loginDataHasPasswords is a conservative size heuristic: a fresh
// empty Login Data database is a few tens of KB; one with saved
// logins grows beyond that. Used only to avoid overwriting.
func loginDataHasPasswords(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Size() > 64*1024
}

// chromeImportNeeded reports whether the one-time import should be
// offered: marker absent, Chrome Login Data present with content,
// VANTA Login Data still empty/absent.
func chromeImportNeeded(profile, chromeUserData string) bool {
	if _, err := os.Stat(filepath.Join(profile, chromeImportMarker)); err == nil {
		return false
	}
	chromeLogin := filepath.Join(chromeUserData, "Default", "Login Data")
	if !loginDataHasPasswords(chromeLogin) {
		return false
	}
	return !loginDataHasPasswords(filepath.Join(profile, "Default", "Login Data"))
}

// markChromeImportDone records the user's decision (imported or
// declined) so the prompt never repeats.
func markChromeImportDone(profile string) {
	_ = os.WriteFile(filepath.Join(profile, chromeImportMarker), []byte("1\n"), 0600)
}

// importChromePasswords copies Chrome's Login Data into the VANTA
// profile and merges Chrome's os_crypt key into VANTA's Local
// State so the entries decrypt. Existing files are backed up.
func importChromePasswords(profile, chromeUserData string) error {
	chromeLogin := filepath.Join(chromeUserData, "Default", "Login Data")
	vantaLogin := filepath.Join(profile, "Default", "Login Data")
	if err := os.MkdirAll(filepath.Dir(vantaLogin), 0755); err != nil {
		return err
	}
	if err := backupAndCopy(chromeLogin, vantaLogin); err != nil {
		return err
	}
	// Account-scoped logins too, when present.
	chromeAccount := filepath.Join(chromeUserData, "Default", "Login Data For Account")
	if _, err := os.Stat(chromeAccount); err == nil {
		_ = backupAndCopy(chromeAccount,
			filepath.Join(profile, "Default", "Login Data For Account"))
	}
	return mergeOSCryptKey(
		filepath.Join(chromeUserData, "Local State"),
		filepath.Join(profile, "Local State"))
}

func backupAndCopy(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if old, err := os.ReadFile(dst); err == nil && len(old) > 0 {
		_ = os.WriteFile(dst+".vanta-backup", old, 0600)
	}
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

// mergeOSCryptKey copies os_crypt.encrypted_key (and app-bound
// key when present) from Chrome's Local State into VANTA's,
// preserving everything else and large integers exactly.
func mergeOSCryptKey(chromeLocalState, vantaLocalState string) error {
	read := func(path string) (map[string]interface{}, error) {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.UseNumber()
		var root map[string]interface{}
		if err := dec.Decode(&root); err != nil {
			return nil, err
		}
		return root, nil
	}
	chrome, err := read(chromeLocalState)
	if err != nil {
		return err
	}
	chromeCrypt, _ := chrome["os_crypt"].(map[string]interface{})
	if chromeCrypt == nil || chromeCrypt["encrypted_key"] == nil {
		return nil // nothing to merge; v10 DPAPI entries may still work
	}
	vanta, err := read(vantaLocalState)
	if err != nil {
		vanta = map[string]interface{}{}
	}
	if old, err := os.ReadFile(vantaLocalState); err == nil && len(old) > 0 {
		_ = os.WriteFile(vantaLocalState+".vanta-backup", old, 0600)
	}
	crypt, _ := vanta["os_crypt"].(map[string]interface{})
	if crypt == nil {
		crypt = map[string]interface{}{}
		vanta["os_crypt"] = crypt
	}
	for _, k := range []string{"encrypted_key", "app_bound_encrypted_key"} {
		if v, ok := chromeCrypt[k]; ok {
			crypt[k] = v
		}
	}
	out, err := json.Marshal(vanta)
	if err != nil {
		return err
	}
	tmp := vantaLocalState + ".tmp"
	if err := os.WriteFile(tmp, out, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, vantaLocalState)
}
