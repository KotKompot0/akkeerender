package pkg

import "math"

type Mat4 [16]float32

func Identity() Mat4 {
	return Mat4{
		1, 0, 0, 0,
		0, 1, 0, 0,
		0, 0, 1, 0,
		0, 0, 0, 1,
	}
}

func (m Mat4) At(r, c int) float32 { return m[r*4+c] }

func (m *Mat4) Set(r, c int, v float32) { m[r*4+c] = v }

func (m *Mat4) Slice() []float32 { return m[:] }

func (m Mat4) Multiply(other Mat4) Mat4 {
	var res Mat4
	for r := 0; r < 4; r++ {
		a0, a1, a2, a3 := m[r*4+0], m[r*4+1], m[r*4+2], m[r*4+3]
		for c := 0; c < 4; c++ {
			res[r*4+c] = a0*other[0*4+c] + a1*other[1*4+c] + a2*other[2*4+c] + a3*other[3*4+c]
		}
	}
	return res
}

func (m Mat4) MulVec4(v [4]float32) [4]float32 {
	return [4]float32{
		m[0]*v[0] + m[1]*v[1] + m[2]*v[2] + m[3]*v[3],
		m[4]*v[0] + m[5]*v[1] + m[6]*v[2] + m[7]*v[3],
		m[8]*v[0] + m[9]*v[1] + m[10]*v[2] + m[11]*v[3],
		m[12]*v[0] + m[13]*v[1] + m[14]*v[2] + m[15]*v[3],
	}
}

func (m Mat4) MulPoint(p Vec3f) [4]float32 {
	return m.MulVec4([4]float32{p.X, p.Y, p.Z, 1})
}

func LookAt(eye, center, up Vec3f) Mat4 {
	z := eye.Sub(center).NormalizeUnit()
	x := up.Cross(z).NormalizeUnit()
	y := z.Cross(x).NormalizeUnit()

	m := Identity()
	m[0], m[1], m[2], m[3] = x.X, x.Y, x.Z, -eye.Dot(x)
	m[4], m[5], m[6], m[7] = y.X, y.Y, y.Z, -eye.Dot(y)
	m[8], m[9], m[10], m[11] = z.X, z.Y, z.Z, -eye.Dot(z)
	return m
}

func Perspective(fovY, aspect, near, far float32) Mat4 {
	f := float32(1.0 / math.Tan(float64(fovY)/2.0))
	return Mat4{
		f / aspect, 0, 0, 0,
		0, f, 0, 0,
		0, 0, (far + near) / (near - far), (2 * far * near) / (near - far),
		0, 0, -1, 0,
	}
}

func Viewport(x, y, w, h int) Mat4 {
	return Mat4{
		float32(w) / 2, 0, 0, float32(x) + float32(w)/2,
		0, -float32(h) / 2, 0, float32(y) + float32(h)/2,
		0, 0, 0.5, 0.5,
		0, 0, 0, 1,
	}
}
