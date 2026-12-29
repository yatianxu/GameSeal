// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package assets

import "testing"

func TestMatcher(t *testing.T) {
	m, err := NewMatcher(
		[]string{"**/*.png", "**/*.json", "**/*"},
		[]string{"**/*_normal.*"},
	)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		path string
		want bool
	}{
		{"Assets/Textures/hero.png", true},
		{"Assets/Textures/hero_normal.png", false},
		{"Assets/Textures/hero.png.meta", false},
		{"res/hero.png.import", false},
		{".gameseal.key", false},
		{".gameseal-staging/lock.json", false},
		{"evidence/evidence_001.seal", false},
		{".git/config", false},
		{"Assets/Config/items.json", true},
	}
	for _, tc := range cases {
		if got := m.Match(tc.path); got != tc.want {
			t.Errorf("Match(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}

func TestMatcherRejectsInvalidPattern(t *testing.T) {
	if _, err := NewMatcher([]string{"[unclosed"}, nil); err == nil {
		t.Fatal("expected invalid pattern error")
	}
}
