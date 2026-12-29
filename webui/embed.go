// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

// Package webui embeds the offline Web UI static assets into the single
// gameseal binary using //go:embed.
package webui

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var rawDist embed.FS

// DistFS returns the embedded static asset tree rooted at dist/.
func DistFS() (fs.FS, error) {
	return fs.Sub(rawDist, "dist")
}
