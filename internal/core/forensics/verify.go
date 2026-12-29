// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

// Package forensics implements blind watermark & JSON canary verification
// against suspect copied files and evidence.seal archives, plus standalone
// self-contained evidence report generation (PRD §5.1 / §6).
package forensics

import (
	"bytes"
	"encoding/json"
	"html/template"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/yatianxu/GameSeal/internal/config"
	"github.com/yatianxu/GameSeal/internal/core/canary"
	"github.com/yatianxu/GameSeal/internal/core/crypto"
	"github.com/yatianxu/GameSeal/internal/core/evidence"
	"github.com/yatianxu/GameSeal/internal/core/watermark"
)

// FileMatch records one verified forensic hit.
type FileMatch struct {
	Path            string             `json:"path"`
	Kind            string             `json:"kind"` // "image" | "json"
	Mode            string             `json:"mode"` // "dct_blind" | "level1_structured" | "level2_keyless"
	Matched         bool               `json:"matched"`
	Confidence      float64            `json:"confidence,omitempty"`
	PValue          float64            `json:"p_value,omitempty"`
	MatchedTails    int                `json:"matched_tails,omitempty"`
	TotalCandidates int                `json:"total_candidates,omitempty"`
	PhaseX          int                `json:"phase_x,omitempty"`
	PhaseY          int                `json:"phase_y,omitempty"`
	ECCFixed        int                `json:"ecc_fixed,omitempty"`
	Payload         *watermark.Payload `json:"payload,omitempty"`
	BuildID         string             `json:"build_id,omitempty"`
	OriginalAsset   string             `json:"original_asset,omitempty"`
	OriginalSHA256  string             `json:"original_sha256,omitempty"`
	SealSHA256      string             `json:"seal_sha256,omitempty"`
	CreatedAt       string             `json:"created_at,omitempty"`
}

// Report is the structured verification report returned by CLI, Web UI, and MCP.
type Report struct {
	ProjectID      string      `json:"project_id"`
	KeyFingerprint string      `json:"key_fingerprint"`
	GeneratedAt    string      `json:"generated_at"`
	SealsLoaded    int         `json:"seals_loaded"`
	TotalFiles     int         `json:"total_files"`
	MatchedFiles   int         `json:"matched_files"`
	Results        []FileMatch `json:"results"`
}

// InputFile is an in-memory suspect file (used by Web UI batch upload).
type InputFile struct {
	Name string
	Data []byte
}

// Options configures a verification run.
type Options struct {
	ProjectDir string
	SealPaths  []string // optional explicit evidence.seal paths; defaults to scanning config evidence.output_dir
	Provider   watermark.Provider
}

type loadedSeal struct {
	env     evidence.Envelope
	payload evidence.Payload
}

// VerifyPath inspects a single suspect file or recursively inspects a suspect directory.
func VerifyPath(suspectPath string, opts Options) (Report, error) {
	info, err := os.Stat(suspectPath)
	if err != nil {
		return Report{}, err
	}
	var files []InputFile
	if !info.IsDir() {
		b, rerr := os.ReadFile(suspectPath)
		if rerr != nil {
			return Report{}, rerr
		}
		files = append(files, InputFile{Name: filepath.Base(suspectPath), Data: b})
	} else {
		err = filepath.WalkDir(suspectPath, func(p string, d fs.DirEntry, werr error) error {
			if werr != nil || d.IsDir() {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(d.Name()))
			switch ext {
			case ".png", ".jpg", ".jpeg", ".webp", ".json":
				if !d.Type().IsRegular() {
					return nil
				}
				b, rerr := os.ReadFile(p) //nolint:gosec // G122: d.Type().IsRegular() excludes symlinks; reading suspect dir is intentional.
				if rerr != nil {
					return nil
				}
				rel, _ := filepath.Rel(suspectPath, p)
				files = append(files, InputFile{Name: filepath.ToSlash(rel), Data: b})
			}
			return nil
		})
		if err != nil {
			return Report{}, err
		}
		sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	}
	return VerifyFiles(files, opts)
}

