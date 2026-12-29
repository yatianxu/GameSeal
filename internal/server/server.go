// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/yatianxu/GameSeal/internal/adapters"
	"github.com/yatianxu/GameSeal/internal/config"
	"github.com/yatianxu/GameSeal/internal/core/audit"
	"github.com/yatianxu/GameSeal/internal/core/crypto"
	"github.com/yatianxu/GameSeal/internal/core/evidence"
	"github.com/yatianxu/GameSeal/internal/core/forensics"
	"github.com/yatianxu/GameSeal/internal/core/staging"
	"github.com/yatianxu/GameSeal/internal/core/watermark"
	"github.com/yatianxu/GameSeal/webui"
)

// HeaderToken is the required authentication header for all /api/v1/* routes.
const HeaderToken = "X-GameSeal-Token" //nolint:gosec // header name, not a credential

// REST API endpoints specified in PRD §6 + diagnostics & quick-init.
const (
	RouteStatus           = "/api/v1/status"
	RouteInit             = "/api/v1/init"
	RouteConfig           = "/api/v1/config"
	RouteStagingApply     = "/api/v1/staging/apply"
	RouteStagingRestore   = "/api/v1/staging/restore"
	RouteAuditRun         = "/api/v1/audit/run"
	RouteWatermarkPreview = "/api/v1/lab/watermark-preview"
	RouteSeals            = "/api/v1/seals"
	RouteSealsInspect     = "/api/v1/seals/inspect"
	RouteForensicsVerify  = "/api/v1/forensics/verify"
	RouteLogs             = "/api/v1/logs"
	RouteClientLog        = "/api/v1/logs/client"
)

// Options configures the local Web UI server.
type Options struct {
	// Port specifies the loopback TCP port (0 = random free port, default).
	Port int
	// LogWriter mirrors structured server/API logs to terminal when non-nil.
	LogWriter io.Writer
	// LogFile writes persistent logs outside the project tree when non-empty.
	LogFile string
}

// Server serves the offline local Web UI and REST API over loopback only.
type Server struct {
	projectDir string
	token      string
	addr       string
	httpServer *http.Server
	listener   net.Listener
	logger     *EventLogger
}

// New creates a local server bound to 127.0.0.1 on a random free port with a
// fresh 128-bit session token (PRD §6).
func New(projectDir string) (*Server, error) {
	return NewWithOptions(projectDir, Options{})
}

// NewWithOptions creates a loopback-only local server with optional port & logging.
func NewWithOptions(projectDir string, opts Options) (*Server, error) {
	absDir, err := filepath.Abs(projectDir)
	if err == nil {
		projectDir = absDir
	}
	if opts.Port < 0 || opts.Port > 65535 {
		return nil, fmt.Errorf("invalid port %d (must be 0..65535)", opts.Port)
	}

	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return nil, fmt.Errorf("generate session token: %w", err)
	}
	token := hex.EncodeToString(raw[:])

	bindAddr := fmt.Sprintf("127.0.0.1:%d", opts.Port)
	ln, err := net.Listen("tcp", bindAddr)
	if err != nil {
		return nil, fmt.Errorf("listen %s: %w", bindAddr, err)
	}

	logger := NewEventLogger(opts.LogWriter, opts.LogFile)

	s := &Server{
		projectDir: projectDir,
		token:      token,
		addr:       ln.Addr().String(),
		listener:   ln,
		logger:     logger,
	}
	handler, err := s.routes()
	if err != nil {
		_ = ln.Close()
		_ = logger.Close()
		return nil, err
	}
	s.httpServer = &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	s.logger.Log("info", "server", "GameSeal local Web UI initialized", fmt.Sprintf("addr=http://%s project=%s", s.addr, s.projectDir))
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

// Logger returns the server's structured EventLogger.
func (s *Server) Logger() *EventLogger { return s.logger }

// LogFile returns the active persistent log file path (or empty string).
func (s *Server) LogFile() string { return s.logger.FilePath() }

