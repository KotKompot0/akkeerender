package render

import (
	"akkeerender/internal/camera"
	"akkeerender/pkg"
	"testing"
)

func TestShade(t *testing.T) {
	if got := Shade(0xFFFFFFFF, 0.5); got != 0xFF7F7F7F {
		t.Fatalf("Shade(white, 0.5) = %#x", got)
	}
	if got := Shade(0xFFFFFFFF, 2); got != 0xFFFFFFFF {
		t.Fatalf("Shade must clamp intensity to 1: %#x", got)
	}
	if got := Shade(0xFFFFFFFF, -1); got != 0xFF000000 {
		t.Fatalf("Shade must clamp intensity to 0: %#x", got)
	}

	if got := Shade(0xFF0000FF, 0.5); got != 0xFF00007F {
		t.Fatalf("Shade(red, 0.5) = %#x", got)
	}
}

func TestCPURenderBasic(t *testing.T) {
	mesh, err := pkg.LoadOBJ("../../obj/cube.obj")
	if err != nil {
		t.Skipf("cube.obj not found: %v", err)
	}
	const w, h = 160, 100

	cam := camera.NewOrbit()
	cam.Frame(mesh)
	p := Params{
		MVP:        cam.MVP(float32(w) / float32(h)),
		Light:      pkg.Vec3f{X: 1, Y: -1, Z: 1}.NormalizeUnit(),
		Ambient:    0.15,
		BaseColor:  0xFFFFFFFF,
		Background: 0xFF1A1E22,
	}

	r := NewCPU()
	fb := NewFramebuffer(w, h)
	if err := r.Render(fb, mesh, p); err != nil {
		t.Fatal(err)
	}

	fg, wrongAlpha := 0, 0
	for i, c := range fb.Color {
		if c == p.Background {
			if fb.Depth[i] != 0 {
				t.Fatalf("pixel %d: background color but depth %d", i, fb.Depth[i])
			}
			continue
		}
		fg++
		if c>>24 != 0xFF {
			wrongAlpha++
		}
	}
	if fg < 200 {
		t.Fatalf("only %d foreground pixels, cube was not rendered", fg)
	}
	if fg > w*h*3/4 {
		t.Fatalf("cube covers %d of %d pixels — projection looks wrong", fg, w*h)
	}
	if wrongAlpha != 0 {
		t.Fatalf("%d pixels have non-opaque alpha", wrongAlpha)
	}

	fb2 := NewFramebuffer(w, h)
	if err := r.Render(fb2, mesh, p); err != nil {
		t.Fatal(err)
	}
	for i := range fb.Color {
		if fb.Color[i] != fb2.Color[i] || fb.Depth[i] != fb2.Depth[i] {
			t.Fatalf("pixel %d differs between runs: color %#x vs %#x, depth %d vs %d",
				i, fb.Color[i], fb2.Color[i], fb.Depth[i], fb2.Depth[i])
		}
	}
}

func TestCPURenderEmptyMesh(t *testing.T) {
	r := NewCPU()
	fb := NewFramebuffer(16, 16)
	p := Params{Background: 0xFF112233}
	if err := r.Render(fb, &pkg.Mesh{}, p); err != nil {
		t.Fatal(err)
	}
	for i, c := range fb.Color {
		if c != p.Background {
			t.Fatalf("pixel %d = %#x, want background", i, c)
		}
	}
}
