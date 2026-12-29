// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package staging

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image/jpeg"
	"image/png"
	"io/fs"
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
	"github.com/yatianxu/GameSeal/internal/exitcode"
)

// ManifestEntry tracks one mutated file inside .gameseal-staging/manifest.json.
type ManifestEntry struct {
	RelPath         string `json:"rel_path"`
	OriginalSHA256  string `json:"original_sha256"`
	ProtectedSHA256 string `json:"protected_sha256"`
}

// Manifest is persisted under .gameseal-staging/manifest.json.
type Manifest struct {
	BuildID   string          `json:"build_id"`
	ProjectID string          `json:"project_id"`
	CreatedAt time.Time       `json:"created_at"`
	Entries   []ManifestEntry `json:"entries"`
}

// ApplyOptions configures WAL staging injection.
type ApplyOptions struct {
	BuildID     string
	BuildTag    uint16
	GitCommit   string
	EvidenceDir string
	Provider    watermark.Provider
}

// ApplyResult summarizes a completed `stage apply` run.
type ApplyResult struct {
	BuildID         string   `json:"build_id"`
	BuildTag        uint16   `json:"build_tag"`
	EvidencePath    string   `json:"evidence_path"`
	SealSHA256      string   `json:"seal_sha256"`
	ProtectedImages int      `json:"protected_images"`
	SkippedImages   int      `json:"skipped_images"`
	CanaryFiles     int      `json:"canary_files"`
	CanaryRecords   int      `json:"canary_records"`
	Warnings        []string `json:"warnings,omitempty"`
}

// RestoredFileProof proves that a restored file matches its pre-stage SHA-256 byte-for-byte.
type RestoredFileProof struct {
	RelPath        string `json:"rel_path"`
	OriginalSHA256 string `json:"original_sha256"`
	RestoredSHA256 string `json:"restored_sha256"`
	ByteExact      bool   `json:"byte_exact"`
}

// RestoreResult summarizes a `stage restore` run.
type RestoreResult struct {
	WasDirty      bool                `json:"was_dirty"`
	Restored      int                 `json:"restored"`
	Unchanged     int                 `json:"unchanged"`
	Conflicts     []string            `json:"conflicts"`
	VerifiedFiles []RestoredFileProof `json:"verified_files,omitempty"`
}

// Apply runs the default WAL staging pipeline.
func Apply(project string) error {
	_, err := ApplyWithOptions(project, ApplyOptions{})
	return err
}

// Restore idempotently restores the source tree without overwriting manual edits.
func Restore(project string) error {
	res, err := RestoreWithOptions(project, false)
	if err != nil {
		return err
	}
	if len(res.Conflicts) > 0 {
		return exitcode.New(exitcode.StagingLocked, fmt.Errorf("restore stopped due to %d modified file conflict(s): %s", len(res.Conflicts), strings.Join(res.Conflicts, ", ")))
	}
	return nil
}

