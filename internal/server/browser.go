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
)

// OpenBrowser attempts to open targetURL in the user's default desktop browser.
// Only strictly loopback http://127.0.0.1: URLs are accepted. On headless /
// SSH / container environments it returns opened=false with a helpful
// port-forwarding hint instead of failing.
func OpenBrowser(targetURL, listenAddr string) (bool, string) {
	if !strings.HasPrefix(targetURL, "http://127.0.0.1:") {
		return false, "refused to open non-loopback URL"
	}
	_, port, _ := net.SplitHostPort(listenAddr)
	switch runtime.GOOS {
	case "darwin":
		//nolint:gosec // G204: targetURL is strictly validated as http://127.0.0.1:<port>/#token=...
		cmd := exec.Command("open", targetURL)
		if err := cmd.Start(); err != nil {
			return false, fmt.Sprintf("could not launch browser (%v); open the URL manually", err)
		}
		return true, "opened default browser via open"
	case "windows":
		//nolint:gosec // G204: targetURL is strictly validated as http://127.0.0.1:<port>/#token=...
		cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", targetURL)
		if err := cmd.Start(); err != nil {
			return false, fmt.Sprintf("could not launch browser (%v); open the URL manually", err)
		}
		return true, "opened default browser via rundll32"
	default:
		if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
			return false, fmt.Sprintf("headless/SSH terminal detected (no DISPLAY); open locally via SSH tunnel: ssh -L %s:127.0.0.1:%s <host>", port, port)
		}
		if _, err := exec.LookPath("xdg-open"); err != nil {
			return false, "xdg-open not found; open the session URL manually in your browser"
		}
		//nolint:gosec // G204: targetURL is strictly validated as http://127.0.0.1:<port>/#token=...
		cmd := exec.Command("xdg-open", targetURL)
		if err := cmd.Start(); err != nil {
			return false, fmt.Sprintf("xdg-open failed (%v); open the URL manually", err)
		}
		return true, "opened default browser via xdg-open"
	}
}
