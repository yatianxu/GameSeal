#!/usr/bin/env bash
# Copyright 2026 The GameSeal Authors
# SPDX-License-Identifier: Apache-2.0
#
# Every Go source file must carry the SPDX Apache-2.0 header.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

missing=()
while IFS= read -r -d '' f; do
  head -n 5 "$f" | grep -q 'SPDX-License-Identifier: Apache-2.0' || missing+=("$f")
done < <(git ls-files -z -co --exclude-standard -- '*.go' '*.sh' '*.cs' '*.gd')

if (( ${#missing[@]} )); then
  printf '✗ missing SPDX header: %s\n' "${missing[@]}" >&2
  exit 1
fi
echo "✓ license headers present"
