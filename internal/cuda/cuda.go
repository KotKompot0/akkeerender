package cuda

import (
	"akkeerender/internal/render"
	"akkeerender/pkg"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"github.com/ebitengine/purego"
)

type Renderer struct {
	handle uintptr
	lib    *api

	width, height int
	mesh          *pkg.Mesh
	device        string
}

type api struct {
	init     func(w, h int32) int32
	upload   func(pos, nrm *float32, ntri int32) int32
	render   func(mvp, light *float32, ambient float32, base, bg uint32, out *uint32) int32
	info     func(buf *byte, n int32) int32
	lastErr  func(buf *byte, n int32) int32
	shutdown func()
}

var ErrNotAvailable = errors.New("cuda: backend is not available")

func New(w, h int, explicitPath string) (*Renderer, error) {
	path, err := findLibrary(explicitPath)
	if err != nil {
		return nil, err
	}

	handle, err := openLibrary(path)
	if err != nil {
		return nil, fmt.Errorf("%w: load %s: %v", ErrNotAvailable, path, err)
	}

	lib, err := bind(handle)
	if err != nil {
		_ = closeLibrary(handle)
		return nil, fmt.Errorf("%w: %v", ErrNotAvailable, err)
	}

	r := &Renderer{handle: handle, lib: lib}
	if code := r.lib.init(int32(w), int32(h)); code != 0 {
		msg := r.lastError()
		r.lib.shutdown()
		_ = closeLibrary(handle)
		return nil, fmt.Errorf("%w: cuda init failed (code %d): %s", ErrNotAvailable, code, msg)
	}
	r.width, r.height = w, h

	var buf [256]byte
	if r.lib.info(&buf[0], int32(len(buf))) == 0 {
		r.device = cString(buf[:])
	}
	return r, nil
}

func bind(handle uintptr) (lib *api, err error) {
	lib = &api{}

	defer func() {
		if rec := recover(); rec != nil {
			lib, err = nil, fmt.Errorf("bind cuda library: %v", rec)
		}
	}()

	syms := []struct {
		name string
		dst  any
	}{
		{"akkee_init", &lib.init},
		{"akkee_upload_mesh", &lib.upload},
		{"akkee_render", &lib.render},
		{"akkee_device_info", &lib.info},
		{"akkee_last_error", &lib.lastErr},
		{"akkee_shutdown", &lib.shutdown},
	}
	for _, s := range syms {
		fn, e := symbol(handle, s.name)
		if e != nil {
			return nil, e
		}
		purego.RegisterFunc(s.dst, fn)
	}
	return lib, nil
}

func (r *Renderer) Name() string {
	if r.device != "" {
		return "CUDA: " + r.device
	}
	return "CUDA"
}

func (r *Renderer) Render(fb *render.Framebuffer, mesh *pkg.Mesh, p render.Params) error {
	if fb.W != r.width || fb.H != r.height {
		if code := r.lib.init(int32(fb.W), int32(fb.H)); code != 0 {
			return fmt.Errorf("cuda init %dx%d: %s", fb.W, fb.H, r.lastError())
		}
		r.width, r.height = fb.W, fb.H
		r.mesh = nil
	}

	if mesh != r.mesh {
		ntri := mesh.Triangles
		if ntri <= 0 || len(mesh.Positions) < ntri*9 || len(mesh.Normals) < ntri*9 {
			return errors.New("cuda: invalid or empty mesh")
		}
		if code := r.lib.upload(&mesh.Positions[0], &mesh.Normals[0], int32(ntri)); code != 0 {
			return fmt.Errorf("cuda upload_mesh: %s", r.lastError())
		}
		r.mesh = mesh
	}

	if len(fb.Color) < fb.W*fb.H {
		return errors.New("cuda: framebuffer is too small")
	}

	mvp := p.MVP
	light := p.Light
	code := r.lib.render(&mvp[0], &light.X, p.Ambient, p.BaseColor, p.Background, &fb.Color[0])
	runtime.KeepAlive(fb)
	runtime.KeepAlive(mesh)
	if code != 0 {
		return fmt.Errorf("cuda render: %s", r.lastError())
	}
	return nil
}

func (r *Renderer) Close() error {
	if r.handle == 0 {
		return nil
	}
	r.lib.shutdown()
	err := closeLibrary(r.handle)
	r.handle = 0
	r.lib = nil
	r.mesh = nil
	return err
}

func (r *Renderer) lastError() string {
	if r.lib == nil || r.lib.lastErr == nil {
		return "unknown error"
	}
	var buf [512]byte
	r.lib.lastErr(&buf[0], int32(len(buf)))
	if s := cString(buf[:]); s != "" {
		return s
	}
	return "unknown error"
}

func cString(b []byte) string {
	if i := strings.IndexByte(string(b), 0); i >= 0 {
		b = b[:i]
	}
	return string(b)
}

func findLibrary(explicit string) (string, error) {
	libName := "libakkeecuda.so"
	if runtime.GOOS == "windows" {
		libName = "akkeecuda.dll"
	}

	var candidates []string
	if explicit != "" {
		candidates = append(candidates, explicit)
	}
	if env := os.Getenv("AKKEECUDA_LIB"); env != "" {
		candidates = append(candidates, env)
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(dir, libName),
			filepath.Join(dir, "build", libName),
		)
	}
	wd, _ := os.Getwd()
	candidates = append(candidates,
		filepath.Join("build", libName),
		libName,
		filepath.Join(wd, "build", libName),
	)

	for _, c := range candidates {
		if c == "" {
			continue
		}
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			abs, err := filepath.Abs(c)
			if err != nil {
				abs = c
			}
			return abs, nil
		}
	}
	return "", fmt.Errorf("%w: %s not found (build it with build_cuda.ps1 / scripts/build_cuda.sh)", ErrNotAvailable, libName)
}

var _ = unsafe.Sizeof(uintptr(0))
