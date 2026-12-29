#!/usr/bin/env bash
# Copyright 2026 The GameSeal Authors
# SPDX-License-Identifier: Apache-2.0
#
# License isolation red line (design spec §7): only permissive licenses may be
# linked into the gameseal binary. Copyleft (GPL/LGPL/AGPL/MPL/SSPL/EUPL) or
# unidentifiable licenses fail the build. Copyleft tools may only be invoked
# as external subprocesses through Provider / Adapter interfaces.
#
# Dependency-free: inspects the LICENSE/COPYING file of every non-stdlib
# module that is actually compiled into ./cmd/gameseal for each target OS.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

SELF="github.com/yatianxu/GameSeal"
go mod download

mods=$(for os in linux darwin windows; do
  GOOS=$os go list -deps -f '{{with .Module}}{{.Path}}{{"\t"}}{{.Dir}}{{end}}' ./cmd/gameseal
done | sort -u)

fail=0
while IFS=$'\t' read -r path dir; do
  [[ -z "$path" || "$path" == "$SELF" ]] && continue
  lic=$(find "$dir" -maxdepth 1 -type f \( -iname 'LICENSE*' -o -iname 'LICENCE*' -o -iname 'COPYING*' \) | head -n1)
  if [[ -z "$lic" ]]; then
    echo "✗ $path: no LICENSE file found" >&2; fail=1; continue
  fi
  text=$(tr -s '[:space:]' ' ' < "$lic")
  if grep -qiE 'GNU (GENERAL|LESSER|LIBRARY|AFFERO) (GENERAL )?PUBLIC LICENSE|Mozilla Public License|Server Side Public License|European Union Public Licen' <<<"$text"; then
    echo "✗ $path: copyleft license ($lic) must not be linked; use a subprocess Provider" >&2; fail=1; continue
  fi
  kind=""
  grep -qi 'Apache License' <<<"$text" && kind="Apache-2.0"
  [[ -z "$kind" ]] && grep -qi 'Redistribution and use in source and binary forms' <<<"$text" && kind="BSD"
  [[ -z "$kind" ]] && grep -qi 'Permission is hereby granted, free of charge' <<<"$text" && kind="MIT"
  [[ -z "$kind" ]] && grep -qi 'Permission to use, copy, modify, and/or distribute' <<<"$text" && kind="ISC"
  if [[ -z "$kind" ]]; then
    echo "✗ $path: unrecognized license ($lic); needs maintainer review" >&2; fail=1; continue
  fi
  printf '  %-45s %s\n' "$path" "$kind"
done <<<"$mods"

if (( fail )); then
  echo "License isolation check failed. See CONTRIBUTING.md §2 and NOTICE." >&2
  exit 1
fi
echo "✓ license isolation check passed"
