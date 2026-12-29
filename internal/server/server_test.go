// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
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

func TestServerAssetsToolchainAndSealDownload(t *testing.T) {
	dir := t.TempDir()
	if _, err := config.Init(dir, "assets-api-test", "godot"); err != nil {
		t.Fatal(err)
	}

	// Create 256x256 texture, 64x64 small icon, _normal.png, and 20-unit float JSON.
	texDir := filepath.Join(dir, "Assets", "Textures")
	cfgDir := filepath.Join(dir, "Assets", "Config")
	if err := os.MkdirAll(texDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}

	makePNG := func(w, h int) []byte {
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := range h {
			for x := range w {
				v := math.Sin(float64(x)*0.12+float64(y)*0.08)*50 + 128
				img.SetNRGBA(x, y, color.NRGBA{R: byte(v), G: 110, B: 140, A: 255})
			}
		}
		var buf bytes.Buffer
		_ = png.Encode(&buf, img)
		return buf.Bytes()
	}

	heroPath := filepath.Join(texDir, "hero.png")
	origHero := makePNG(256, 256)
	if err := os.WriteFile(heroPath, origHero, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(texDir, "hero_normal.png"), makePNG(256, 256), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(texDir, "small_icon.png"), makePNG(64, 64), 0o644); err != nil {
		t.Fatal(err)
	}

	units := make([]map[string]any, 20)
	for i := range 20 {
		units[i] = map[string]any{"hp": 100.5 + float64(i)*3.25, "crit": 0.15 + float64(i)*0.01}
	}
	jsonBytes, _ := json.MarshalIndent(map[string]any{"units": units}, "", "  ")
	if err := os.WriteFile(filepath.Join(cfgDir, "balance.json"), jsonBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	srv, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve() }()
	defer func() { _ = srv.Shutdown(context.Background()) }()

	base := "http://" + srv.Addr()
	client := &http.Client{}
	doJSON := func(method, route, body string) (int, []byte) {
		t.Helper()
		var r io.Reader
		if body != "" {
			r = strings.NewReader(body)
		}
		req, _ := http.NewRequest(method, base+route, r)
		req.Header.Set(HeaderToken, srv.Token())
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		return resp.StatusCode, b
	}

	// 1. GET /api/v1/assets/scan
	code, b := doJSON(http.MethodGet, RouteAssetsScan, "")
	if code != http.StatusOK {
		t.Fatalf("scan status=%d body=%s", code, string(b))
	}
	var scanRes struct {
		ProtectableImages int `json:"protectable_images"`
		GuardedImages     int `json:"guarded_images"`
		CanaryJSONFiles   int `json:"canary_json_files"`
	}
	_ = json.Unmarshal(b, &scanRes)
	if scanRes.ProtectableImages != 1 || scanRes.GuardedImages != 1 || scanRes.CanaryJSONFiles != 1 {
		t.Fatalf("unexpected scan summary: %+v (%s)", scanRes, string(b))
	}

	// 2. POST /api/v1/assets/preview-json (project rel_path + path traversal blocked)
	code, b = doJSON(http.MethodPost, RouteAssetsPreviewJS, `{"rel_path":"Assets/Config/balance.json"}`)
	if code != http.StatusOK || !strings.Contains(string(b), `"mutated_count"`) {
		t.Fatalf("preview-json failed: status=%d body=%s", code, string(b))
	}
	code, _ = doJSON(http.MethodPost, RouteAssetsPreviewJS, `{"rel_path":"../outside.json"}`)
	if code != http.StatusBadRequest {
		t.Fatalf("path traversal should fail 400, got %d", code)
	}

	// 3. POST /api/v1/assets/protect-batch -> valid ZIP containing evidence.seal, original untouched.
	code, b = doJSON(http.MethodPost, RouteAssetsProtect, `{"use_project":true,"include_heatmap":true,"build_id":"srv-zip-01"}`)
	if code != http.StatusOK {
		t.Fatalf("protect-batch failed: status=%d body=%s", code, string(b))
	}
	var batchRes struct {
		ZipName string `json:"zip_name"`
		ZipB64  string `json:"zip_b64"`
	}
	_ = json.Unmarshal(b, &batchRes)
	zipRaw, err := base64.StdEncoding.DecodeString(batchRes.ZipB64)
	if err != nil {
		t.Fatalf("decode zip b64: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(zipRaw), int64(len(zipRaw)))
	if err != nil {
		t.Fatalf("invalid zip returned: %v", err)
	}
	hasSeal := false
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, ".seal") {
			hasSeal = true
		}
	}
	if !hasSeal {
		t.Fatal("returned batch ZIP missing evidence.seal")
	}
	afterHero, _ := os.ReadFile(heroPath)
	if !bytes.Equal(afterHero, origHero) {
		t.Fatal("protect-batch mutated original hero.png")
	}

	// 4. GET /api/v1/toolchain & POST /api/v1/toolchain/godot-pck-key
	code, b = doJSON(http.MethodGet, RouteToolchain, "")
	if code != http.StatusOK || !strings.Contains(string(b), "Obfuz") || !strings.Contains(string(b), "GDMaim") {
		t.Fatalf("toolchain failed: status=%d body=%s", code, string(b))
	}
	code, b = doJSON(http.MethodPost, RouteGodotPCKKey, `{}`)
	if code != http.StatusOK {
		t.Fatalf("godot-pck-key failed: status=%d body=%s", code, string(b))
	}
	var pck struct {
		KeyHex  string `json:"key_hex"`
		Snippet string `json:"snippet"`
	}
	_ = json.Unmarshal(b, &pck)
	if len(pck.KeyHex) != 64 || !strings.Contains(pck.Snippet, pck.KeyHex) {
		t.Fatalf("unexpected godot pck key response: %+v", pck)
	}

	// 5. Stage apply + download .seal + reject path traversal on /api/v1/seals/download
	code, b = doJSON(http.MethodPost, RouteStagingApply, `{"build_id":"dl-test-01"}`)
	if code != http.StatusOK {
		t.Fatalf("stage apply failed: status=%d body=%s", code, string(b))
	}
	code, b = doJSON(http.MethodGet, RouteSealsDownload+"?file=evidence_dl-test-01.seal", "")
	if code != http.StatusOK || !strings.Contains(string(b), "dl-test-01") {
		t.Fatalf("seal download failed: status=%d body=%s", code, string(b))
	}
	code, _ = doJSON(http.MethodGet, RouteSealsDownload+"?file=../.gameseal.key", "")
	if code != http.StatusBadRequest {
		t.Fatalf("seal download traversal must fail 400, got %d", code)
	}
	// Restore cleanly.
	code, b = doJSON(http.MethodPost, RouteStagingRestore, `{}`)
	if code != http.StatusOK || !strings.Contains(string(b), `"byte_exact":true`) {
		t.Fatalf("stage restore proof failed: status=%d body=%s", code, string(b))
	}
}