// Serve runs the HTTP server until Shutdown is called.
func (s *Server) Serve() error {
	s.logger.Log("info", "server", "HTTP listener started", "bind=127.0.0.1 (loopback-only)")
	err := s.httpServer.Serve(s.listener)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	if err != nil {
		s.logger.Log("error", "server", "HTTP server stopped with error", err.Error())
	}
	return err
}

// Shutdown gracefully stops the HTTP server and closes the log file.
func (s *Server) Shutdown(ctx context.Context) error {
	s.logger.Log("info", "server", "Shutting down GameSeal Web UI", "")
	err := s.httpServer.Shutdown(ctx)
	_ = s.logger.Close()
	return err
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
	api.HandleFunc("POST "+RouteInit, s.handleInit)
	api.HandleFunc("GET "+RouteConfig, s.handleGetConfig)
	api.HandleFunc("PUT "+RouteConfig, s.handlePutConfig)
	api.HandleFunc("POST "+RouteStagingApply, s.handleStagingApply)
	api.HandleFunc("POST "+RouteStagingRestore, s.handleStagingRestore)
	api.HandleFunc("POST "+RouteAuditRun, s.handleAuditRun)
	api.HandleFunc("POST "+RouteWatermarkPreview, s.handleWatermarkPreview)
	api.HandleFunc("GET "+RouteSeals, s.handleListSeals)
	api.HandleFunc("POST "+RouteSealsInspect, s.handleInspectSeal)
	api.HandleFunc("GET "+RouteSealsDownload, s.handleDownloadSeal)
	api.HandleFunc("POST "+RouteForensicsVerify, s.handleForensicsVerify)
	api.HandleFunc("GET "+RouteAssetsScan, s.handleAssetsScan)
	api.HandleFunc("POST "+RouteAssetsPreviewJS, s.handlePreviewJSON)
	api.HandleFunc("POST "+RouteAssetsProtect, s.handleProtectBatch)
	api.HandleFunc("GET "+RouteToolchain, s.handleToolchain)
	api.HandleFunc("POST "+RouteGodotPCKKey, s.handleGodotPCKKey)
	api.HandleFunc("POST "+RouteBuildRun, s.handleRunConfiguredBuild)
	api.HandleFunc("GET "+RouteLogs, s.handleGetLogs)
	api.HandleFunc("DELETE "+RouteLogs, s.handleClearLogs)
	api.HandleFunc("POST "+RouteClientLog, s.handleClientLog)

	mux.Handle("/api/v1/", s.securityMiddleware(s.requestLogMiddleware(api)))
	return s.hostGuard(mux), nil
}

// hostGuard rejects non-loopback Host headers to prevent DNS Rebinding.
func (s *Server) hostGuard(next http.Handler) http.Handler {
	_, port, _ := net.SplitHostPort(s.addr)
	allowed1 := "127.0.0.1:" + port
	allowed2 := "localhost:" + port
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != allowed1 && r.Host != allowed2 {
			s.logger.Log("warn", "security", "Rejected request with forbidden Host header", fmt.Sprintf("host=%q path=%s", r.Host, r.URL.Path))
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
				s.logger.Log("warn", "security", "Rejected API request with forbidden Origin", fmt.Sprintf("origin=%q path=%s", origin, r.URL.Path))
				http.Error(w, "forbidden origin", http.StatusForbidden)
				return
			}
		}
		got := r.Header.Get(HeaderToken)
		if subtle.ConstantTimeCompare([]byte(got), []byte(s.token)) != 1 {
			s.logger.Log("warn", "security", "Rejected unauthorized API request", fmt.Sprintf("method=%s path=%s", r.Method, r.URL.Path))
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

type statusCaptureWriter struct {
	http.ResponseWriter
	status int
	errBuf bytes.Buffer
}

func (w *statusCaptureWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusCaptureWriter) Write(p []byte) (int, error) {
	if w.status >= 400 && w.errBuf.Len() < 512 {
		w.errBuf.Write(p)
	}
	return w.ResponseWriter.Write(p)
}

func (s *Server) requestLogMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		cw := &statusCaptureWriter{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			if rec := recover(); rec != nil {
				s.logger.Log("error", "api", fmt.Sprintf("PANIC %s %s", r.Method, r.URL.Path), fmt.Sprint(rec))
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal server panic"})
			}
		}()
		next.ServeHTTP(cw, r)
		// Avoid recursive noise when polling /api/v1/logs.
		if r.URL.Path == RouteLogs && r.Method == http.MethodGet && cw.status < 400 {
			return
		}
		dur := time.Since(start).Milliseconds()
		detail := fmt.Sprintf("status=%d duration=%dms", cw.status, dur)
		if cw.status >= 500 {
			s.logger.Log("error", "api", fmt.Sprintf("%s %s", r.Method, r.URL.Path), detail+" body="+strings.TrimSpace(cw.errBuf.String()))
		} else if cw.status >= 400 {
			s.logger.Log("warn", "api", fmt.Sprintf("%s %s", r.Method, r.URL.Path), detail+" body="+strings.TrimSpace(cw.errBuf.String()))
		} else {
			s.logger.Log("info", "api", fmt.Sprintf("%s %s", r.Method, r.URL.Path), detail)
		}
	})
}

