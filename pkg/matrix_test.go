package pkg

import (
	"math"
	"testing"
)

func near(a, b float32) bool { return float32(math.Abs(float64(a-b))) < 1e-4 }

func TestLookAtPlacesCameraAtOrigin(t *testing.T) {
	eye := V3(1, 2, 3)
	center := V3(0.1, -0.2, 0.3)
	up := V3(0, 1, 0)

	view := LookAt(eye, center, up)

	e := view.MulPoint(eye)
	for i := 0; i < 3; i++ {
		if !near(e[i], 0) {
			t.Fatalf("view*eye = %v, want origin", e)
		}
	}

	c := view.MulPoint(center)
	d := eye.Sub(center).Norm()
	if !near(c[0], 0) || !near(c[1], 0) || !near(c[2], -d) || !near(c[3], 1) {
		t.Fatalf("view*center = %v, want (0,0,%v,1)", c, -d)
	}

	u := view.MulVec4([4]float32{eye.X, eye.Y + 1, eye.Z, 1})
	if u[1] <= 0 {
		t.Fatalf("up direction maps to y=%v, want > 0", u[1])
	}
}

func TestPerspectiveMapsLookAtTargetToCenter(t *testing.T) {
	eye := V3(1, 1, 3)
	center := V3(0, 0, 0)
	mvp := Perspective(45*math.Pi/180, 16.0/10.0, 0.1, 100).Multiply(LookAt(eye, center, V3(0, 1, 0)))

	for _, p := range []Vec3f{center, V3(0.2, -0.1, 0.3)} {
		v := mvp.MulPoint(p)
		if v[3] <= 0 {
			t.Fatalf("w = %v for point %v (should be in front of camera)", v[3], p)
		}
		ndcX, ndcY := v[0]/v[3], v[1]/v[3]
		if math.Abs(float64(ndcX)) > 0.4 || math.Abs(float64(ndcY)) > 0.4 {
			t.Fatalf("point %v is off-center: ndc=(%v,%v)", p, ndcX, ndcY)
		}
		if v[2]/v[3] < -1 || v[2]/v[3] > 1 {
			t.Fatalf("point %v outside depth range: ndcZ=%v", p, v[2]/v[3])
		}
	}
}

func TestMat4MultiplyIdentity(t *testing.T) {
	m := LookAt(V3(1, 2, 3), V3(0, 0, 0), V3(0, 1, 0))
	got := m.Multiply(Identity())
	if got != m {
		t.Fatalf("m*I != m")
	}
	got = Identity().Multiply(m)
	if got != m {
		t.Fatalf("I*m != m")
	}
}
