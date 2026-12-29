#!/usr/bin/env bash
# Copyright 2026 The GameSeal Authors
# SPDX-License-Identifier: Apache-2.0
#
# Fails if the working tree was polluted (by tests, builds, codegen, ...).
# Run AFTER tests in CI. Two checks:
#   1. no tracked file modified and no untracked (non-ignored) file created;
#   2. no GameSeal runtime artifacts anywhere in the tree, even if ignored
#      (a test leaking a key or staging dir into the repo is a bug even when
#      .gitignore would hide it).
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

status=$(git status --porcelain --untracked-files=all)
if [[ -n "$status" ]]; then
  echo "✗ working tree is dirty after the run:" >&2
  echo "$status" >&2
  git --no-pager diff --stat >&2 || true
  exit 1
fi

leaks=$(find . -path ./.git -prune -o \( \
          -name '.gameseal.key' -o -name '*.gameseal.key' -o \
          -name '.gameseal-staging' -o -name 'evidence_*.seal' -o -name '*.tsr' \
        \) -print)
if [[ -n "$leaks" ]]; then
  echo "✗ GameSeal runtime artifacts leaked into the repository:" >&2
  echo "$leaks" >&2
  exit 1
fi

echo "✓ working tree clean"