// StatusResponse is returned by GET /api/v1/status. Never contains raw keys.
type StatusResponse struct {
	ProjectDir     string         `json:"project_dir"`
	ProjectID      string         `json:"project_id,omitempty"`
	Engine         string         `json:"engine,omitempty"`
	ConfigLoaded   bool           `json:"config_loaded"`
	KeyConfigured  bool           `json:"key_configured"`
	KeyFingerprint string         `json:"key_fingerprint,omitempty"`
	Staging        staging.Status `json:"staging"`
	SealCount      int            `json:"seal_count"`
	LogFile        string         `json:"log_file,omitempty"`
}

func (s *Server) handleStatus(w http.ResponseWriter, _ *http.Request) {
	resp := StatusResponse{
		ProjectDir: s.projectDir,
		LogFile:    s.LogFile(),
	}
	var evDir string
	if cfg, err := config.Load(s.projectDir); err == nil {
		resp.ConfigLoaded = true
		resp.ProjectID = cfg.ProjectID
		resp.Engine = cfg.Engine
		evDir = cfg.Evidence.OutputDir
	}
	if key, err := config.LoadKey(s.projectDir); err == nil {
		resp.KeyConfigured = true
		resp.KeyFingerprint = key.Fingerprint()
	}
	if st, err := staging.GetStatus(s.projectDir); err == nil {
		resp.Staging = st
	}
	resp.SealCount = len(s.findSealFiles(evDir))
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleInit(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ProjectID string `json:"project_id"`
		Engine    string `json:"engine"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if body.Engine == "" {
		body.Engine = "generic"
	}
	res, err := config.Init(s.projectDir, strings.TrimSpace(body.ProjectID), body.Engine)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.logger.Log("info", "server", "Initialized project via Web UI", fmt.Sprintf("project_id=%s engine=%s key=%s", body.ProjectID, body.Engine, res.KeyFingerprint))
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleGetConfig(w http.ResponseWriter, _ *http.Request) {
	cfg, err := config.Load(s.projectDir)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	raw, _ := os.ReadFile(filepath.Join(s.projectDir, config.FileName))
	writeJSON(w, http.StatusOK, map[string]any{
		"config": cfg,
		"yaml":   string(raw),
	})
}

func (s *Server) handlePutConfig(w http.ResponseWriter, r *http.Request) {
	var body struct {
		YAML   string         `json:"yaml"`
		Config *config.Config `json:"config"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	var cfg config.Config
	var raw []byte
	if body.YAML != "" {
		dec := yaml.NewDecoder(strings.NewReader(body.YAML))
		dec.KnownFields(true)
		if err := dec.Decode(&cfg); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		raw = []byte(body.YAML)
	} else if body.Config != nil {
		cfg = *body.Config
		var err error
		raw, err = yaml.Marshal(cfg)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
	} else {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "yaml or config field required"})
		return
	}
	if err := cfg.Validate(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	//nolint:gosec // G306: gameseal.yaml is a non-secret shared config file.
	if err := os.WriteFile(filepath.Join(s.projectDir, config.FileName), raw, 0o644); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "config": cfg, "yaml": string(raw)})
}

