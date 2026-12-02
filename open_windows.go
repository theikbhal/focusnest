//go:build windows

package main

import (
	"os/exec"
	"syscall"
)

// openApp opens the page in an Edge "app" window (no tabs or address bar).
// Falls back to the default browser.
func openApp(url string) {
	cmd := exec.Command("cmd", "/c", "start", "", "msedge", "--app="+url)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err := cmd.Run(); err != nil {
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	}
}
