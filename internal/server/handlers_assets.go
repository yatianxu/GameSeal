// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/yatianxu/GameSeal/internal/adapters"
	"github.com/yatianxu/GameSeal/internal/config"
	"github.com/yatianxu/GameSeal/internal/core/crypto"
	"github.com/yatianxu/GameSeal/internal/core/protect"
	"github.com/yatianxu/GameSeal/internal/core/watermark"
)

// Additional REST endpoints supporting quick asset protection, diff inspection,
// PRD §7 external toolchain orchestration, seal download, and configured build wrap.
const (
	RouteAssetsScan      = "/api/v1/assets/scan"
	RouteAssetsPreviewJS = "/api/v1/assets/preview-json"
	RouteAssetsProtect   = "/api/v1/assets/protect-batch"
	RouteToolchain       = "/api/v1/toolchain"
	RouteGodotPCKKey     = "/api/v1/toolchain/godot-pck-key"
	RouteSealsDownload   = "/api/v1/seals/download"
	RouteBuildRun        = "/api/v1/build/run"
)

func (s *Server) handleAssetsScan(w http.ResponseWriter, _ *http.Request) {
	rep, err := protect.ScanProject(s.projectDir)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) handlePreviewJSON(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RelPath  string `json:"rel_path"`
		Filename string `json:"filename"`
		Content  string `json:"content"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	var raw []byte
	filename := body.Filename
	if body.RelPath != "" {
		abs, err := s.resolveInsideProject(body.RelPath)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		b, err := os.ReadFile(abs)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "file not found"})
			return
		}
		raw = b
		if filename == "" {
			filename = filepath.Base(abs)
		}
	} else if body.Content != "" {
		raw = []byte(body.Content)
		if filename == "" {
			filename = "balance.json"
		}
	} else {
		// Built-in sample JSON so users can test JSON canary diff immediately.
		filename = "sample_balance.json"
		raw = sampleLabJSON()
	}

	projectID := "gameseal-lab"
	zeroWidth := false
	if cfg, err := config.Load(s.projectDir); err == nil {
		projectID = cfg.ProjectID
		zeroWidth = cfg.Canary.ZeroWidth
	}
	mk, err := config.LoadKey(s.projectDir)
	if err != nil {
		mk, _ = crypto.GenerateKey(nil)
	}
	kCanary, _ := mk.Derive(projectID, crypto.PurposeCanary)
	kTag, _ := mk.Derive(projectID, crypto.PurposeTag)
	payload := watermark.Payload{
		Version:   watermark.PayloadVersionV1,
		AuthorTag: watermark.ComputeAuthorTag(kTag, projectID),
		BuildTag:  1,
		AssetTag:  1,
	}

	diff, err := protect.PreviewJSONDiff(filename, raw, kCanary, payload, zeroWidth)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, diff)
}

func (s *Server) handleProtectBatch(w http.ResponseWriter, r *http.Request) {
	var body struct {
		UseProject     bool    `json:"use_project"`
		IncludeHeatmap bool    `json:"include_heatmap"`
		Strength       float64 `json:"strength"`
		BuildID        string  `json:"build_id"`
		Files          []struct {
			Name       string `json:"name"`
			ContentB64 string `json:"content_b64"`
		} `json:"files"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 48<<20)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	var inputs []protect.InputFile
	if body.UseProject {
		scan, err := protect.ScanProject(s.projectDir)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		for _, item := range scan.Items {
			abs, err := s.resolveInsideProject(item.RelPath)
			if err != nil {
				continue
			}
			raw, rerr := os.ReadFile(abs)
			if rerr != nil {
				continue
			}
			inputs = append(inputs, protect.InputFile{RelPath: item.RelPath, Data: raw})
		}
	} else {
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
			inputs = append(inputs, protect.InputFile{RelPath: filepath.Base(f.Name), Data: data})
		}
	}
	if len(inputs) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "no input files to protect"})
		return
	}

	zipBytes, res, err := protect.ProtectFilesToZip(inputs, protect.Options{
		ProjectDir:     s.projectDir,
		BuildID:        body.BuildID,
		Strength:       body.Strength,
		IncludeHeatmap: body.IncludeHeatmap,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"result":   res,
		"zip_name": fmt.Sprintf("gameseal-protected-%s.zip", res.BuildID),
		"zip_b64":  base64.StdEncoding.EncodeToString(zipBytes),
	})
}