func (s *Server) handleStagingApply(w http.ResponseWriter, r *http.Request) {
	var body struct {
		BuildID string `json:"build_id"`
		Commit  string `json:"commit"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&body)
	res, err := staging.ApplyWithOptions(s.projectDir, staging.ApplyOptions{
		BuildID:   body.BuildID,
		GitCommit: body.Commit,
	})
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleStagingRestore(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Force bool `json:"force"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&body)
	res, err := staging.RestoreWithOptions(s.projectDir, body.Force)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleAuditRun(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Target string `json:"target"`
		Engine string `json:"engine"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&body)
	target := body.Target
	if target == "" {
		target = s.projectDir
	} else if !filepath.IsAbs(target) {
		target = filepath.Join(s.projectDir, target)
	}
	engine := body.Engine
	if engine == "" {
		if cfg, err := config.Load(s.projectDir); err == nil {
			engine = cfg.Engine
		}
	}
	rep, err := audit.Run(r.Context(), target, engine)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	_ = adapters.MergeAudit(r.Context(), target, rep.Engine, &rep)
	writeJSON(w, http.StatusOK, map[string]any{
		"report":   rep,
		"blocking": rep.HasBlocking(),
	})
}

func (s *Server) handleWatermarkPreview(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RelPath     string  `json:"rel_path"`
		ImageB64    string  `json:"image_b64"`
		Filename    string  `json:"filename"`
		Strength    float64 `json:"strength"`
		MinPSNR     float64 `json:"min_psnr"`
		JPEGQuality int     `json:"jpeg_quality"`
		CropOffset  int     `json:"crop_offset"`
		UseSample   bool    `json:"use_sample"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 16<<20)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	var srcImg image.Image
	if body.RelPath != "" {
		abs, err := s.resolveInsideProject(body.RelPath)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		raw, err := os.ReadFile(abs)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "image file not found"})
			return
		}
		var derr error
		srcImg, _, derr = watermark.DecodeImage(bytes.NewReader(raw))
		if derr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported image format: " + derr.Error()})
			return
		}
		if body.Filename == "" {
			body.Filename = body.RelPath
		}
	} else if body.UseSample || body.ImageB64 == "" {
		srcImg = generateLabSampleTexture(256, 256)
		if body.Filename == "" {
			body.Filename = "sample_albedo.png"
		}
	} else {
		rawB64 := body.ImageB64
		if idx := strings.Index(rawB64, ","); idx >= 0 {
			rawB64 = rawB64[idx+1:]
		}
		raw, err := base64.StdEncoding.DecodeString(rawB64)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid base64 image"})
			return
		}
		var derr error
		srcImg, _, derr = watermark.DecodeImage(bytes.NewReader(raw))
		if derr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported image format: " + derr.Error()})
			return
		}
	}

	projectID := "gameseal-lab"
	if cfg, err := config.Load(s.projectDir); err == nil {
		projectID = cfg.ProjectID
	}
	mk, err := config.LoadKey(s.projectDir)
	if err != nil {
		mk, _ = crypto.GenerateKey(nil)
	}
	kWM, _ := mk.Derive(projectID, crypto.PurposeWatermark)
	kTag, _ := mk.Derive(projectID, crypto.PurposeTag)

	payload := watermark.Payload{
		Version:   watermark.PayloadVersionV1,
		AuthorTag: watermark.ComputeAuthorTag(kTag, projectID),
		BuildTag:  1,
		AssetTag:  1,
	}

	prov := watermark.NewBuiltinProvider()
	emb, err := prov.Embed(srcImg, body.Filename, watermark.EmbedOptions{
		KeyWM:    kWM,
		Payload:  payload,
		MinPSNR:  body.MinPSNR,
		Strength: body.Strength,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	resp := map[string]any{
		"filename":         body.Filename,
		"width":            srcImg.Bounds().Dx(),
		"height":           srcImg.Bounds().Dy(),
		"skipped":          emb.Skipped,
		"guard_reason":     emb.GuardReason,
		"psnr":             math.Round(emb.PSNR*100) / 100,
		"blocks_used":      emb.BlocksUsed,
		"original_png_b64": encodePNGDataURL(srcImg),
	}

	if !emb.Skipped && emb.Image != nil {
		resp["watermarked_png_b64"] = encodePNGDataURL(emb.Image)
		resp["heatmap_png_b64"] = encodePNGDataURL(watermark.DiffHeatmap(srcImg, emb.Image, 20.0))

		extClean, _ := prov.Extract(emb.Image, watermark.ExtractOptions{KeyWM: kWM, ExpectedAuthorTag: payload.AuthorTag})
		resp["clean_extract"] = extClean

		jq := body.JPEGQuality
		if jq <= 0 || jq > 100 {
			jq = 80
		}
		var jbuf bytes.Buffer
		_ = jpeg.Encode(&jbuf, emb.Image, &jpeg.Options{Quality: jq})
		if jImg, _, jerr := watermark.DecodeImage(&jbuf); jerr == nil {
			extJPEG, _ := prov.Extract(jImg, watermark.ExtractOptions{KeyWM: kWM, ExpectedAuthorTag: payload.AuthorTag})
			resp["jpeg_attack"] = map[string]any{"quality": jq, "result": extJPEG}
		}

		off := body.CropOffset
		if off <= 0 {
			off = 19
		}
		b := emb.Image.Bounds()
		if b.Dx() > off+128 && b.Dy() > off+128 {
			cw, ch := b.Dx()-off-7, b.Dy()-off-11
			cropped := image.NewNRGBA(image.Rect(0, 0, cw, ch))
			for y := range ch {
				for x := range cw {
					cropped.Set(x, y, emb.Image.At(b.Min.X+off+x, b.Min.Y+off+y))
				}
			}
			extCrop, _ := prov.Extract(cropped, watermark.ExtractOptions{KeyWM: kWM, ExpectedAuthorTag: payload.AuthorTag})
			resp["crop_attack"] = map[string]any{"offset_x": off, "offset_y": off, "width": cw, "height": ch, "result": extCrop}
		}
	}

	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleListSeals(w http.ResponseWriter, _ *http.Request) {
	evDir := "evidence"
	if cfg, err := config.Load(s.projectDir); err == nil && cfg.Evidence.OutputDir != "" {
		evDir = cfg.Evidence.OutputDir
	}
	files := s.findSealFiles(evDir)
	type sealSummary struct {
		File       string `json:"file"`
		ProjectID  string `json:"project_id"`
		BuildID    string `json:"build_id"`
		CreatedAt  string `json:"created_at"`
		SealSHA256 string `json:"seal_sha256"`
		PublicOK   bool   `json:"public_ok"`
		HasRFC3161 bool   `json:"has_rfc3161"`
	}
	out := make([]sealSummary, 0, len(files))
	for _, p := range files {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var env evidence.Envelope
		if err := json.Unmarshal(b, &env); err != nil {
			continue
		}
		out = append(out, sealSummary{
			File:       filepath.Base(p),
			ProjectID:  env.ProjectID,
			BuildID:    env.BuildID,
			CreatedAt:  env.CreatedAt,
			SealSHA256: env.SealSHA256,
			PublicOK:   env.VerifyPublic() == nil,
			HasRFC3161: env.RFC3161TSRB64 != "",
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"seals": out})
}

func (s *Server) handleInspectSeal(w http.ResponseWriter, r *http.Request) {
	var body struct {
		File string `json:"file"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&body); err != nil || body.File == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "file is required"})
		return
	}
	if filepath.Base(body.File) != body.File || !strings.HasSuffix(body.File, ".seal") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid seal filename"})
		return
	}
	evDir := "evidence"
	if cfg, err := config.Load(s.projectDir); err == nil && cfg.Evidence.OutputDir != "" {
		evDir = cfg.Evidence.OutputDir
	}
	dirAbs := evDir
	if !filepath.IsAbs(dirAbs) {
		dirAbs = filepath.Join(s.projectDir, evDir)
	}
	b, err := os.ReadFile(filepath.Join(dirAbs, body.File))
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "seal not found"})
		return
	}
	var env evidence.Envelope
	if err := json.Unmarshal(b, &env); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "corrupt seal JSON"})
		return
	}
	mk, err := config.LoadKey(s.projectDir)
	if err != nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "local key unavailable: " + err.Error()})
		return
	}
	kSeal, err := mk.Derive(env.ProjectID, crypto.PurposeSeal)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	payload, err := env.Open(kSeal)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	tsrOK, _ := env.VerifyEmbeddedTSR()
	writeJSON(w, http.StatusOK, map[string]any{
		"file":         body.File,
		"project_id":   env.ProjectID,
		"build_id":     env.BuildID,
		"created_at":   env.CreatedAt,
		"seal_sha256":  env.SealSHA256,
		"tsr_verified": tsrOK,
		"payload":      payload,
	})
}

func (s *Server) handleForensicsVerify(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Files []struct {
			Name       string `json:"name"`
			ContentB64 string `json:"content_b64"`
		} `json:"files"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 32<<20)).Decode(&body); err != nil || len(body.Files) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "files array is required"})
		return
	}
	inputs := make([]forensics.InputFile, 0, len(body.Files))
	for _, f := range body.Files {
		rawB64 := f.ContentB64
		if idx := strings.Index(rawB64, ","); idx >= 0 {
			rawB64 = rawB64[idx+1:]
		}
		data, err := base64.StdEncoding.DecodeString(rawB64)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid base64 for " + f.Name})
			return
		}
		inputs = append(inputs, forensics.InputFile{Name: filepath.Base(f.Name), Data: data})
	}
	rep, err := forensics.VerifyFiles(inputs, forensics.Options{ProjectDir: s.projectDir})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	html, _ := forensics.ExportHTML(rep)
	writeJSON(w, http.StatusOK, map[string]any{
		"report":      rep,
		"html_report": html,
	})
}

