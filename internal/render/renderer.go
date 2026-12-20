package render

import (
	"akkeerender/pkg"
	"fmt"
)

type Params struct {
	MVP        pkg.Mat4
	Light      pkg.Vec3f
	Ambient    float32
	BaseColor  uint32
	Background uint32
}

type Renderer interface {
	Name() string

	Render(fb *Framebuffer, mesh *pkg.Mesh, p Params) error

	Close() error
}

func Shade(base uint32, ity float32) uint32 {
	if ity > 1 {
		ity = 1
	} else if ity < 0 {
		ity = 0
	}
	r := uint32(float32(base&0xff) * ity)
	g := uint32(float32((base>>8)&0xff) * ity)
	b := uint32(float32((base>>16)&0xff) * ity)
	a := (base >> 24) & 0xff
	return r | g<<8 | b<<16 | a<<24
}

func Describe(r Renderer, ntri int) string {
	return fmt.Sprintf("%s | %d треугольников", r.Name(), ntri)
}
