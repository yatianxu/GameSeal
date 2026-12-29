// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

// Package protect provides non-destructive asset scanning, before/after diff
// inspection (images & JSON), and standalone protected copy/ZIP export without
// touching the source game project.
package protect

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image/jpeg"
	"image/png"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/yatianxu/GameSeal/internal/config"
	"github.com/yatianxu/GameSeal/internal/core/assets"
	"github.com/yatianxu/GameSeal/internal/core/canary"
	"github.com/yatianxu/GameSeal/internal/core/crypto"
	"github.com/yatianxu/GameSeal/internal/core/evidence"
	"github.com/yatianxu/GameSeal/internal/core/watermark"
)

// ScannedAsset describes one discovered project asset and how GameSeal handles it.
type ScannedAsset struct {
	RelPath     string                `json:"rel_path"`
	Kind        string                `json:"kind"` // "image" | "json"
	SizeBytes   int64                 `json:"size_bytes"`
	Width       int                   `json:"width,omitempty"`
	Height      int                   `json:"height,omitempty"`
	FloatCount  int                   `json:"float_count,omitempty"`
	Action      string                `json:"action"` // "protect" | "skip_guarded" | "skip_no_floats"
	GuardReason watermark.GuardReason `json:"guard_reason,omitempty"`
}

// ScanReport summarizes every matched asset in a game project before processing.
type ScanReport struct {
	ProjectID         string         `json:"project_id"`
	Engine            string         `json:"engine"`
	ProtectableImages int            `json:"protectable_images"`
	GuardedImages     int            `json:"guarded_images"`
	CanaryJSONFiles   int            `json:"canary_json_files"`
	TotalBytes        int64          `json:"total_bytes"`
	Items             []ScannedAsset `json:"items"`
}

// JSONDiffEntry shows one mutated float value for side-by-side developer inspection.
type JSONDiffEntry struct {
	JSONPath       string  `json:"json_path"`
	Original       float64 `json:"original"`
	Watermarked    float64 `json:"watermarked"`
	RelErrorPct    float64 `json:"rel_error_pct"`
	ControlledTail string  `json:"controlled_tail"`
}

// JSONDiffResult returns before/after JSON, per-field float deltas, and a live
// simulated AI key-renaming attack check proving Level 2 p-value survival.
type JSONDiffResult struct {
	Filename        string          `json:"filename"`
	OriginalJSON    string          `json:"original_json"`
	ProtectedJSON   string          `json:"protected_json"`
	MutatedCount    int             `json:"mutated_count"`
	MaxRelErrorPct  float64         `json:"max_rel_error_pct"`
	Entries         []JSONDiffEntry `json:"entries"`
	SimulatedPValue float64         `json:"simulated_p_value"`
	Level2Matched   bool            `json:"level2_matched"`
}

// InputFile is an in-memory asset submitted for standalone protection & export.
type InputFile struct {
	RelPath string
	Data    []byte
}

// ProcessedItem records the outcome of protecting one asset into a copy/ZIP.
type ProcessedItem struct {
	RelPath         string                `json:"rel_path"`
	Kind            string                `json:"kind"`
	Status          string                `json:"status"` // "protected" | "skipped_guard" | "passthrough"
	GuardReason     watermark.GuardReason `json:"guard_reason,omitempty"`
	PSNR            float64               `json:"psnr,omitempty"`
	MutatedFloats   int                   `json:"mutated_floats,omitempty"`
	OriginalSHA256  string                `json:"original_sha256"`
	ProtectedSHA256 string                `json:"protected_sha256"`
	Provider        string                `json:"provider"`
}

// BatchResult summarizes a standalone non-destructive protection & export run.
type BatchResult struct {
	ProjectID       string          `json:"project_id"`
	BuildID         string          `json:"build_id"`
	BuildTag        uint16          `json:"build_tag"`
	SealFile        string          `json:"seal_file"`
	SealSHA256      string          `json:"seal_sha256"`
	ProtectedImages int             `json:"protected_images"`
	SkippedImages   int             `json:"skipped_images"`
	CanaryFiles     int             `json:"canary_files"`
	CanaryRecords   int             `json:"canary_records"`
	Items           []ProcessedItem `json:"items"`
}

// Options configures standalone non-destructive asset protection.
type Options struct {
	ProjectDir     string
	BuildID        string
	MinPSNR        float64
	Strength       float64
	IncludeHeatmap bool
	Provider       watermark.Provider
}