// ApplyWithOptions executes the full WAL transaction (PRD §6):
//
//	CLEAN -> PREPARING (O_EXCL lock + backups) -> APPLYING (atomic replace) -> APPLIED + evidence.seal.
func ApplyWithOptions(project string, opts ApplyOptions) (ApplyResult, error) {
	cfg, err := config.Load(project)
	if err != nil {
		return ApplyResult{}, err
	}
	mk, err := config.LoadKey(project)
	if err != nil {
		return ApplyResult{}, err
	}
	matcher, err := assets.NewMatcher(cfg.Assets.Include, cfg.Assets.Exclude)
	if err != nil {
		return ApplyResult{}, exitcode.New(exitcode.Usage, err)
	}

	kWM, err := mk.Derive(cfg.ProjectID, crypto.PurposeWatermark)
	if err != nil {
		return ApplyResult{}, err
	}
	kCanary, err := mk.Derive(cfg.ProjectID, crypto.PurposeCanary)
	if err != nil {
		return ApplyResult{}, err
	}
	kTag, err := mk.Derive(cfg.ProjectID, crypto.PurposeTag)
	if err != nil {
		return ApplyResult{}, err
	}
	kSeal, err := mk.Derive(cfg.ProjectID, crypto.PurposeSeal)
	if err != nil {
		return ApplyResult{}, err
	}

	now := time.Now().UTC()
	buildID := opts.BuildID
	if buildID == "" {
		var rnd [3]byte
		_, _ = rand.Read(rnd[:])
		buildID = fmt.Sprintf("%s-%s", now.Format("20060102-150405"), hex.EncodeToString(rnd[:]))
	}
	buildTag := opts.BuildTag
	if buildTag == 0 {
		h := sha256.Sum256([]byte(buildID))
		buildTag = binary.BigEndian.Uint16(h[:2])
		if buildTag == 0 {
			buildTag = 1
		}
	}

	stagingDir := Dir(project)
	backupsDir := filepath.Join(stagingDir, "backups")
	if err := os.MkdirAll(backupsDir, 0o700); err != nil {
		return ApplyResult{}, err
	}

	lock := Lock{
		State:     StatePreparing,
		BuildID:   buildID,
		PID:       os.Getpid(),
		CreatedAt: now,
	}
	lockPath := filepath.Join(stagingDir, "lock.json")
	if err := createLockExclusive(lockPath, lock); err != nil {
		return ApplyResult{}, err
	}

	// Collect candidate assets deterministically.
	evDir := opts.EvidenceDir
	if evDir == "" {
		evDir = cfg.Evidence.OutputDir
	}
	if evDir == "" {
		evDir = "evidence"
	}
	evDirSlash := filepath.ToSlash(filepath.Clean(evDir))

	var relPaths []string
	err = filepath.WalkDir(project, func(p string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		rel, _ := filepath.Rel(project, p)
		relSlash := filepath.ToSlash(rel)
		if d.IsDir() {
			if relSlash == "." {
				return nil
			}
			base := d.Name()
			if base == ".git" || base == config.StagingDir || relSlash == evDirSlash {
				return filepath.SkipDir
			}
			return nil
		}
		if matcher.Match(relSlash) {
			relPaths = append(relPaths, relSlash)
		}
		return nil
	})
	if err != nil {
		return ApplyResult{}, err
	}
	sort.Strings(relPaths)

	// Step 1 (PREPARING): Back up all matched files BEFORE modifying anything.
	manifest := Manifest{
		BuildID:   buildID,
		ProjectID: cfg.ProjectID,
		CreatedAt: now,
		Entries:   make([]ManifestEntry, 0, len(relPaths)),
	}
	originals := make(map[string][]byte, len(relPaths))
	origHashes := make(map[string]string, len(relPaths))

	for _, rel := range relPaths {
		abs := filepath.Join(project, filepath.FromSlash(rel))
		raw, rerr := os.ReadFile(abs)
		if rerr != nil {
			return ApplyResult{}, rerr
		}
		sum := sha256Hex(raw)
		backupPath := filepath.Join(backupsDir, sum)
		if _, serr := os.Stat(backupPath); errors.Is(serr, os.ErrNotExist) { //nolint:gosec // G703: sum is a 64-char hex SHA-256 digest inside .gameseal-staging/backups.
			if werr := writeAtomic(backupPath, raw, 0o600); werr != nil {
				return ApplyResult{}, werr
			}
		}
		originals[rel] = raw
		origHashes[rel] = sum
	}
	if err := writeJSONAtomic(filepath.Join(stagingDir, "manifest.json"), manifest); err != nil {
		return ApplyResult{}, err
	}

	// Step 2 (APPLYING): Inject watermarks & canaries and atomically replace.
	lock.State = StateApplying
	if err := writeJSONAtomic(lockPath, lock); err != nil {
		return ApplyResult{}, err
	}

	prov := opts.Provider
	if prov == nil {
		prov = watermark.NewBuiltinProvider()
	}
	canaryCodec := canary.NewCodec()
	authorTag := watermark.ComputeAuthorTag(kTag, cfg.ProjectID)

	res := ApplyResult{
		BuildID:  buildID,
		BuildTag: buildTag,
	}
	var assetRecords []evidence.AssetRecord
	var canaryRecords []canary.FloatRecord

	for idx, rel := range relPaths {
		abs := filepath.Join(project, filepath.FromSlash(rel))
		raw := originals[rel]
		origHash := origHashes[rel]
		ext := strings.ToLower(filepath.Ext(rel))
		assetTag := uint16((idx % 65535) + 1) //nolint:gosec // bounded to [1, 65535]
		payload := watermark.Payload{
			Version:   watermark.PayloadVersionV1,
			AuthorTag: authorTag,
			BuildTag:  buildTag,
			AssetTag:  assetTag,
		}

		switch ext {
		case ".png", ".jpg", ".jpeg", ".webp":
			if !cfg.Watermark.Enabled {
				continue
			}
			img, format, derr := watermark.DecodeImage(bytes.NewReader(raw))
			if derr != nil {
				res.Warnings = append(res.Warnings, fmt.Sprintf("skip unreadable image %s: %v", rel, derr))
				res.SkippedImages++
				continue
			}
			emb, eerr := prov.Embed(img, rel, watermark.EmbedOptions{
				KeyWM:   kWM,
				Payload: payload,
				MinPSNR: cfg.Watermark.MinPSNR,
			})
			if eerr != nil {
				res.Warnings = append(res.Warnings, fmt.Sprintf("watermark failed on %s: %v", rel, eerr))
				res.SkippedImages++
				continue
			}
			if emb.Skipped {
				res.SkippedImages++
				continue
			}
			var buf bytes.Buffer
			if format == "jpeg" || ext == ".jpg" || ext == ".jpeg" {
				if err := jpeg.Encode(&buf, emb.Image, &jpeg.Options{Quality: 95}); err != nil {
					return ApplyResult{}, err
				}
			} else {
				if err := png.Encode(&buf, emb.Image); err != nil {
					return ApplyResult{}, err
				}
			}
			protectedBytes := buf.Bytes()
			protHash := sha256Hex(protectedBytes)
			mode := fileModeOrDefault(abs, 0o644)
			if err := writeAtomic(abs, protectedBytes, mode); err != nil {
				return ApplyResult{}, err
			}
			manifest.Entries = append(manifest.Entries, ManifestEntry{
				RelPath:         rel,
				OriginalSHA256:  origHash,
				ProtectedSHA256: protHash,
			})
			assetRecords = append(assetRecords, evidence.AssetRecord{
				RelPath:         rel,
				AssetTag:        assetTag,
				OriginalSHA256:  origHash,
				ProtectedSHA256: protHash,
				PSNR:            emb.PSNR,
				Provider:        prov.Name(),
			})
			res.ProtectedImages++

		case ".json":
			if !cfg.Canary.FloatTail && !cfg.Canary.ZeroWidth {
				continue
			}
			inj, cerr := canaryCodec.Inject(raw, canary.Options{
				KeyCanary: kCanary,
				Payload:   payload,
				FloatTail: cfg.Canary.FloatTail,
				ZeroWidth: cfg.Canary.ZeroWidth,
			})
			if cerr != nil {
				res.Warnings = append(res.Warnings, fmt.Sprintf("skip JSON canary on %s: %v", rel, cerr))
				continue
			}
			if len(inj.Records) == 0 && !cfg.Canary.ZeroWidth {
				continue
			}
			protHash := sha256Hex(inj.Data)
			mode := fileModeOrDefault(abs, 0o644)
			if err := writeAtomic(abs, inj.Data, mode); err != nil {
				return ApplyResult{}, err
			}
			manifest.Entries = append(manifest.Entries, ManifestEntry{
				RelPath:         rel,
				OriginalSHA256:  origHash,
				ProtectedSHA256: protHash,
			})
			assetRecords = append(assetRecords, evidence.AssetRecord{
				RelPath:         rel,
				AssetTag:        assetTag,
				OriginalSHA256:  origHash,
				ProtectedSHA256: protHash,
				Provider:        "builtin-canary",
			})
			canaryRecords = append(canaryRecords, inj.Records...)
			res.CanaryFiles++
			res.CanaryRecords += len(inj.Records)
		}
	}

	// Step 3 (APPLIED): Persist final manifest, transition state, and seal evidence.
	if err := writeJSONAtomic(filepath.Join(stagingDir, "manifest.json"), manifest); err != nil {
		return ApplyResult{}, err
	}
	lock.State = StateApplied
	if err := writeJSONAtomic(lockPath, lock); err != nil {
		return ApplyResult{}, err
	}

	evPayload := evidence.Payload{
		GitCommit:      opts.GitCommit,
		KeyFingerprint: mk.Fingerprint(),
		BuildTag:       buildTag,
		Assets:         assetRecords,
		Canaries:       canaryRecords,
	}
	sealEnv, err := evidence.Seal(kSeal, cfg.ProjectID, buildID, now, evPayload, nil)
	if err != nil {
		return ApplyResult{}, err
	}

	if cfg.Evidence.RFC3161TSAURL != "" {
		digest, derr := sealEnv.DigestBytes()
		if derr == nil {
			tsr, terr := evidence.FetchRFC3161Token(context.Background(), cfg.Evidence.RFC3161TSAURL, digest)
			if terr != nil {
				res.Warnings = append(res.Warnings, fmt.Sprintf("RFC 3161 TSA skipped: %v", terr))
			} else {
				sealEnv.RFC3161TSRB64 = base64.StdEncoding.EncodeToString(tsr)
			}
		}
	}

	outDirAbs := evDir
	if !filepath.IsAbs(outDirAbs) {
		outDirAbs = filepath.Join(project, evDir)
	}
	if err := os.MkdirAll(outDirAbs, 0o750); err != nil {
		return ApplyResult{}, err
	}
	sealPath := filepath.Join(outDirAbs, fmt.Sprintf("evidence_%s.seal", buildID))
	if err := writeJSONAtomic(sealPath, sealEnv); err != nil {
		return ApplyResult{}, err
	}

	res.EvidencePath = sealPath
	res.SealSHA256 = sealEnv.SealSHA256
	return res, nil
}