func (s *Server) handleToolchain(w http.ResponseWriter, r *http.Request) {
	var cfgPtr *config.Config
	if cfg, err := config.Load(s.projectDir); err == nil {
		cfgPtr = &cfg
	}
	rep := adapters.InspectToolchain(r.Context(), s.projectDir, cfgPtr)
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) handleGodotPCKKey(w http.ResponseWriter, _ *http.Request) {
	hexKey, snippet, err := adapters.GenerateGodotPCKKey()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	// Never log the generated PCK encryption key.
	s.logger.Log("info", "server", "Generated ephemeral 256-bit Godot PCK key in memory", "not persisted to disk")
	writeJSON(w, http.StatusOK, map[string]string{
		"key_hex": hexKey,
		"snippet": snippet,
	})
}

func (s *Server) handleDownloadSeal(w http.ResponseWriter, r *http.Request) {
	file := r.URL.Query().Get("file")
	if file == "" || filepath.Base(file) != file || !strings.HasSuffix(file, ".seal") || strings.ContainsAny(file, `/\"`) {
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
	target := filepath.Join(dirAbs, filepath.Base(file))
	b, err := os.ReadFile(target) //nolint:gosec // filename restricted to base .seal inside configured evidence dir
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "seal not found"})
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filepath.Base(file)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b) //nolint:gosec // attachment download with application/octet-stream and nosniff
}

// handleRunConfiguredBuild executes ONLY the explicitly configured build.command
// from gameseal.yaml under SanitizedEnv (never arbitrary unconfigured commands).
func (s *Server) handleRunConfiguredBuild(w http.ResponseWriter, r *http.Request) {
	cfg, err := config.Load(s.projectDir)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "gameseal.yaml not loaded"})
		return
	}
	fields := strings.Fields(strings.TrimSpace(cfg.Build.Command))
	if len(fields) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "build.command is not configured in gameseal.yaml"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
	defer cancel()
	//nolint:gosec // G204: executes only the command explicitly configured by the developer in gameseal.yaml.
	cmd := exec.CommandContext(ctx, fields[0], fields[1:]...)
	cmd.Dir = s.projectDir
	cmd.Env = adapters.SanitizedEnv(os.Environ())
	out, err := cmd.CombinedOutput()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"ok":     false,
			"error":  err.Error(),
			"output": string(out),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"command": cfg.Build.Command,
		"output":  string(out),
	})
}

func (s *Server) resolveInsideProject(rel string) (string, error) {
	cleaned := filepath.Clean(filepath.FromSlash(rel))
	if filepath.IsAbs(cleaned) || strings.HasPrefix(cleaned, "..") {
		return "", fmt.Errorf("invalid relative path %q", rel)
	}
	abs := filepath.Join(s.projectDir, cleaned)
	absRel, err := filepath.Rel(s.projectDir, abs)
	if err != nil || strings.HasPrefix(absRel, "..") {
		return "", fmt.Errorf("path escapes project root: %q", rel)
	}
	return abs, nil
}

func sampleLabJSON() []byte {
	units := make([]map[string]any, 20)
	for i := range 20 {
		units[i] = map[string]any{
			"id":          1000 + i,
			"name":        fmt.Sprintf("Unit_%02d", i+1),
			"move_speed":  3.1415 + float64(i)*0.17,
			"crit_chance": 0.1234 + float64(i)*0.013,
			"armor_mult":  1.4567 + float64(i)*0.09,
		}
	}
	b, _ := json.MarshalIndent(map[string]any{"version": 1.0, "units": units}, "", "  ")
	return append(b, '\n')
}
