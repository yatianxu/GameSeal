// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/yatianxu/GameSeal/internal/config"
)

func TestServerSecurityAndStatus(t *testing.T) {
	dir := t.TempDir()
	if _, err := config.Init(dir, "web-ui-test", "unity"); err != nil {
		t.Fatal(err)
	}

	srv, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve() }()
	defer func() { _ = srv.Shutdown(context.Background()) }()

	if !strings.HasPrefix(srv.Addr(), "127.0.0.1:") {
		t.Fatalf("must bind strictly to 127.0.0.1, got %s", srv.Addr())
	}

	base := "http://" + srv.Addr()
	client := &http.Client{}

	// 1. Missing token -> 401.
	resp, err := client.Get(base + RouteStatus)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("missing token: want 401, got %d", resp.StatusCode)
	}

	// 2. Evil Origin -> 403.
	req, _ := http.NewRequest(http.MethodGet, base+RouteStatus, nil)
	req.Header.Set(HeaderToken, srv.Token())
	req.Header.Set("Origin", "https://evil.example")
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("evil origin: want 403, got %d", resp.StatusCode)
	}

	// 3. DNS Rebinding Host header -> 403.
	req, _ = http.NewRequest(http.MethodGet, base+RouteStatus, nil)
	req.Host = "evil.rebind.example:8080"
	req.Header.Set(HeaderToken, srv.Token())
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("bad host: want 403, got %d", resp.StatusCode)
	}

	// 4. Valid request -> 200 and NEVER leaks private key.
	req, _ = http.NewRequest(http.MethodGet, base+RouteStatus, nil)
	req.Header.Set(HeaderToken, srv.Token())
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("valid status: want 200, got %d (%s)", resp.StatusCode, string(body))
	}
	if strings.Contains(string(body), "gsk_v1_") {
		t.Fatalf("status response leaked raw key: %s", string(body))
	}
	if !strings.Contains(string(body), "gsk:") || !strings.Contains(string(body), "web-ui-test") {
		t.Fatalf("unexpected status response: %s", string(body))
	}

	// 5. Embedded index.html serves on /.
	resp, err = client.Get(base + "/")
	if err != nil {
		t.Fatal(err)
	}
	html, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(html), "GameSeal") {
		t.Fatalf("embedded UI failed: %d", resp.StatusCode)
	}
}

func TestServerLogsAndQuickInit(t *testing.T) {
	dir := t.TempDir()
	logPath := dir + "/ui.log"
	srv, err := NewWithOptions(dir, Options{LogFile: logPath})
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve() }()
	defer func() { _ = srv.Shutdown(context.Background()) }()

	// Logger must redact raw keys and session tokens.
	fakeKey := "gsk_v1_" + strings.Repeat("a", 64)
	srv.Logger().Log("error", "test", "leaked "+fakeKey, "token="+srv.Token())

	base := "http://" + srv.Addr()
	client := &http.Client{}

	// Quick-init via POST /api/v1/init.
	req, _ := http.NewRequest(http.MethodPost, base+RouteInit, strings.NewReader(`{"project_id":"quick-ui","engine":"unity"}`))
	req.Header.Set(HeaderToken, srv.Token())
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || strings.Contains(string(body), "gsk_v1_") {
		t.Fatalf("quick init failed or leaked key: status=%d body=%s", resp.StatusCode, string(body))
	}

	// Client error log + fetch logs.
	req, _ = http.NewRequest(http.MethodPost, base+RouteClientLog, strings.NewReader(`{"level":"error","message":"client test failure","detail":"stack"}`))
	req.Header.Set(HeaderToken, srv.Token())
	req.Header.Set("Content-Type", "application/json")
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("client log failed: %d", resp.StatusCode)
	}

	req, _ = http.NewRequest(http.MethodGet, base+RouteLogs, nil)
	req.Header.Set(HeaderToken, srv.Token())
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	logBody, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get logs failed: %d", resp.StatusCode)
	}
	if strings.Contains(string(logBody), fakeKey) || strings.Contains(string(logBody), srv.Token()) {
		t.Fatalf("logs leaked secret or session token: %s", string(logBody))
	}
	if !strings.Contains(string(logBody), "[REDACTED_KEY]") || !strings.Contains(string(logBody), "client test failure") {
		t.Fatalf("expected redacted key and client log in %s", string(logBody))
	}
}
