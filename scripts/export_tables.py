#!/usr/bin/env python3
"""Export AGARI_TABLE_2.pkl and MACHI_TABLE.pkl to compact gzipped binary tables for Go embed."""
import gzip
import os
import pickle
import struct

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
OUT_DIR = os.path.join(ROOT, "internal", "mahjong", "data")
os.makedirs(OUT_DIR, exist_ok=True)


def export_agari():
    with open(os.path.join(ROOT, "mahjong", "AGARI_TABLE_2.pkl"), "rb") as f:
        table = pickle.load(f)

    t0 = table[0]
    t1 = list(table[1].keys())

    out_path = os.path.join(OUT_DIR, "agari_table.bin.gz")
    with gzip.open(out_path, "wb", compresslevel=9) as f:
        # Format:
        # uint32 count0
        # For each entry in t0:
        #   uint64 key
        #   uint8 num_vals
        #   num_vals * uint32 val
        # uint32 count1
        # count1 * uint64 key
        f.write(struct.pack("<I", len(t0)))
        for key, val_str in t0.items():
            vals = [int(x, 16) for x in val_str.split(",")]
            f.write(struct.pack("<QB", key, len(vals)))
            for v in vals:
                f.write(struct.pack("<I", v))
        f.write(struct.pack("<I", len(t1)))
        for key in t1:
            f.write(struct.pack("<Q", key))
    print(f"Wrote {out_path} ({os.path.getsize(out_path)} bytes, {len(t0)} normal + {len(t1)} kokushi)")


def export_machi():
    with open(os.path.join(ROOT, "mahjong", "MACHI_TABLE.pkl"), "rb") as f:
        table = pickle.load(f)

    t0 = sorted(table[0])
    t1 = sorted(table[1])

    out_path = os.path.join(OUT_DIR, "machi_table.bin.gz")
    with gzip.open(out_path, "wb", compresslevel=9) as f:
        f.write(struct.pack("<I", len(t0)))
        for key in t0:
            f.write(struct.pack("<Q", key))
        f.write(struct.pack("<I", len(t1)))
        for key in t1:
            f.write(struct.pack("<Q", key))
    print(f"Wrote {out_path} ({os.path.getsize(out_path)} bytes, {len(t0)} normal + {len(t1)} kokushi)")


if __name__ == "__main__":
    export_agari()
    export_machi()
