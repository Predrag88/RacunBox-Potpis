//go:build !linux && !darwin && !windows

package main

// openClean za sada postoji samo na Linuxu; ovde se otvara običan browser.
func openClean(string) bool { return false }

func preparePortal(b *browserSetup) (bool, error) { return b.ensure() }

func openForEporezi(string) bool { return false }
