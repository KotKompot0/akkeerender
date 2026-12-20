package pkg

import "math"

type Vec3f struct {
	X, Y, Z float32
}

func V3(x, y, z float32) Vec3f { return Vec3f{X: x, Y: y, Z: z} }

func (v Vec3f) Add(u Vec3f) Vec3f {
	return Vec3f{X: v.X + u.X, Y: v.Y + u.Y, Z: v.Z + u.Z}
}

func (v Vec3f) Sub(u Vec3f) Vec3f {
	return Vec3f{X: v.X - u.X, Y: v.Y - u.Y, Z: v.Z - u.Z}
}

func (v Vec3f) Mul(u Vec3f) Vec3f {
	return Vec3f{X: v.X * u.X, Y: v.Y * u.Y, Z: v.Z * u.Z}
}

func (v Vec3f) Scale(s float32) Vec3f {
	return Vec3f{X: v.X * s, Y: v.Y * s, Z: v.Z * s}
}

func (v Vec3f) Dot(u Vec3f) float32 {
	return v.X*u.X + v.Y*u.Y + v.Z*u.Z
}

func (v Vec3f) Cross(u Vec3f) Vec3f {
	return Vec3f{
		X: v.Y*u.Z - v.Z*u.Y,
		Y: v.Z*u.X - v.X*u.Z,
		Z: v.X*u.Y - v.Y*u.X,
	}
}

func (v Vec3f) Norm() float32 {
	return float32(math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z)))
}

func (v Vec3f) Normalize(l float32) Vec3f {
	n := v.Norm()
	if n == 0 {
		return Vec3f{}
	}
	return v.Scale(l / n)
}

func (v Vec3f) NormalizeUnit() Vec3f {
	return v.Normalize(1)
}

func (v Vec3f) Lerp(u Vec3f, t float32) Vec3f {
	return Vec3f{
		X: v.X + (u.X-v.X)*t,
		Y: v.Y + (u.Y-v.Y)*t,
		Z: v.Z + (u.Z-v.Z)*t,
	}
}

func (v Vec3f) Get(i int) float32 {
	switch i {
	case 0:
		return v.X
	case 1:
		return v.Y
	case 2:
		return v.Z
	default:
		return 0
	}
}

func (v Vec3f) Min(u Vec3f) Vec3f {
	return Vec3f{X: float32(math.Min(float64(v.X), float64(u.X))),
		Y: float32(math.Min(float64(v.Y), float64(u.Y))),
		Z: float32(math.Min(float64(v.Z), float64(u.Z)))}
}

func (v Vec3f) Max(u Vec3f) Vec3f {
	return Vec3f{X: float32(math.Max(float64(v.X), float64(u.X))),
		Y: float32(math.Max(float64(v.Y), float64(u.Y))),
		Z: float32(math.Max(float64(v.Z), float64(u.Z)))}
}

type Vec2f struct {
	X, Y float32
}
