# akkeerender

OBJ renderer written in Go with an optional CUDA rasterizer and a multithreaded CPU fallback. It can display a model in an interactive window with an orbit camera, or render a single frame to TGA/PNG.

![akkeerender window](docs/window.png)

## Features

- CUDA backend: vertex transform, triangle rasterization with a packed 64-bit depth/color buffer, and a resolve pass. Mesh data is uploaded to the GPU once; only the MVP matrix, light direction and colors are sent per frame.
- CPU backend: the same math, parallelized by screen bands. Used automatically when the CUDA library, GPU or driver is unavailable.
- Interactive window (Ebiten): orbit, pan and zoom, model switching, CUDA/CPU toggle, screenshots.
- Headless rendering to TGA or PNG.
- No cgo. The CUDA library is loaded at runtime with purego, so `go build` does not require the CUDA Toolkit.
- float32 math on both backends. At 320x200, CUDA and CPU frames are identical for `cube.obj` and `african_head.obj`; `tighnari.obj` differs in at most 9 of 64,000 pixels (maximum channel delta 7).

## Requirements

- Go 1.27 or newer.
- CUDA backend only: an NVIDIA GPU with a recent driver, plus CUDA Toolkit and MSVC x64 build tools on Windows (gcc on Linux).
- The CPU backend and the window work without CUDA.

## Build

Go application:

```sh
go build -o akkeerender ./cmd/akkeerender
```

CUDA library:

```powershell
# Windows
powershell -ExecutionPolicy Bypass -File build_cuda.ps1
```

```sh
# Linux
./scripts/build_cuda.sh
```

The scripts produce `build/akkeecuda.dll` or `build/libakkeecuda.so`. The application searches for the library in this order: `--cuda-lib`, `AKKEECUDA_LIB`, the executable directory, `build/`, and the current directory.

## Usage

```sh
./akkeerender --model obj/tighnari.obj
./akkeerender --headless --model obj/girl.obj --out output/girl.png
./akkeerender --cpu --headless --model obj/cube.obj --out output/cube.tga
```

| Flag | Default | Description |
| --- | --- | --- |
| `--model` | `obj/african_head.obj` | OBJ file to load |
| `--out` | `output/output.tga` | Output file for `--headless` (`.tga` or `.png`) |
| `--headless` | `false` | Render one frame and exit |
| `--width` | `1280` | Framebuffer width |
| `--height` | `800` | Framebuffer height |
| `--cuda-lib` | auto | Path to the CUDA library |
| `--cpu` | `false` | Force the CPU renderer |
| `--window-shot` | none | Save the window (including HUD) to a PNG and exit |
| `--window-shot-frames` | `30` | Frames to draw before `--window-shot` |

### Controls

| Input | Action |
| --- | --- |
| Left mouse button, arrows, WASD | Orbit |
| Right or middle mouse button, Shift+LMB | Pan |
| Mouse wheel, `+` / `-` | Zoom |
| `Space` | Toggle auto-rotation |
| `R` | Reset view |
| `F` | Fit model to the frame |
| `1` ... `9` | Switch model from `obj/` |
| `Tab` | Toggle CUDA/CPU |
| `P` | Save a screenshot to `output/` |
| `H` | Toggle HUD |
| `Esc` | Quit |

## Architecture

| Path | Purpose |
| --- | --- |
| `cmd/akkeerender` | CLI flags, window and headless entry point |
| `internal/app` | Ebiten window, input handling, HUD |
| `internal/camera` | Orbit camera and view/projection matrices |
| `internal/cuda` | Runtime loading and binding of the CUDA library |
| `internal/render` | Framebuffer, renderer interface, CPU fallback |
| `pkg` | float32 math, OBJ parser, TGA/PNG output |
| `cuda/raster.cu` | CUDA kernels and C ABI |

The CUDA renderer runs three kernels per frame:

1. `vs_kernel` transforms vertices, performs the perspective divide and computes per-vertex intensity. The MVP matrix is passed by value, since a kernel cannot read host memory.
2. `raster_kernel` launches one block per triangle. Pixels are written with a single 64-bit `atomicMax`: the high 32 bits hold the depth, the low 32 bits hold the packed RGBA color. Depth and color are therefore updated together.
3. `resolve_kernel` unpacks colors and fills untouched pixels with the background.

The model is uploaded once with `akkee_upload_mesh`; each frame transfers only the camera matrix, light, ambient and two colors. The result is copied back with one `cudaMemcpy`.

## Tests

```sh
go test ./...
```

The CUDA comparison test renders the same views with both backends and compares every pixel. It is skipped when the library or GPU is not available. CI runs the build, vet and tests without CUDA.

## Limitations

- Triangles with any vertex behind the camera plane are discarded. Orbiting outside the model does not trigger this.
- OBJ files without normals use flat per-face shading.
- No textures, clipping or anti-aliasing.

## License

MIT. See [LICENSE](LICENSE).
