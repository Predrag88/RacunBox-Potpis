//go:build !linux

package main

// openClean za sada postoji samo na Linuxu; ovde se otvara običan browser.
func openClean(string) bool { return false }
