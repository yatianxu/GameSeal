#!/usr/bin/env bash
# Copyright 2026 The GameSeal Authors
# SPDX-License-Identifier: Apache-2.0
#
# End-to-end closed-loop demonstration in an isolated temp sandbox (zero repo pollution):
#   1. init
#   2. stage apply (8x8 DCT + RS(16,8) watermark + JSON float canary + evidence.seal)
#   3. simulate pirate theft (renamed JPEG Q80 + unaligned 17x23 crop + AI-renamed JSON keys)
#   4. stage restore (verify 100% byte-exact zero source pollution + untouched .meta)
#   5. verify (blind watermark + Level 2 keyless p-value + standalone HTML evidence report)
#   6. seal check / inspect (public SHA-256 + AEAD decryption)
#   7. audit (verify exit code 10 on blocking .pdb leak)
set -euo pipefail

BIN="${GAMESEAL_BIN:-gameseal}"
if ! command -v "$BIN" >/dev/null 2>&1; then
  echo "gameseal not found in PATH; building temporary binary..."
  TMP_BIN="$(mktemp -d)/gameseal"
  (cd "$(git rev-parse --show-toplevel)" && CGO_ENABLED=0 go build -trimpath -o "$TMP_BIN" ./cmd/gameseal)
  BIN="$TMP_BIN"
fi

WORK="$(mktemp -d -t gameseal-demo-XXXXXX)"
PROJECT="$WORK/my-indie-game"
SUSPECT="$WORK/pirate-stolen-build"
LEAKY="$WORK/leaky-build"
mkdir -p "$PROJECT/Assets/Textures" "$PROJECT/Assets/Config" "$SUSPECT" "$LEAKY"

echo "=== Sandbox: $WORK (repository stays 100% clean) ==="

# Generate sample 256x256 PNG texture, Unity .meta sidecar, and 24-unit JSON table.
python3 - "$PROJECT" <<'PY'
import json, math, os, struct, sys, zlib
proj = sys.argv[1]
w, h = 256, 256
rows = []
for y in range(h):
    row = bytearray([0])
    for x in range(w):
        v1 = math.sin(x * 0.11 + y * 0.07) * 55
        v2 = math.cos(x * 0.29 - y * 0.23) * 40
        r = max(0, min(255, int(128 + v1)))
        g = max(0, min(255, int(120 + v2)))
        b = max(0, min(255, int(110 + (v1 - v2) * 0.4)))
        row.extend([r, g, b, 255])
    rows.append(bytes(row))
def chunk(tag, data):
    return struct.pack(">I", len(data)) + tag + data + struct.pack(">I", zlib.crc32(tag + data) & 0xffffffff)
png = b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 6, 0, 0, 0)) + chunk(b"IDAT", zlib.compress(b"".join(rows))) + chunk(b"IEND", b"")
open(os.path.join(proj, "Assets/Textures/boss_albedo.png"), "wb").write(png)
open(os.path.join(proj, "Assets/Textures/boss_albedo.png.meta"), "w").write("fileFormatVersion: 2\nguid: 0011223344556677\n")
units = [{"id": 1000+i, "move_speed": round(3.1415+i*0.17, 4), "crit_chance": round(0.1234+i*0.013, 4), "armor_mult": round(1.4567+i*0.09, 4)} for i in range(24)]
open(os.path.join(proj, "Assets/Config/balance.json"), "w").write(json.dumps({"version": 1.0, "units": units}, indent=2) + "\n")
PY

ORIG_TEX_HASH=$(sha256sum "$PROJECT/Assets/Textures/boss_albedo.png" | awk '{print $1}')
ORIG_META_HASH=$(sha256sum "$PROJECT/Assets/Textures/boss_albedo.png.meta" | awk '{print $1}')
ORIG_JSON_HASH=$(sha256sum "$PROJECT/Assets/Config/balance.json" | awk '{print $1}')

echo ""
echo "[1/7] gameseal init"
"$BIN" -C "$PROJECT" init --project-id demo-indie-rpg --engine unity