// VerifyFiles inspects one or more in-memory suspect files using project keys
// and all available evidence.seal archives.
func VerifyFiles(files []InputFile, opts Options) (Report, error) {
	cfg, err := config.Load(opts.ProjectDir)
	if err != nil {
		return Report{}, err
	}
	mk, err := config.LoadKey(opts.ProjectDir)
	if err != nil {
		return Report{}, err
	}

	kWM, err := mk.Derive(cfg.ProjectID, crypto.PurposeWatermark)
	if err != nil {
		return Report{}, err
	}
	kCanary, err := mk.Derive(cfg.ProjectID, crypto.PurposeCanary)
	if err != nil {
		return Report{}, err
	}
	kTag, err := mk.Derive(cfg.ProjectID, crypto.PurposeTag)
	if err != nil {
		return Report{}, err
	}
	kSeal, err := mk.Derive(cfg.ProjectID, crypto.PurposeSeal)
	if err != nil {
		return Report{}, err
	}
	expectedAuthor := watermark.ComputeAuthorTag(kTag, cfg.ProjectID)

	seals := loadSeals(opts.ProjectDir, cfg.Evidence.OutputDir, opts.SealPaths, kSeal)

	prov := opts.Provider
	if prov == nil {
		prov = watermark.NewBuiltinProvider()
	}
	canaryCodec := canary.NewCodec()

	rep := Report{
		ProjectID:      cfg.ProjectID,
		KeyFingerprint: mk.Fingerprint(),
		GeneratedAt:    time.Now().UTC().Format(time.RFC3339),
		SealsLoaded:    len(seals),
		TotalFiles:     len(files),
		Results:        make([]FileMatch, 0, len(files)),
	}

	for _, f := range files {
		ext := strings.ToLower(filepath.Ext(f.Name))
		switch ext {
		case ".png", ".jpg", ".jpeg", ".webp":
			m := verifyImage(f, prov, kWM, expectedAuthor, seals)
			if m.Matched {
				rep.MatchedFiles++
			}
			rep.Results = append(rep.Results, m)
		case ".json":
			m := verifyJSON(f, canaryCodec, kCanary, expectedAuthor, seals)
			if m.Matched {
				rep.MatchedFiles++
			}
			rep.Results = append(rep.Results, m)
		}
	}
	return rep, nil
}

func verifyImage(f InputFile, prov watermark.Provider, kWM []byte, expectedAuthor uint32, seals []loadedSeal) FileMatch {
	m := FileMatch{Path: f.Name, Kind: "image", Mode: "dct_blind"}
	img, _, err := watermark.DecodeImage(bytes.NewReader(f.Data))
	if err != nil {
		return m
	}
	ext, err := prov.Extract(img, watermark.ExtractOptions{
		KeyWM:             kWM,
		ExpectedAuthorTag: expectedAuthor,
	})
	if err != nil || !ext.Matched {
		return m
	}
	p := ext.Payload
	m.Matched = true
	m.Confidence = ext.Confidence
	m.PhaseX = ext.PhaseX
	m.PhaseY = ext.PhaseY
	m.ECCFixed = ext.ECCFixed
	m.Payload = &p
	attachSealMetadata(&m, p, seals)
	return m
}

func verifyJSON(f InputFile, codec canary.Codec, kCanary []byte, expectedAuthor uint32, seals []loadedSeal) FileMatch {
	m := FileMatch{Path: f.Name, Kind: "json", Mode: string(canary.ModeLevel1Structured)}
	// Level 1: structured key-driven extraction.
	if ext1, err := codec.ExtractStructured(f.Data, kCanary); err == nil && ext1.Matched &&
		(expectedAuthor == 0 || ext1.Payload.AuthorTag == expectedAuthor) {
		p := ext1.Payload
		m.Matched = true
		m.Confidence = 1.0
		m.MatchedTails = ext1.MatchedTails
		m.TotalCandidates = ext1.TotalCandidates
		m.Payload = &p
		attachSealMetadata(&m, p, seals)
		return m
	}

	// Level 2: keyless binomial statistical match across loaded evidence.seal archives.
	bestPVal := 1.0
	for _, s := range seals {
		if len(s.payload.Canaries) == 0 {
			continue
		}
		ext2, err := codec.ExtractKeyless(f.Data, s.payload.Canaries)
		if err != nil {
			continue
		}
		if ext2.PValue < bestPVal {
			bestPVal = ext2.PValue
			m.Mode = string(canary.ModeLevel2Keyless)
			m.Matched = ext2.Matched
			m.MatchedTails = ext2.MatchedTails
			m.TotalCandidates = ext2.TotalCandidates
			m.PValue = ext2.PValue
			if ext2.Matched {
				m.Confidence = 1.0 - ext2.PValue
				m.BuildID = s.env.BuildID
				m.SealSHA256 = s.env.SealSHA256
				m.CreatedAt = s.env.CreatedAt
			}
		}
	}
	return m
}