// ScanProject inspects all config-matched assets inside projectDir without
// writing a single byte, reporting which assets will be watermarked/canaried
// and which will be safely protected by the 4-layer texture guard.
func ScanProject(projectDir string) (ScanReport, error) {
	cfg, err := config.Load(projectDir)
	if err != nil {
		return ScanReport{}, err
	}
	matcher, err := assets.NewMatcher(cfg.Assets.Include, cfg.Assets.Exclude)
	if err != nil {
		return ScanReport{}, err
	}

	evDirSlash := filepath.ToSlash(filepath.Clean(cfg.Evidence.OutputDir))
	if evDirSlash == "" || evDirSlash == "." {
		evDirSlash = "evidence"
	}

	rep := ScanReport{
		ProjectID: cfg.ProjectID,
		Engine:    cfg.Engine,
		Items:     []ScannedAsset{},
	}

	var relPaths []string
	err = filepath.WalkDir(projectDir, func(p string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return nil //nolint:nilerr // skip unreadable paths
		}
		rel, _ := filepath.Rel(projectDir, p)
		relSlash := filepath.ToSlash(rel)
		if d.IsDir() {
			if relSlash == "." {
				return nil
			}
			base := d.Name()
			if base == ".git" || base == config.StagingDir || base == "node_modules" || relSlash == evDirSlash {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if matcher.Match(relSlash) {
			relPaths = append(relPaths, relSlash)
		}
		return nil
	})
	if err != nil {
		return ScanReport{}, err
	}
	sort.Strings(relPaths)

	for _, rel := range relPaths {
		abs := filepath.Join(projectDir, filepath.FromSlash(rel))
		info, serr := os.Stat(abs)
		if serr != nil {
			continue
		}
		ext := strings.ToLower(filepath.Ext(rel))
		item := ScannedAsset{RelPath: rel, SizeBytes: info.Size()}
		rep.TotalBytes += info.Size()

		switch ext {
		case ".png", ".jpg", ".jpeg", ".webp":
			item.Kind = "image"
			raw, rerr := os.ReadFile(abs)
			if rerr != nil {
				continue
			}
			img, _, derr := watermark.DecodeImage(bytes.NewReader(raw))
			if derr != nil {
				item.Action = "skip_guarded"
				continue
			}
			item.Width = img.Bounds().Dx()
			item.Height = img.Bounds().Dy()
			reason := watermark.CheckTextureGuard(img, rel)
			if reason != watermark.GuardNone {
				item.Action = "skip_guarded"
				item.GuardReason = reason
				rep.GuardedImages++
			} else {
				item.Action = "protect"
				rep.ProtectableImages++
			}
			rep.Items = append(rep.Items, item)

		case ".json":
			item.Kind = "json"
			raw, rerr := os.ReadFile(abs)
			if rerr != nil {
				continue
			}
			fc := countJSONFloats(raw)
			item.FloatCount = fc
			if fc > 0 {
				item.Action = "protect"
				rep.CanaryJSONFiles++
			} else {
				item.Action = "skip_no_floats"
			}
			rep.Items = append(rep.Items, item)
		}
	}
	return rep, nil
}

// PreviewJSONDiff injects JSON float canaries in memory and returns per-field
// numeric deltas plus a simulated AI key-renaming Level 2 verification result.
func PreviewJSONDiff(filename string, rawJSON []byte, kCanary []byte, payload watermark.Payload, zeroWidth bool) (JSONDiffResult, error) {
	codec := canary.NewCodec()
	inj, err := codec.Inject(rawJSON, canary.Options{
		KeyCanary: kCanary,
		Payload:   payload,
		FloatTail: true,
		ZeroWidth: zeroWidth,
	})
	if err != nil {
		return JSONDiffResult{}, err
	}

	entries := make([]JSONDiffEntry, 0, len(inj.Records))
	maxRel := 0.0
	for _, r := range inj.Records {
		relPct := 0.0
		if r.Original != 0 {
			relPct = math.Abs(r.Watermarked-r.Original) / math.Abs(r.Original) * 100.0
		}
		if relPct > maxRel {
			maxRel = relPct
		}
		entries = append(entries, JSONDiffEntry{
			JSONPath:       r.JSONPath,
			Original:       r.Original,
			Watermarked:    r.Watermarked,
			RelErrorPct:    relPct,
			ControlledTail: r.ControlledTail,
		})
	}

	// Simulate AI key-renaming by extracting keyless Level 2 p-value directly.
	l2, _ := codec.ExtractKeyless(inj.Data, inj.Records)

	return JSONDiffResult{
		Filename:        filename,
		OriginalJSON:    string(rawJSON),
		ProtectedJSON:   string(inj.Data),
		MutatedCount:    len(entries),
		MaxRelErrorPct:  maxRel,
		Entries:         entries,
		SimulatedPValue: l2.PValue,
		Level2Matched:   l2.Matched,
	}, nil
}

// ProtectFilesToZip processes files in memory (never mutating sources) and
// packages all protected assets, evidence_<build_id>.seal, optional 20x
// heatmaps, and a manifest-summary.json into a downloadable ZIP archive.
func ProtectFilesToZip(files []InputFile, opts Options) ([]byte, BatchResult, error) {
	outputs, sealBytes, res, err := protectInMemory(files, opts)
	if err != nil {
		return nil, BatchResult{}, err
	}

	var zbuf bytes.Buffer
	zw := zip.NewWriter(&zbuf)
	for _, f := range outputs {
		w, err := zw.Create(f.RelPath)
		if err != nil {
			_ = zw.Close()
			return nil, BatchResult{}, err
		}
		if _, err := w.Write(f.Data); err != nil {
			_ = zw.Close()
			return nil, BatchResult{}, err
		}
	}
	// Write evidence_<build_id>.seal inside archive.
	sw, err := zw.Create(res.SealFile)
	if err != nil {
		_ = zw.Close()
		return nil, BatchResult{}, err
	}
	if _, err := sw.Write(sealBytes); err != nil {
		_ = zw.Close()
		return nil, BatchResult{}, err
	}
	// Write human-readable manifest-summary.json.
	summaryBytes, _ := json.MarshalIndent(res, "", "  ")
	mw, err := zw.Create("manifest-summary.json")
	if err != nil {
		_ = zw.Close()
		return nil, BatchResult{}, err
	}
	if _, err := mw.Write(append(summaryBytes, '\n')); err != nil {
		_ = zw.Close()
		return nil, BatchResult{}, err
	}

	if err := zw.Close(); err != nil {
		return nil, BatchResult{}, err
	}
	return zbuf.Bytes(), res, nil
}

// ProtectPath reads a single file or directory and writes protected copies
// (plus evidence_<build_id>.seal) to outTarget (a .zip file or directory)
// without modifying the source path.
func ProtectPath(srcPath, outTarget string, opts Options) (BatchResult, error) {
	info, err := os.Stat(srcPath)
	if err != nil {
		return BatchResult{}, err
	}
	var inputs []InputFile
	if !info.IsDir() {
		b, rerr := os.ReadFile(srcPath)
		if rerr != nil {
			return BatchResult{}, rerr
		}
		inputs = append(inputs, InputFile{RelPath: filepath.Base(srcPath), Data: b})
	} else {
		err = filepath.WalkDir(srcPath, func(p string, d fs.DirEntry, werr error) error {
			if werr != nil {
				return nil //nolint:nilerr // skip unreadable paths
			}
			if d.IsDir() {
				if d.Name() == ".git" || d.Name() == config.StagingDir || d.Name() == "node_modules" {
					return filepath.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(d.Name()))
			switch ext {
			case ".png", ".jpg", ".jpeg", ".webp", ".json":
				b, rerr := os.ReadFile(p) //nolint:gosec // G122: d.Type().IsRegular() excludes symlinks
				if rerr != nil {
					return nil
				}
				rel, _ := filepath.Rel(srcPath, p)
				inputs = append(inputs, InputFile{RelPath: filepath.ToSlash(rel), Data: b})
			}
			return nil
		})
		if err != nil {
			return BatchResult{}, err
		}
		sort.Slice(inputs, func(i, j int) bool { return inputs[i].RelPath < inputs[j].RelPath })
	}

	if strings.HasSuffix(strings.ToLower(outTarget), ".zip") {
		zipBytes, res, err := ProtectFilesToZip(inputs, opts)
		if err != nil {
			return BatchResult{}, err
		}
		if err := os.MkdirAll(filepath.Dir(outTarget), 0o750); err != nil {
			return BatchResult{}, err
		}
		//nolint:gosec // G306: exported protected asset bundle zip holds no private key.
		if err := os.WriteFile(outTarget, zipBytes, 0o644); err != nil {
			return BatchResult{}, err
		}
		return res, nil
	}

	outputs, sealBytes, res, err := protectInMemory(inputs, opts)
	if err != nil {
		return BatchResult{}, err
	}
	if err := os.MkdirAll(outTarget, 0o750); err != nil {
		return BatchResult{}, err
	}
	for _, f := range outputs {
		dst := filepath.Join(outTarget, filepath.FromSlash(f.RelPath))
		if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
			return BatchResult{}, err
		}
		//nolint:gosec // G306: exported game asset copy holds no private key.
		if err := os.WriteFile(dst, f.Data, 0o644); err != nil {
			return BatchResult{}, err
		}
	}
	sealDst := filepath.Join(outTarget, res.SealFile)
	if err := os.WriteFile(sealDst, sealBytes, 0o600); err != nil {
		return BatchResult{}, err
	}
	return res, nil
}

func protectInMemory(files []InputFile, opts Options) ([]InputFile, []byte, BatchResult, error) {
	projectID := "gameseal-standalone"
	minPSNR := opts.MinPSNR
	zeroWidth := false
	if opts.ProjectDir != "" {
		if cfg, err := config.Load(opts.ProjectDir); err == nil {
			projectID = cfg.ProjectID
			if minPSNR <= 0 {
				minPSNR = cfg.Watermark.MinPSNR
			}
			zeroWidth = cfg.Canary.ZeroWidth
		}
	}
	if minPSNR <= 0 {
		minPSNR = 38.0
	}

	var mk crypto.MasterKey
	var err error
	if opts.ProjectDir != "" {
		mk, err = config.LoadKey(opts.ProjectDir)
	}
	if err != nil || opts.ProjectDir == "" {
		mk, err = crypto.GenerateKey(nil)
		if err != nil {
			return nil, nil, BatchResult{}, err
		}
	}

	kWM, _ := mk.Derive(projectID, crypto.PurposeWatermark)
	kCanary, _ := mk.Derive(projectID, crypto.PurposeCanary)
	kTag, _ := mk.Derive(projectID, crypto.PurposeTag)
	kSeal, _ := mk.Derive(projectID, crypto.PurposeSeal)

	now := time.Now().UTC()
	buildID := opts.BuildID
	if buildID == "" {
		var rnd [3]byte
		_, _ = rand.Read(rnd[:])
		buildID = fmt.Sprintf("export-%s-%s", now.Format("20060102-150405"), hex.EncodeToString(rnd[:]))
	}
	h := sha256.Sum256([]byte(buildID))
	buildTag := binary.BigEndian.Uint16(h[:2])
	if buildTag == 0 {
		buildTag = 1
	}

	prov := opts.Provider
	if prov == nil {
		prov = watermark.NewBuiltinProvider()
	}
	canaryCodec := canary.NewCodec()
	authorTag := watermark.ComputeAuthorTag(kTag, projectID)

	res := BatchResult{
		ProjectID: projectID,
		BuildID:   buildID,
		BuildTag:  buildTag,
		SealFile:  fmt.Sprintf("evidence_%s.seal", buildID),
		Items:     make([]ProcessedItem, 0, len(files)),
	}

	var outFiles []InputFile
	var assetRecords []evidence.AssetRecord
	var canaryRecords []canary.FloatRecord

	for idx, f := range files {
		cleanRel := strings.TrimPrefix(filepath.ToSlash(filepath.Clean(f.RelPath)), "./")
		origHash := sha256Hex(f.Data)
		ext := strings.ToLower(filepath.Ext(cleanRel))
		assetTag := uint16((idx % 65535) + 1) //nolint:gosec // bounded to [1, 65535]
		payload := watermark.Payload{
			Version:   watermark.PayloadVersionV1,
			AuthorTag: authorTag,
			BuildTag:  buildTag,
			AssetTag:  assetTag,
		}

		switch ext {
		case ".png", ".jpg", ".jpeg", ".webp":
			img, format, derr := watermark.DecodeImage(bytes.NewReader(f.Data))
			if derr != nil {
				outFiles = append(outFiles, InputFile{RelPath: cleanRel, Data: f.Data})
				res.Items = append(res.Items, ProcessedItem{
					RelPath: cleanRel, Kind: "image", Status: "passthrough",
					OriginalSHA256: origHash, ProtectedSHA256: origHash, Provider: prov.Name(),
				})
				res.SkippedImages++
				continue
			}
			emb, eerr := prov.Embed(img, cleanRel, watermark.EmbedOptions{
				KeyWM:    kWM,
				Payload:  payload,
				MinPSNR:  minPSNR,
				Strength: opts.Strength,
			})
			if eerr != nil || emb.Skipped || emb.Image == nil {
				outFiles = append(outFiles, InputFile{RelPath: cleanRel, Data: f.Data})
				res.Items = append(res.Items, ProcessedItem{
					RelPath: cleanRel, Kind: "image", Status: "skipped_guard", GuardReason: emb.GuardReason,
					OriginalSHA256: origHash, ProtectedSHA256: origHash, Provider: prov.Name(),
				})
				res.SkippedImages++
				continue
			}
			var buf bytes.Buffer
			if format == "jpeg" || ext == ".jpg" || ext == ".jpeg" {
				if err := jpeg.Encode(&buf, emb.Image, &jpeg.Options{Quality: 95}); err != nil {
					return nil, nil, BatchResult{}, err
				}
			} else {
				if err := png.Encode(&buf, emb.Image); err != nil {
					return nil, nil, BatchResult{}, err
				}
			}
			protBytes := buf.Bytes()
			protHash := sha256Hex(protBytes)
			outFiles = append(outFiles, InputFile{RelPath: cleanRel, Data: protBytes})

			if opts.IncludeHeatmap {
				var hbuf bytes.Buffer
				_ = png.Encode(&hbuf, watermark.DiffHeatmap(img, emb.Image, 20.0))
				outFiles = append(outFiles, InputFile{
					RelPath: "heatmaps/" + strings.TrimSuffix(cleanRel, ext) + "_heatmap20x.png",
					Data:    hbuf.Bytes(),
				})
			}

			assetRecords = append(assetRecords, evidence.AssetRecord{
				RelPath: cleanRel, AssetTag: assetTag, OriginalSHA256: origHash,
				ProtectedSHA256: protHash, PSNR: emb.PSNR, Provider: prov.Name(),
			})
			res.Items = append(res.Items, ProcessedItem{
				RelPath: cleanRel, Kind: "image", Status: "protected",
				PSNR: math.Round(emb.PSNR*100) / 100, OriginalSHA256: origHash,
				ProtectedSHA256: protHash, Provider: prov.Name(),
			})
			res.ProtectedImages++

		case ".json":
			inj, cerr := canaryCodec.Inject(f.Data, canary.Options{
				KeyCanary: kCanary,
				Payload:   payload,
				FloatTail: true,
				ZeroWidth: zeroWidth,
			})
			if cerr != nil || (len(inj.Records) == 0 && !zeroWidth) {
				outFiles = append(outFiles, InputFile{RelPath: cleanRel, Data: f.Data})
				res.Items = append(res.Items, ProcessedItem{
					RelPath: cleanRel, Kind: "json", Status: "passthrough",
					OriginalSHA256: origHash, ProtectedSHA256: origHash, Provider: "builtin-canary",
				})
				continue
			}
			protHash := sha256Hex(inj.Data)
			outFiles = append(outFiles, InputFile{RelPath: cleanRel, Data: inj.Data})
			assetRecords = append(assetRecords, evidence.AssetRecord{
				RelPath: cleanRel, AssetTag: assetTag, OriginalSHA256: origHash,
				ProtectedSHA256: protHash, Provider: "builtin-canary",
			})
			canaryRecords = append(canaryRecords, inj.Records...)
			res.Items = append(res.Items, ProcessedItem{
				RelPath: cleanRel, Kind: "json", Status: "protected",
				MutatedFloats: len(inj.Records), OriginalSHA256: origHash,
				ProtectedSHA256: protHash, Provider: "builtin-canary",
			})
			res.CanaryFiles++
			res.CanaryRecords += len(inj.Records)

		default:
			outFiles = append(outFiles, InputFile{RelPath: cleanRel, Data: f.Data})
			res.Items = append(res.Items, ProcessedItem{
				RelPath: cleanRel, Kind: "other", Status: "passthrough",
				OriginalSHA256: origHash, ProtectedSHA256: origHash,
			})
		}
	}

	sealEnv, err := evidence.Seal(kSeal, projectID, buildID, now, evidence.Payload{
		KeyFingerprint: mk.Fingerprint(),
		BuildTag:       buildTag,
		Assets:         assetRecords,
		Canaries:       canaryRecords,
	}, nil)
	if err != nil {
		return nil, nil, BatchResult{}, err
	}
	sealBytes, err := json.MarshalIndent(sealEnv, "", "  ")
	if err != nil {
		return nil, nil, BatchResult{}, err
	}
	res.SealSHA256 = sealEnv.SealSHA256
	return outFiles, append(sealBytes, '\n'), res, nil
}

func countJSONFloats(raw []byte) int {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return 0
	}
	count := 0
	var walk func(any)
	walk = func(cur any) {
		switch x := cur.(type) {
		case map[string]any:
			for _, val := range x {
				walk(val)
			}
		case []any:
			for _, val := range x {
				walk(val)
			}
		case json.Number:
			s := x.String()
			if strings.Contains(s, ".") && !strings.ContainsAny(s, "eE") {
				count++
			}
		}
	}
	walk(v)
	return count
}

func sha256Hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}