// RestoreWithOptions executes the idempotent WAL rollback (PRD §6).
// If a workspace file was manually modified after `stage apply` (its hash
// matches neither original nor protected), it is preserved and reported in
// Conflicts unless force=true.
func RestoreWithOptions(project string, force bool) (RestoreResult, error) {
	stagingDir := Dir(project)
	lockPath := filepath.Join(stagingDir, "lock.json")

	b, err := os.ReadFile(lockPath)
	if errors.Is(err, os.ErrNotExist) {
		return RestoreResult{WasDirty: false, Conflicts: []string{}}, nil
	}
	if err != nil {
		return RestoreResult{}, err
	}

	var lock Lock
	_ = json.Unmarshal(b, &lock)
	lock.State = StateRestoring
	if err := writeJSONAtomic(lockPath, lock); err != nil {
		return RestoreResult{}, err
	}

	res := RestoreResult{WasDirty: true, Conflicts: []string{}}
	manifestPath := filepath.Join(stagingDir, "manifest.json")
	mb, merr := os.ReadFile(manifestPath)
	if merr != nil {
		if errors.Is(merr, os.ErrNotExist) {
			// Crashed during early PREPARING before any file was mutated.
			return res, os.RemoveAll(stagingDir)
		}
		return res, merr
	}

	var manifest Manifest
	if err := json.Unmarshal(mb, &manifest); err != nil {
		return res, fmt.Errorf("corrupt manifest.json: %w", err)
	}

	backupsDir := filepath.Join(stagingDir, "backups")
	for _, entry := range manifest.Entries {
		abs := filepath.Join(project, filepath.FromSlash(entry.RelPath))
		curBytes, rerr := os.ReadFile(abs)
		if rerr == nil {
			curHash := sha256Hex(curBytes)
			if curHash == entry.OriginalSHA256 {
				res.Unchanged++
				res.VerifiedFiles = append(res.VerifiedFiles, RestoredFileProof{
					RelPath:        entry.RelPath,
					OriginalSHA256: entry.OriginalSHA256,
					RestoredSHA256: curHash,
					ByteExact:      true,
				})
				continue
			}
			if curHash != entry.ProtectedSHA256 && !force {
				res.Conflicts = append(res.Conflicts, entry.RelPath)
				continue
			}
		} else if !errors.Is(rerr, os.ErrNotExist) {
			return res, rerr
		}

		origBytes, berr := os.ReadFile(filepath.Join(backupsDir, entry.OriginalSHA256))
		if berr != nil {
			return res, fmt.Errorf("missing backup for %s: %w", entry.RelPath, berr)
		}
		mode := fileModeOrDefault(abs, 0o644)
		if err := writeAtomic(abs, origBytes, mode); err != nil {
			return res, err
		}
		restoredHash := sha256Hex(origBytes)
		res.VerifiedFiles = append(res.VerifiedFiles, RestoredFileProof{
			RelPath:        entry.RelPath,
			OriginalSHA256: entry.OriginalSHA256,
			RestoredSHA256: restoredHash,
			ByteExact:      restoredHash == entry.OriginalSHA256,
		})
		res.Restored++
	}

	if len(res.Conflicts) == 0 {
		if err := os.RemoveAll(stagingDir); err != nil {
			return res, err
		}
	}
	return res, nil
}