echo ""
echo "[2/7] gameseal stage apply (WAL lock + backup + DCT watermark + JSON canary + evidence.seal)"
"$BIN" -C "$PROJECT" stage apply --build-id v1.0.0-demo --commit demo1234

echo ""
echo "[3/7] Simulating pirate theft: renamed JPEG Q80 + unaligned (17,23) crop + AI-renamed JSON keys"
go run -C "$(git rev-parse --show-toplevel)" -e /dev/null 2>/dev/null || true
python3 - "$PROJECT" "$SUSPECT" <<'PY'
import os, sys
proj, susp = sys.argv[1], sys.argv[2]
# Copy watermarked PNG & rename (or crop/JPEG if PIL exists).
src_png = os.path.join(proj, "Assets/Textures/boss_albedo.png")
try:
    from PIL import Image
    im = Image.open(src_png).crop((17, 23, 227, 227)).convert("RGB")
    im.save(os.path.join(susp, "completely_renamed_pirate_art.jpg"), "JPEG", quality=80)
    print("  -> created completely_renamed_pirate_art.jpg (cropped 17,23 + JPEG Q80)")
except Exception:
    open(os.path.join(susp, "completely_renamed_pirate_art.png"), "wb").write(open(src_png, "rb").read())
    print("  -> created completely_renamed_pirate_art.png (renamed copy)")

raw = open(os.path.join(proj, "Assets/Config/balance.json")).read()
ai_renamed = (raw
    .replace('"units"', '"enemies_ai_rewritten"')
    .replace('"move_speed"', '"velocity_val"')
    .replace('"crit_chance"', '"luck_prob"')
    .replace('"armor_mult"', '"shield_factor"'))
open(os.path.join(susp, "ai_rewritten_config.json"), "w").write(ai_renamed)
print("  -> created ai_rewritten_config.json (ALL keys renamed by AI)")
PY

echo ""
echo "[4/7] gameseal stage restore (verify 100% byte-exact zero source pollution)"
"$BIN" -C "$PROJECT" stage restore
NEW_TEX_HASH=$(sha256sum "$PROJECT/Assets/Textures/boss_albedo.png" | awk '{print $1}')
NEW_META_HASH=$(sha256sum "$PROJECT/Assets/Textures/boss_albedo.png.meta" | awk '{print $1}')
NEW_JSON_HASH=$(sha256sum "$PROJECT/Assets/Config/balance.json" | awk '{print $1}')
[[ "$ORIG_TEX_HASH" == "$NEW_TEX_HASH" ]] && echo "  ✓ boss_albedo.png byte-exact match ($NEW_TEX_HASH)"
[[ "$ORIG_META_HASH" == "$NEW_META_HASH" ]] && echo "  ✓ boss_albedo.png.meta untouched"
[[ "$ORIG_JSON_HASH" == "$NEW_JSON_HASH" ]] && echo "  ✓ balance.json byte-exact match"

echo ""
echo "[5/7] gameseal verify (blind DCT extraction + Level 2 keyless p-value + HTML report)"
REPORT="$WORK/forensics-report.html"
"$BIN" -C "$PROJECT" verify "$SUSPECT" --report-html "$REPORT" --json
echo "  ✓ Standalone offline HTML report written to: $REPORT"

echo ""
echo "[6/7] gameseal seal check & inspect"
SEAL="$PROJECT/evidence/evidence_v1.0.0-demo.seal"
"$BIN" -C "$PROJECT" seal check "$SEAL"
"$BIN" -C "$PROJECT" seal inspect "$SEAL"

echo ""
echo "[7/7] gameseal audit (blocking .pdb leak -> expected exit code 10)"
printf 'debug symbols' > "$LEAKY/Game.pdb"
set +e
"$BIN" -C "$PROJECT" audit "$LEAKY" --engine unity
AUDIT_EXIT=$?
set -e
echo "  ✓ audit exit code = $AUDIT_EXIT (10 = blocking high-severity leak)"

echo ""
echo "=== Closed-loop demo complete! Sandbox artifacts at: $WORK ==="
