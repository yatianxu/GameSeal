// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

// Package assets implements cross-platform recursive glob matching for
// selecting game assets while unconditionally protecting engine metadata,
// private keys, staging directories, and evidence artifacts.
package assets

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
)

// hardcodedExcludes are protected regardless of gameseal.yaml rules so engine
// metadata (.meta / .import) and GameSeal secrets can never be mutated.
var hardcodedExcludes = []string{
	".git",
	".git/**",
	"**/.git/**",
	".gameseal.key",
	"**/.gameseal.key",
	"*.gameseal.key",
	"**/*.gameseal.key",
	".gameseal-staging",
	".gameseal-staging/**",
	"**/.gameseal-staging/**",
	"*.meta",
	"**/*.meta",
	"*.import",
	"**/*.import",
	"*.seal",
	"**/*.seal",
	"*.tsr",
	"**/*.tsr",
}

// Matcher evaluates include/exclude glob patterns using doublestar (**).
type Matcher struct {
	include []string
	exclude []string
}

// NewMatcher validates patterns and returns an immutable Matcher.
func NewMatcher(include, exclude []string) (*Matcher, error) {
	for _, p := range include {
		if !doublestar.ValidatePattern(p) {
			return nil, fmt.Errorf("invalid include glob %q", p)
		}
	}
	for _, p := range exclude {
		if !doublestar.ValidatePattern(p) {
			return nil, fmt.Errorf("invalid exclude glob %q", p)
		}
	}
	allExclude := make([]string, 0, len(hardcodedExcludes)+len(exclude))
	allExclude = append(allExclude, hardcodedExcludes...)
	allExclude = append(allExclude, exclude...)
	return &Matcher{
		include: append([]string(nil), include...),
		exclude: allExclude,
	}, nil
}

// Match returns true if relPath (relative to project root) should be processed.
func (m *Matcher) Match(relPath string) bool {
	norm := strings.TrimPrefix(filepath.ToSlash(filepath.Clean(relPath)), "./")
	if norm == "" || norm == "." {
		return false
	}
	for _, pat := range m.exclude {
		if ok, _ := doublestar.Match(pat, norm); ok {
			return false
		}
	}
	for _, pat := range m.include {
		if ok, _ := doublestar.Match(pat, norm); ok {
			return true
		}
	}
	return false
}
