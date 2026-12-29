// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// OpenBrowser attempts to open targetURL in the user's default desktop browser.
// Only strictly loopback http://127.0.0.1: URLs are accepted. On remote SSH or
// headless environments it returns opened=false with an actionable port-forward
// hint instead of launching an invisible remote browser.
func OpenBrowser(targetURL, listenAddr string) (bool, string) {
	if !strings.HasPrefix(targetURL, "http://127.0.0.1:") {
		return false, "refused to open non-loopback URL"
	}
	_, port, _ := net.SplitHostPort(listenAddr)

	if os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_CLIENT") != "" || os.Getenv("SSH_TTY") != "" {
		return false, fmt.Sprintf("remote/SSH session detected; forward port to your local machine (ssh -L %s:127.0.0.1:%s <host>) or run `gameseal ui` locally on your computer", port, port)
	}

	var cmd *exec.Cmd
	var launcher string

	switch runtime.GOOS {
	case "darwin":
		//nolint:gosec // G204: targetURL is strictly validated as http://127.0.0.1:<port>/#token=...
		cmd = exec.Command("open", targetURL)
		launcher = "open"
	case "windows":
		//nolint:gosec // G204: targetURL is strictly validated as http://127.0.0.1:<port>/#token=...
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", targetURL)
		launcher = "rundll32"
	default:
		if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
			return false, fmt.Sprintf("headless terminal detected (no DISPLAY); forward port via SSH (ssh -L %s:127.0.0.1:%s <host>) or run `gameseal ui` locally", port, port)
		}
		if _, err := exec.LookPath("xdg-open"); err != nil {
			return false, "xdg-open not found; open the session URL manually in your browser"
		}
		//nolint:gosec // G204: targetURL is strictly validated as http://127.0.0.1:<port>/#token=...
		cmd = exec.Command("xdg-open", targetURL)
		launcher = "xdg-open"
	}

	if err := cmd.Start(); err != nil {
		return false, fmt.Sprintf("%s failed to start (%v); open the URL manually", launcher, err)
	}

	// Wait briefly to catch immediate launcher failures (e.g. xdg-open exit 3/4).
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			return false, fmt.Sprintf("%s exited with error (%v); open the URL manually in your local browser", launcher, err)
		}
	case <-time.After(350 * time.Millisecond):
	}
	return true, "opened default browser via " + launcher
}