func createLockExclusive(path string, lock Lock) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return exitcode.New(exitcode.StagingLocked, errors.New("staging lock already exists (run `gameseal stage restore` first)"))
		}
		return err
	}
	data, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return err
	}
	_, werr := f.Write(append(data, '\n'))
	serr := f.Sync()
	cerr := f.Close()
	if werr != nil {
		return werr
	}
	if serr != nil {
		return serr
	}
	return cerr
}

func writeJSONAtomic(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(path, append(b, '\n'), 0o600)
}

// writeAtomic writes to a same-directory temp file, fsyncs, and atomically
// renames with retry backoff (handling transient Windows file-lock contention).
func writeAtomic(target string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(target)
	tmp, err := os.CreateTemp(dir, ".gameseal-tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName) //nolint:gosec // G703: tmpName was created by os.CreateTemp in the same directory.
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	_ = os.Chmod(tmpName, perm) //nolint:gosec // G703: tmpName was created by os.CreateTemp.

	var renameErr error
	for attempt := range 6 {
		if renameErr = os.Rename(tmpName, target); renameErr == nil { //nolint:gosec // G703: atomic replacement of validated project asset path.
			cleanup = false
			return nil
		}
		time.Sleep(time.Duration(20*(attempt+1)) * time.Millisecond)
	}
	return fmt.Errorf("atomic rename %s: %w", target, renameErr)
}

func sha256Hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func fileModeOrDefault(path string, fallback os.FileMode) os.FileMode {
	if st, err := os.Stat(path); err == nil {
		return st.Mode().Perm()
	}
	return fallback
}
