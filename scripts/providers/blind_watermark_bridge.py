#!/usr/bin/env python3
# Copyright 2026 The GameSeal Authors
# SPDX-License-Identifier: Apache-2.0
"""Subprocess bridge for the optional MIT `blind_watermark` Python package.

Protocol expected by GameSeal's adapters.ExternalWatermarkProvider:
  embed:   --in <png> --out <png> --payload-hex <16hex>
  extract: --in <png>  -> prints JSON {"payload_hex":"...","confidence":0.95}
"""
import argparse
import json
import sys


def main() -> int:
    parser = argparse.ArgumentParser(description="GameSeal blind_watermark bridge")
    sub = parser.add_subparsers(dest="cmd", required=True)

    p_emb = sub.add_parser("embed")
    p_emb.add_argument("--in", dest="inp", required=True)
    p_emb.add_argument("--out", dest="out", required=True)
    p_emb.add_argument("--payload-hex", required=True)

    p_ext = sub.add_parser("extract")
    p_ext.add_argument("--in", dest="inp", required=True)

    args = parser.parse_args()
    try:
        from blind_watermark import WaterMark
    except ImportError:
        print("blind_watermark not installed; run: pip install blind-watermark", file=sys.stderr)
        return 2

    bwm = WaterMark(password_img=1, password_wm=1)
    if args.cmd == "embed":
        raw = bytes.fromhex(args.payload_hex)
        bits = [bool((b >> (7 - i)) & 1) for b in raw for i in range(8)]
        bwm.read_img(args.inp)
        bwm.read_wm(bits, mode="bit")
        bwm.embed(args.out)
        return 0

    bits = bwm.extract(args.inp, wm_shape=64, mode="bit")
    out = bytearray(8)
    for idx, bit in enumerate(bits[:64]):
        if bit:
            out[idx // 8] |= 1 << (7 - (idx % 8))
    print(json.dumps({"payload_hex": out.hex(), "confidence": 0.95}))
    return 0


if __name__ == "__main__":
    sys.exit(main())
