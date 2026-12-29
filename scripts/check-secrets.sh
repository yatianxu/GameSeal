#!/usr/bin/env bash
# Copyright 2026 The GameSeal Authors
# SPDX-License-Identifier: Apache-2.0
#
# Repository content guard. Blocks secrets, staging data, evidence packages and
# oversized files from entering Git.
#
#   scripts/check-secrets.sh            scan all tracked files (CI)
#   scripts/check-secrets.sh --staged   scan files staged for commit (pre-commit)
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

MAX_BYTES=$((1024 * 1024))          # 1 MiB per file
# Paths allowed to exceed MAX_BYTES (reviewed binaries only).
LARGE_ALLOW='^docs/design/.*\.pdf$'

if [[ "${1:-}" == "--staged" ]]; then
  mapfile -d '' files < <(git diff --cached --name-only --diff-filter=ACMR -z)
  read_blob() { git show ":$1"; }
else
  mapfile -d '' files < <(git ls-files -z)
  read_blob() { cat -- "$1"; }
fi

fail=0
err() { echo "✗ $*" >&2; fail=1; }

for f in "${files[@]}"; do
  [[ -z "$f" ]] && continue
  base="${f##*/}"

  case "$f" in
    *.gameseal.key|.gameseal.key|*/.gameseal.key) err "$f: GameSeal private key file must never be committed" ;;
    .gameseal-staging/*|*/.gameseal-staging/*)   err "$f: staging WAL data must never be committed" ;;
    *.seal|*.tsr)                                 err "$f: evidence packages / timestamp tokens are local artifacts" ;;
  esac
  [[ "$base" == .env || "$base" == .env.* ]] && err "$f: .env files must not be committed"

  [[ "${1:-}" != "--staged" && ! -f "$f" ]] && continue
  size=$(read_blob "$f" | wc -c | tr -d ' ')
  if (( size > MAX_BYTES )) && ! [[ "$f" =~ $LARGE_ALLOW ]]; then
    err "$f: $size bytes exceeds ${MAX_BYTES}; generate fixtures programmatically or ask a maintainer"
  fi

  # Real key material: prefix + 64 hex. The scanner itself and docs mention the
  # prefix but never a full key, so this pattern is safe.
  if read_blob "$f" | LC_ALL=C grep -aEq 'gsk_v1_[0-9a-fA-F]{64}'; then
    err "$f: contains GameSeal key material (gsk_v1_…)"
  fi
  if read_blob "$f" | LC_ALL=C grep -aEq -- '-----BEGIN ([A-Z]+ )?PRIVATE KEY-----'; then
    err "$f: contains a PEM private key"
  fi
done

if (( fail )); then
  echo "Repository content guard failed. See CONTRIBUTING.md §4." >&2
  exit 1
fi
echo "✓ content guard passed (${#files[@]} files)"
