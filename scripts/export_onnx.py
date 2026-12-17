#!/usr/bin/env python3
"""Export PyTorch Suphx models (model/saved/*/best.pt) to ONNX format for Go ONNX Runtime."""
import json
import os
import sys
import torch

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
sys.path.insert(0, ROOT)

from model.models import DiscardModel, RiichiModel, FuroModel

SAVED_DIR = os.path.join(ROOT, "model", "saved")
OUT_DIR = os.path.join(ROOT, "model", "onnx")
os.makedirs(OUT_DIR, exist_ok=True)

SPECS = [
    ("discard", "discard-model", DiscardModel),
    ("riichi", "riichi-model", RiichiModel),
    ("chi", "chi-model", FuroModel),
    ("pon", "pon-model", FuroModel),
    ("kan", "kan-model", FuroModel),
]


def main():
    meta = {}
    for name, folder, cls in SPECS:
        pt_path = os.path.join(SAVED_DIR, folder, "best.pt")
        if not os.path.isfile(pt_path):
            print(f"Skipping {name}: {pt_path} not found")
            continue
        params = torch.load(pt_path, map_location="cpu")
        in_channels = int(params["in_channels"])
        num_layers = int(params["num_layers"])
        m = cls(num_layers=num_layers, in_channels=in_channels)
        m.load_state_dict(params["state_dict"])
        m.eval()

        dummy = torch.zeros(1, in_channels, 34, dtype=torch.float32)
        onnx_path = os.path.join(OUT_DIR, f"{name}.onnx")
        torch.onnx.export(
            m,
            dummy,
            onnx_path,
            input_names=["state"],
            output_names=["output"],
            opset_version=14,
            do_constant_folding=True,
        )
        entry = {
            "file": f"{name}.onnx",
            "in_channels": in_channels,
            "num_layers": num_layers,
        }
        if "threshold" in params:
            entry["threshold"] = float(params["threshold"])
        meta[name] = entry
        print(f"Exported {onnx_path} (in_channels={in_channels}, layers={num_layers}, size={os.path.getsize(onnx_path) // 1024} KB)")

    meta_path = os.path.join(OUT_DIR, "meta.json")
    with open(meta_path, "w") as f:
        json.dump(meta, f, indent=2)
    print(f"Wrote {meta_path}")


if __name__ == "__main__":
    main()
