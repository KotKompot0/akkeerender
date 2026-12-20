package camera

import (
	"akkeerender/pkg"
	"math"
)

type Orbit struct {
	Target   pkg.Vec3f
	Distance float32
	Yaw      float32
	Pitch    float32
	FovY     float32
	Near     float32
	Far      float32
}

func NewOrbit() *Orbit {
	return &Orbit{
		Distance: 3.5,
		Yaw:      0.35,
		Pitch:    0.32,
		FovY:     45 * math.Pi / 180,
		Near:     0.05,
		Far:      500,
	}
}

func (o *Orbit) Eye() pkg.Vec3f {
	cp := float32(math.Cos(float64(o.Pitch)))
	sp := float32(math.Sin(float64(o.Pitch)))
	sy := float32(math.Sin(float64(o.Yaw)))
	cy := float32(math.Cos(float64(o.Yaw)))
	return pkg.Vec3f{
		X: o.Target.X + o.Distance*cp*sy,
		Y: o.Target.Y + o.Distance*sp,
		Z: o.Target.Z + o.Distance*cp*cy,
	}
}

func (o *Orbit) basis() (right, up, forward pkg.Vec3f) {
	forward = o.Target.Sub(o.Eye()).NormalizeUnit()
	right = forward.Cross(pkg.Vec3f{Y: 1}).NormalizeUnit()
	up = right.Cross(forward).NormalizeUnit()
	return
}

func (o *Orbit) View() pkg.Mat4 {
	return pkg.LookAt(o.Eye(), o.Target, pkg.Vec3f{Y: 1})
}

func (o *Orbit) Projection(aspect float32) pkg.Mat4 {
	return pkg.Perspective(o.FovY, aspect, o.Near, o.Far)
}

func (o *Orbit) MVP(aspect float32) pkg.Mat4 {
	return o.Projection(aspect).Multiply(o.View())
}

func (o *Orbit) Rotate(dYaw, dPitch float32) {
	const maxPitch = float32(math.Pi/2 - 0.02)
	o.Yaw += dYaw
	o.Pitch += dPitch
	if o.Pitch > maxPitch {
		o.Pitch = maxPitch
	} else if o.Pitch < -maxPitch {
		o.Pitch = -maxPitch
	}

	if o.Yaw > math.Pi {
		o.Yaw -= 2 * math.Pi
	} else if o.Yaw < -math.Pi {
		o.Yaw += 2 * math.Pi
	}
}

func (o *Orbit) Zoom(factor float32) {
	o.Distance *= factor
	if o.Distance < 0.05 {
		o.Distance = 0.05
	}
	if o.Distance > 10000 {
		o.Distance = 10000
	}
}

func (o *Orbit) Pan(dx, dy float32, viewportH int) {
	right, up, _ := o.basis()

	worldPerPixel := 2 * o.Distance * float32(math.Tan(float64(o.FovY)/2)) / float32(viewportH)
	o.Target = o.Target.Add(right.Scale(-dx * worldPerPixel)).Add(up.Scale(dy * worldPerPixel))
}

func (o *Orbit) Frame(mesh *pkg.Mesh) {
	o.Target = mesh.Center
	r := mesh.Radius
	if r <= 0 {
		r = 1
	}
	o.Distance = r / float32(math.Sin(float64(o.FovY)/2)) * 1.05
	o.Near = float32(math.Max(0.001, float64(o.Distance)*0.01))
	o.Far = o.Distance + r*6 + 1
}

func (o *Orbit) Reset() {
	o.Yaw = 0.35
	o.Pitch = 0.32
}
