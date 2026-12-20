package pkg

import (
	"math"
	"testing"
)

func TestLoadOBJCube(t *testing.T) {
	m, err := LoadOBJ("../obj/cube.obj")
	if err != nil {
		t.Skipf("cube.obj not found: %v", err)
	}
	if m.Triangles != 12 {
		t.Fatalf("triangles = %d, want 12", m.Triangles)
	}
	if len(m.Positions) != 12*9 || len(m.Normals) != 12*9 {
		t.Fatalf("positions=%d normals=%d, want %d each", len(m.Positions), len(m.Normals), 12*9)
	}
	for i := 0; i < len(m.Positions); i++ {
		if math.IsNaN(float64(m.Positions[i])) || math.IsInf(float64(m.Positions[i]), 0) {
			t.Fatalf("positions[%d] is not finite", i)
		}
	}
	for tri := 0; tri < m.Triangles; tri++ {
		for j := 0; j < 3; j++ {
			o := tri*9 + j*3
			n := Vec3f{m.Normals[o], m.Normals[o+1], m.Normals[o+2]}
			if l := n.Norm(); math.Abs(float64(l-1)) > 1e-4 {
				t.Fatalf("normal length = %v, want 1", l)
			}
		}
	}

	if math.Abs(float64(m.Center.X-0.5)) > 1e-5 || math.Abs(float64(m.Radius-0.8660254)) > 1e-4 {
		t.Fatalf("center=%v radius=%v", m.Center, m.Radius)
	}
}

func TestLoadOBJRealModels(t *testing.T) {
	for _, name := range []string{"african_head.obj", "girl.obj", "tighnari.obj"} {
		m, err := LoadOBJ("../obj/" + name)
		if err != nil {
			t.Skipf("%s not found: %v", name, err)
		}
		if m.Triangles < 1000 {
			t.Fatalf("%s: too few triangles: %d", name, m.Triangles)
		}
		if m.Radius <= 0 {
			t.Fatalf("%s: bad radius %v", name, m.Radius)
		}
		for i := range m.Positions {
			if math.IsNaN(float64(m.Positions[i])) || math.IsInf(float64(m.Positions[i]), 0) {
				t.Fatalf("%s: non-finite position at %d", name, i)
			}
		}
		for i := range m.Normals {
			if math.IsNaN(float64(m.Normals[i])) || math.IsInf(float64(m.Normals[i]), 0) {
				t.Fatalf("%s: non-finite normal at %d", name, i)
			}
		}
	}
}

func TestParseFloat32(t *testing.T) {
	cases := []struct {
		in   string
		want float32
	}{
		{"0", 0}, {"1", 1}, {"-1", -1}, {"0.5", 0.5}, {"-0.125", -0.125},
		{"123.456", 123.456}, {"1e-3", 0.001}, {"-2.5E+2", -250}, {"+3", 3},
		{".5", 0.5}, {"5.", 5},
	}
	for _, c := range cases {
		got, ok := parseFloat32([]byte(c.in))
		if !ok || math.Abs(float64(got-c.want)) > 1e-4 {
			t.Fatalf("parseFloat32(%q) = %v, %v; want %v", c.in, got, ok, c.want)
		}
	}
	for _, bad := range []string{"", "-", "abc", "1.2.3", "1e", "--1"} {
		if _, ok := parseFloat32([]byte(bad)); ok {
			t.Fatalf("parseFloat32(%q) should fail", bad)
		}
	}
}

func TestWriteTGAAndSavePNG(t *testing.T) {
	dir := t.TempDir()
	px := []uint32{0xFF0000FF, 0xFF00FF00, 0xFFFF0000, 0xFF000000}
	if err := WriteTGA(dir+"/a.tga", 2, 2, px); err != nil {
		t.Fatal(err)
	}
	if err := SavePNG(dir+"/a.png", 2, 2, px); err != nil {
		t.Fatal(err)
	}
}
