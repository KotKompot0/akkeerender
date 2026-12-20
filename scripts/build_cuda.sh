#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SRC="$ROOT/cuda/raster.cu"
OUT_DIR="$ROOT/build"
OUT="$OUT_DIR/libakkeecuda.so"
ARCH="${ARCH:-native}"

NVCC=""
if [ -n "${CUDA_HOME:-}" ] && [ -x "$CUDA_HOME/bin/nvcc" ]; then
    NVCC="$CUDA_HOME/bin/nvcc"
elif [ -x "/usr/local/cuda/bin/nvcc" ]; then
    NVCC="/usr/local/cuda/bin/nvcc"
elif command -v nvcc >/dev/null 2>&1; then
    NVCC="$(command -v nvcc)"
else
    echo "nvcc not found. Install CUDA Toolkit (e.g. apt install nvidia-cuda-toolkit)." >&2
    exit 1
fi

mkdir -p "$OUT_DIR"
set -x
"$NVCC" -O3 -std=c++17 -shared -Xcompiler -fPIC -cudart=static --fmad=false \
    -arch="$ARCH" -I "$ROOT/cuda" -o "$OUT" "$SRC"
set +x
echo "OK: $OUT"
