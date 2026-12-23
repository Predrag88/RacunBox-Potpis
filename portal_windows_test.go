package main

import "os/exec"

const lockFile = "parent.lock"

func quitFirefox() *exec.Cmd { return exec.Command("taskkill", "/IM", "firefox.exe") }
