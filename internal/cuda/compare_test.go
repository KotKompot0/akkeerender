package cuda_test

import (
	"akkeerender/internal/camera"
	"akkeerender/internal/cuda"
	"akkeerender/internal/render"
	"akkeerender/pkg"
	"errors"
	"path/filepath"
	"runtime"
	"testing"
)

func libName() string {
	if runtime.GOOS == "windows" {
		return "akkeecuda.dll"
	}
	return "libakkeecuda.so"
}

func TestMissingLibraryIsNotAvailable(t *testing.T) {
	_, err := cuda.New(64, 64, "definitely/not/here/akkeecuda.dll")
	if err == nil {
		t.Fatal("expected error for missing library")
	}
	if !errors.Is(err, cuda.ErrNotAvailable) {
		t.Fatalf("error should wrap cuda.ErrNotAvailable, got: %v", err)
	}
}

func maxChannelDiff(a, b uint32) int {
	best := 0
	for s := 0; s < 32; s += 8 {
		d := int((a>>s)&0xff) - int((b>>s)&0xff)
		if d < 0 {
			d = -d
		}
		if d > best {
			best = d
		}
	}
	return best
}

func TestCUDAMatchesCPU(t *testing.T) {
	const w, h = 320, 200

	rel := filepath.Join("..", "..", "build", libName())
	cr, err := cuda.New(w, h, rel)
	if err != nil {
		cr, err = cuda.New(w, h, "")
	}
	if err != nil {
		t.Skipf("CUDA недоступна: %v", err)
	}
	defer cr.Close()
	t.Logf("renderer: %s", cr.Name())

	light := pkg.Vec3f{X: 1, Y: -1, Z: 1}.NormalizeUnit()
	cpu := render.NewCPU()

	for _, modelPath := range []string{"../../obj/cube.obj", "../../obj/african_head.obj", "../../obj/tighnari.obj"} {
		mesh, err := pkg.LoadOBJ(modelPath)
		if err != nil {
			t.Skipf("%s: %v", modelPath, err)
		}

		views := []struct{ yaw, pitch, distMul float32 }{
			{0.35, 0.32, 1.0},
			{1.57, 0.0, 1.0},
			{-1.0, -0.6, 1.0},
			{2.5, 1.2, 0.7},
			{0.0, 0.0, 1.6},
		}

		for vi, view := range views {
			cam := camera.NewOrbit()
			cam.Frame(mesh)
			cam.Yaw = view.yaw
			cam.Pitch = view.pitch
			cam.Zoom(view.distMul)

			p := render.Params{
				MVP:        cam.MVP(float32(w) / float32(h)),
				Light:      light,
				Ambient:    0.15,
				BaseColor:  0xFFFFFFFF,
				Background: 0xFF1A1E22,
			}

			cpuFB := render.NewFramebuffer(w, h)
			if err := cpu.Render(cpuFB, mesh, p); err != nil {
				t.Fatalf("%s cpu: %v", modelPath, err)
			}
			gpuFB := render.NewFramebuffer(w, h)
			if err := cr.Render(gpuFB, mesh, p); err != nil {
				t.Fatalf("%s cuda: %v", modelPath, err)
			}

			exactDiff, bigDiff, bgDiff, maxCD := 0, 0, 0, 0
			for i := range cpuFB.Color {
				a, b := cpuFB.Color[i], gpuFB.Color[i]
				if a == b {
					continue
				}
				exactDiff++
				if a == p.Background || b == p.Background {
					bgDiff++
				}
				if d := maxChannelDiff(a, b); d > maxCD {
					maxCD = d
				}

				if maxChannelDiff(a, b) > 1 {
					bigDiff++
				}
			}

			if vi == 0 {
				gpuFB2 := render.NewFramebuffer(w, h)
				if err := cr.Render(gpuFB2, mesh, p); err != nil {
					t.Fatalf("%s cuda second frame: %v", modelPath, err)
				}
				for i := range gpuFB.Color {
					if gpuFB.Color[i] != gpuFB2.Color[i] {
						t.Fatalf("%s: second CUDA frame differs at pixel %d", modelPath, i)
					}
				}
			}

			total := w * h
			t.Logf("%s view %d: exact diffs %d/%d (%.3f%%), >1 LSB: %d, silhouette diffs: %d, max channel diff: %d",
				modelPath, vi, exactDiff, total, 100*float64(exactDiff)/float64(total), bigDiff, bgDiff, maxCD)

			if limit := total / 400; bigDiff > limit {
				t.Fatalf("%s view %d: CUDA and CPU differ substantially in %d pixels (limit %d)", modelPath, vi, bigDiff, limit)
			}
			if bigDiff > 0 && bgDiff > bigDiff {
				t.Fatalf("%s view %d: silhouette mismatch: %d of %d diffs touch background", modelPath, vi, bgDiff, bigDiff)
			}
			if bigDiff > 0 && maxCD > 64 {
				t.Fatalf("%s view %d: large color mismatch (%d)", modelPath, vi, maxCD)
			}
		}
	}
}

func TestCUDAFallbackError(t *testing.T) {
	cr, err := cuda.New(64, 64, "definitely/not/here/akkeecuda.dll")
	if err == nil {
		_ = cr.Close()
		t.Fatal("expected error")
	}
	t.Logf("expected error: %v", err)
}