func (s *Server) handleGetLogs(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"log_file": s.LogFile(),
		"entries":  s.logger.Entries(),
	})
}

func (s *Server) handleClearLogs(w http.ResponseWriter, _ *http.Request) {
	s.logger.Clear()
	s.logger.Log("info", "server", "Cleared in-memory log view", "")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleClientLog(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Level   string `json:"level"`
		Message string `json:"message"`
		Detail  string `json:"detail"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&body); err != nil || body.Message == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "message is required"})
		return
	}
	level := body.Level
	if level != "info" && level != "warn" && level != "error" {
		level = "error"
	}
	s.logger.Log(level, "client", body.Message, body.Detail)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) findSealFiles(evDir string) []string {
	if evDir == "" {
		evDir = "evidence"
	}
	dirAbs := evDir
	if !filepath.IsAbs(dirAbs) {
		dirAbs = filepath.Join(s.projectDir, evDir)
	}
	entries, err := os.ReadDir(dirAbs)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".seal") {
			out = append(out, filepath.Join(dirAbs, e.Name()))
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(out)))
	return out
}

func encodePNGDataURL(img image.Image) string {
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

func generateLabSampleTexture(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			fx, fy := float64(x), float64(y)
			v1 := math.Sin(fx*0.09+fy*0.06) * 58
			v2 := math.Cos(fx*0.21-fy*0.18) * 42
			v3 := math.Sin((fx*fx+fy*fy)*0.0004) * 32
			r := clampU8(134 + v1 + v2*0.5)
			g := clampU8(126 + v2 + v3*0.65)
			b := clampU8(118 + v3 - v1*0.45)
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: 255})
		}
	}
	return img
}

func clampU8(v float64) byte {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return byte(math.Round(v))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