func attachSealMetadata(m *FileMatch, p watermark.Payload, seals []loadedSeal) {
	for _, s := range seals {
		if s.payload.BuildTag != p.BuildTag {
			continue
		}
		m.BuildID = s.env.BuildID
		m.SealSHA256 = s.env.SealSHA256
		m.CreatedAt = s.env.CreatedAt
		for _, a := range s.payload.Assets {
			if a.AssetTag == p.AssetTag {
				m.OriginalAsset = a.RelPath
				m.OriginalSHA256 = a.OriginalSHA256
				return
			}
		}
	}
}

func loadSeals(projectDir, evidenceDir string, explicit []string, kSeal []byte) []loadedSeal {
	var paths []string
	if len(explicit) > 0 {
		paths = append(paths, explicit...)
	} else {
		dir := evidenceDir
		if dir == "" {
			dir = "evidence"
		}
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(projectDir, dir)
		}
		entries, err := os.ReadDir(dir)
		if err == nil {
			for _, e := range entries {
				if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".seal") {
					paths = append(paths, filepath.Join(dir, e.Name()))
				}
			}
		}
	}
	sort.Strings(paths)

	var out []loadedSeal
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var env evidence.Envelope
		if err := json.Unmarshal(b, &env); err != nil {
			continue
		}
		payload, err := env.Open(kSeal)
		if err != nil {
			continue
		}
		out = append(out, loadedSeal{env: env, payload: payload})
	}
	return out
}

var htmlReportTmpl = template.Must(template.New("report").Parse(`<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8"><title>GameSeal Forensic Evidence Report</title>
<style>
body{font-family:system-ui,-apple-system,sans-serif;max-width:960px;margin:2rem auto;padding:0 1.5rem;color:#0f172a;line-height:1.6}
h1{font-size:1.5rem;border-bottom:2px solid #0f172a;padding-bottom:.5rem}
.meta{display:grid;grid-template-columns:repeat(auto-fit,minmax(200px,1fr));gap:.75rem;background:#f8fafc;border:1px solid #e2e8f0;padding:1rem;border-radius:8px;margin:1rem 0}
table{width:100%;border-collapse:collapse;margin-top:1rem;font-size:.9rem}
th,td{border:1px solid #cbd5e1;padding:.55rem .7rem;text-align:left;vertical-align:top}
th{background:#f1f5f9}
.hit{color:#047857;font-weight:600}.miss{color:#64748b}
code{background:#f1f5f9;padding:.1rem .35rem;border-radius:4px;font-size:.85em;word-break:break-all}
</style></head><body>
<h1>GameSeal 维权取证报告 / Forensic Verification Report</h1>
<div class="meta">
  <div><strong>Project ID</strong><br><code>{{.ProjectID}}</code></div>
  <div><strong>Key Fingerprint</strong><br><code>{{.KeyFingerprint}}</code></div>
  <div><strong>Generated (UTC)</strong><br>{{.GeneratedAt}}</div>
  <div><strong>Matches</strong><br>{{.MatchedFiles}} / {{.TotalFiles}} files ({{.SealsLoaded}} seals loaded)</div>
</div>
<table><thead><tr><th>Suspect File</th><th>Type / Mode</th><th>Verdict</th><th>Evidence Details</th></tr></thead><tbody>
{{range .Results}}<tr>
  <td><code>{{.Path}}</code></td>
  <td>{{.Kind}} / {{.Mode}}</td>
  <td>{{if .Matched}}<span class="hit">MATCHED</span>{{else}}<span class="miss">NO HIT</span>{{end}}</td>
  <td>{{if .Matched}}
    {{if .Payload}}build_tag=<code>{{.Payload.BuildTag}}</code> asset_tag=<code>{{.Payload.AssetTag}}</code> author_tag=<code>{{printf "0x%05x" .Payload.AuthorTag}}</code><br>{{end}}
    {{if .PValue}}p-value=<code>{{printf "%.3e" .PValue}}</code> ({{.MatchedTails}}/{{.TotalCandidates}} tails)<br>{{end}}
    {{if .OriginalAsset}}original=<code>{{.OriginalAsset}}</code><br>{{end}}
    {{if .BuildID}}build_id=<code>{{.BuildID}}</code> ({{.CreatedAt}})<br>{{end}}
    {{if .SealSHA256}}seal_sha256=<code>{{.SealSHA256}}</code>{{end}}
  {{else}}—{{end}}</td>
</tr>{{end}}
</tbody></table></body></html>`))

// ExportHTML renders a standalone offline HTML forensic report (no raw keys).
func ExportHTML(rep Report) (string, error) {
	var buf bytes.Buffer
	if err := htmlReportTmpl.Execute(&buf, rep); err != nil {
		return "", err
	}
	return buf.String(), nil
}
