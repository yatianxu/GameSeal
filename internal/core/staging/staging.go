// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

// Package staging implements the zero-pollution WAL transaction
// (Stage → Build → Restore, PRD §6).
//
// Layout under <project>/.gameseal-staging/:
//
//	lock.json      created atomically with O_EXCL
//	manifest.json  per-file original hash / watermarked hash
//	backups/       originals keyed by content hash
//
// State flows one way: PREPARING → APPLYING → APPLIED → RESTORING.
// Engine sidecar files (Unity .meta, Godot .import) are never touched.
package staging

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/yatianxu/GameSeal/internal/config"
	"github.com/yatianxu/GameSeal/internal/exitcode"
)

// State is the WAL state machine value.
type State string

const (
	StateClean     State = "CLEAN" // no lock present
	StatePreparing State = "PREPARING"
	StateApplying  State = "APPLYING"
	StateApplied   State = "APPLIED"
	StateRestoring State = "RESTORING"
)

// Lock is the content of lock.json.
type Lock struct {
	State     State     `json:"state"`
	BuildID   string    `json:"build_id"`
	PID       int       `json:"pid"`
	CreatedAt time.Time `json:"created_at"`
}

// Status describes the staging workspace.
type Status struct {
	Dir   string `json:"dir"`
	State State  `json:"state"`
	Dirty bool   `json:"dirty"`
	Lock  *Lock  `json:"lock,omitempty"`
}

// Dir returns the staging dir for a project.
func Dir(project string) string { return filepath.Join(project, config.StagingDir) }

// GetStatus inspects the staging lock without mutating anything.
func GetStatus(project string) (Status, error) {
	st := Status{Dir: Dir(project), State: StateClean}
	b, err := os.ReadFile(filepath.Join(st.Dir, "lock.json"))
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	var l Lock
	if err := json.Unmarshal(b, &l); err != nil {
		return st, exitcode.New(exitcode.StagingLocked, fmt.Errorf("corrupt lock.json: %w", err))
	}
	st.Lock, st.State, st.Dirty = &l, l.State, true
	return st, nil
}

// ErrNotImplemented marks roadmap features not yet delivered.
var ErrNotImplemented = errors.New("not implemented yet (Phase 1 / v0.1 roadmap)")

// Apply locks, backs up and injects fingerprints. TODO(v0.1).
func Apply(project string) error { return ErrNotImplemented }

// Restore idempotently restores the source tree. TODO(v0.1).
func Restore(project string) error { return ErrNotImplemented }
