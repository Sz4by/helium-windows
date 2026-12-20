//go:build !windows

package main

import "fmt"

// Linux entry point exists only so the package builds/tests here;
// the real launcher is launcher_teszt.go (Windows).
func main() { fmt.Println("VANTA Teszt: Windows indító, Linuxon csak teszt.") }
