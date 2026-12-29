// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/yatianxu/GameSeal/internal/config"
	"github.com/yatianxu/GameSeal/internal/core/staging"
	"github.com/yatianxu/GameSeal/webui"
)

// HeaderToken is the required authentication header for all /api/v1/* routes.
const HeaderToken = "X-GameSeal-Token" //nolint:gosec // header name, not a credential

// REST API endpoints specified in PRD §6.
const (
	RouteStatus           = "/api/v1/status"
	RouteConfig           = "/api/v1/config"
	RouteStagingRestore   = "/api/v1/staging/restore"
	RouteAuditRun         = "/api/v1/audit/run"
	RouteWatermarkPreview = "/api/v1/lab/watermark-preview"
	RouteSeals            = "/api/v1/seals"
	RouteSealsInspect     = "/api/v1/seals/inspect"
	RouteForensicsVerify  = "/api/v1/forensics/verify"
)

// Server serves the offline local Web UI and REST API over loopback only.
type Server struct {
	projectDir string
	token      string
	addr       string
	httpServer *http.Server
	listener   net.Listener
}

// New creates a local server bound to 127.0.0.1 on a random free port with a
// fresh 128-bit session token (PRD §6).
func New(projectDir string) (*Server, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return nil, fmt.Errorf("generate session token: %w", err)
	}
	token := hex.EncodeToString(raw[:])

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listen 127.0.0.1:0: %w", err)
	}

	s := &Server{
		projectDir: projectDir,
		token:      token,
		addr:       ln.Addr().String(),
		listener:   ln,
	}
	handler, err := s.routes()
	if err != nil {
		_ = ln.Close()
		return nil, err
	}
	s.httpServer = &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	return s, nil
}

// Addr returns the bound loopback address ("127.0.0.1:<port>").
func (s *Server) Addr() string { return s.addr }

// SessionURL returns the one-time browser URL passing the token via URL hash.
func (s *Server) SessionURL() string {
	return fmt.Sprintf("http://%s/#token=%s", s.addr, s.token)
}

// Token returns the session token (for tests and CLI startup handoff only).
func (s *Server) Token() string { return s.token }

// Serve runs the HTTP server until Shutdown is called.
func (s *Server) Serve() error {
	err := s.httpServer.Serve(s.listener)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// Shutdown gracefully stops the HTTP server.
func (s *Server) Shutdown(ctx context.Context) error {
	return s.httpServer.Shutdown(ctx)
}

func (s *Server) routes() (http.Handler, error) {
	dist, err := webui.DistFS()
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.FS(dist)))

	api := http.NewServeMux()
	api.HandleFunc("GET "+RouteStatus, s.handleStatus)
	api.HandleFunc("GET "+RouteConfig, s.handleNotImplemented)
	api.HandleFunc("PUT "+RouteConfig, s.handleNotImplemented)
	api.HandleFunc("POST "+RouteStagingRestore, s.handleNotImplemented)
	api.HandleFunc("POST "+RouteAuditRun, s.handleNotImplemented)
	api.HandleFunc("POST "+RouteWatermarkPreview, s.handleNotImplemented)
	api.HandleFunc("GET "+RouteSeals, s.handleNotImplemented)
	api.HandleFunc("POST "+RouteSealsInspect, s.handleNotImplemented)
	api.HandleFunc("POST "+RouteForensicsVerify, s.handleNotImplemented)

	mux.Handle("/api/v1/", s.securityMiddleware(api))
	return s.hostGuard(mux), nil
}

// hostGuard rejects non-loopback Host headers to prevent DNS Rebinding.
func (s *Server) hostGuard(next http.Handler) http.Handler {
	_, port, _ := net.SplitHostPort(s.addr)
	allowed1 := "127.0.0.1:" + port
	allowed2 := "localhost:" + port
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != allowed1 && r.Host != allowed2 {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// securityMiddleware enforces X-GameSeal-Token and Origin checks on all API calls.
func (s *Server) securityMiddleware(next http.Handler) http.Handler {
	_, port, _ := net.SplitHostPort(s.addr)
	allowedOrigins := map[string]bool{
		"http://127.0.0.1:" + port: true,
		"http://localhost:" + port: true,
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); origin != "" {
			u, err := url.Parse(origin)
			if err != nil || !allowedOrigins[u.Scheme+"://"+u.Host] {
				http.Error(w, "forbidden origin", http.StatusForbidden)
				return
			}
		}
		got := r.Header.Get(HeaderToken)
		if subtle.ConstantTimeCompare([]byte(got), []byte(s.token)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// StatusResponse is returned by GET /api/v1/status. Never contains raw keys.
type StatusResponse struct {
	ProjectID      string         `json:"project_id,omitempty"`
	Engine         string         `json:"engine,omitempty"`
	ConfigLoaded   bool           `json:"config_loaded"`
	KeyConfigured  bool           `json:"key_configured"`
	KeyFingerprint string         `json:"key_fingerprint,omitempty"`
	Staging        staging.Status `json:"staging"`
}

func (s *Server) handleStatus(w http.ResponseWriter, _ *http.Request) {
	resp := StatusResponse{}
	if cfg, err := config.Load(s.projectDir); err == nil {
		resp.ConfigLoaded = true
		resp.ProjectID = cfg.ProjectID
		resp.Engine = cfg.Engine
	}
	if key, err := config.LoadKey(s.projectDir); err == nil {
		resp.KeyConfigured = true
		resp.KeyFingerprint = key.Fingerprint()
	}
	if st, err := staging.GetStatus(s.projectDir); err == nil {
		resp.Staging = st
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleNotImplemented(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusNotImplemented, map[string]string{
		"error": "endpoint planned for Phase 1 (v0.1)",
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
