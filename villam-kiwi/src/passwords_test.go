package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func writeSized(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, size), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestChromeImportFlow(t *testing.T) {
	root := t.TempDir()
	profile := filepath.Join(root, "VANTA", "Profile")
	chrome := filepath.Join(root, "Chrome", "User Data")
	// Chrome has saved logins (fake data), VANTA profile is empty.
	writeSized(t, filepath.Join(chrome, "Default", "Login Data"), 128*1024)
	writeSized(t, filepath.Join(profile, "Default", "Login Data"), 1024)
	if err := os.WriteFile(filepath.Join(chrome, "Local State"),
		[]byte(`{"os_crypt":{"encrypted_key":"FAKEKEY","app_bound_encrypted_key":"FAKEAPP"},"other":1}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(profile, "Local State"),
		[]byte(`{"os_crypt":{"encrypted_key":"OLD"},"keep":123456789012345678}`), 0600); err != nil {
		t.Fatal(err)
	}
	if !chromeImportNeeded(profile, chrome) {
		t.Fatal("import should be offered")
	}
	if err := importChromePasswords(profile, chrome); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(profile, "Default", "Login Data"))
	if err != nil || info.Size() != 128*1024 {
		t.Fatalf("login data not copied: %v %v", info, err)
	}
	if _, err := os.Stat(filepath.Join(profile, "Default", "Login Data.vanta-backup")); err != nil {
		t.Fatal("backup missing")
	}
	data, _ := os.ReadFile(filepath.Join(profile, "Local State"))
	var ls map[string]interface{}
	if json.Unmarshal(data, &ls) != nil {
		t.Fatal("local state invalid")
	}
	crypt := ls["os_crypt"].(map[string]interface{})
	if crypt["encrypted_key"] != "FAKEKEY" || crypt["app_bound_encrypted_key"] != "FAKEAPP" {
		t.Fatalf("os_crypt key not merged: %v", crypt)
	}
	markChromeImportDone(profile)
	if chromeImportNeeded(profile, chrome) {
		t.Fatal("import must be offered only once")
	}
}

func TestChromeImportNotOfferedWhenVantaHasPasswords(t *testing.T) {
	root := t.TempDir()
	profile := filepath.Join(root, "Profile")
	chrome := filepath.Join(root, "Chrome")
	writeSized(t, filepath.Join(chrome, "Default", "Login Data"), 128*1024)
	writeSized(t, filepath.Join(profile, "Default", "Login Data"), 128*1024)
	if chromeImportNeeded(profile, chrome) {
		t.Fatal("must never overwrite existing VANTA passwords")
	}
}
