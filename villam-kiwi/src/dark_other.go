//go:build !windows

package main

// Non-Windows stub so the profile-sync logic can be unit-tested on
// Linux; the real implementation reads the Windows registry
// (launcher.go). VANTA's default appearance is dark.
func windowsAppsDark() bool { return true }
