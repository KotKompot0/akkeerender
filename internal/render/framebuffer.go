package render

import "unsafe"

type Framebuffer struct {
	W, H  int
	Color []uint32
	Depth []uint32
}

func NewFramebuffer(w, h int) *Framebuffer {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	return &Framebuffer{
		W:     w,
		H:     h,
		Color: make([]uint32, w*h),
		Depth: make([]uint32, w*h),
	}
}

func RGBA(r, g, b, a uint8) uint32 {
	return uint32(r) | uint32(g)<<8 | uint32(b)<<16 | uint32(a)<<24
}

func (fb *Framebuffer) Clear(bg uint32) {
	for i := range fb.Color {
		fb.Color[i] = bg
	}
	for i := range fb.Depth {
		fb.Depth[i] = 0
	}
}

func (fb *Framebuffer) Pixels() []byte {
	if len(fb.Color) == 0 {
		return nil
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(&fb.Color[0])), len(fb.Color)*4)
}
