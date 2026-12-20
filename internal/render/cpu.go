package render

import (
	"akkeerender/pkg"
	"fmt"
	"math"
	"runtime"
	"sync"
)

type CPU struct {
	workers int
}

func NewCPU() *CPU {
	w := runtime.NumCPU()
	if w < 1 {
		w = 1
	}
	return &CPU{workers: w}
}

func (c *CPU) Name() string { return fmt.Sprintf("CPU (%d threads)", c.workers) }
func (c *CPU) Close() error { return nil }

type cpuVertex struct {
	x, y float32
	z    float32
	ity  float32
	w    float32
}

func (c *CPU) Render(fb *Framebuffer, mesh *pkg.Mesh, p Params) error {
	ntri := mesh.Triangles
	if ntri <= 0 {
		fb.Clear(p.Background)
		return nil
	}
	if len(mesh.Positions) < ntri*9 || len(mesh.Normals) < ntri*9 {
		return fmt.Errorf("render/cpu: mesh data is truncated (positions=%d normals=%d, want %d)",
			len(mesh.Positions), len(mesh.Normals), ntri*9)
	}

	fb.Clear(p.Background)

	mvp := p.MVP
	lx, ly, lz := p.Light.X, p.Light.Y, p.Light.Z
	ambient := p.Ambient
	W, H := fb.W, fb.H

	verts := make([]cpuVertex, ntri*3)

	workers := c.workers
	if workers > ntri {
		workers = ntri
	}
	chunk := (ntri + workers - 1) / workers

	var wg sync.WaitGroup

	for k := 0; k < workers; k++ {
		lo := k * chunk
		if lo >= ntri {
			break
		}
		hi := lo + chunk
		if hi > ntri {
			hi = ntri
		}
		wg.Add(1)
		go func(lo, hi int) {
			defer wg.Done()
			for t := lo; t < hi; t++ {
				for j := 0; j < 3; j++ {
					i := t*3 + j
					po := i * 3
					px, py, pz := mesh.Positions[po], mesh.Positions[po+1], mesh.Positions[po+2]

					cx := mvp[0]*px + mvp[1]*py + mvp[2]*pz + mvp[3]
					cy := mvp[4]*px + mvp[5]*py + mvp[6]*pz + mvp[7]
					cz := mvp[8]*px + mvp[9]*py + mvp[10]*pz + mvp[11]
					cw := mvp[12]*px + mvp[13]*py + mvp[14]*pz + mvp[15]

					var v cpuVertex
					v.w = cw
					if cw > 1e-5 {
						inv := 1 / cw
						v.x = (cx*inv*0.5 + 0.5) * float32(W)
						v.y = (1 - (cy*inv*0.5 + 0.5)) * float32(H)
						v.z = cz*inv*0.5 + 0.5
					}
					nx, ny, nz := mesh.Normals[po], mesh.Normals[po+1], mesh.Normals[po+2]

					d := nx*lx + ny*ly + nz*lz
					if d < 0 {
						d = -d
					}
					v.ity = ambient + (1-ambient)*d
					verts[i] = v
				}
			}
		}(lo, hi)
	}
	wg.Wait()

	bands := c.workers
	if bands > H {
		bands = H
	}
	bandH := (H + bands - 1) / bands
	for k := 0; k < bands; k++ {
		y0 := k * bandH
		if y0 >= H {
			break
		}
		y1 := y0 + bandH
		if y1 > H {
			y1 = H
		}
		wg.Add(1)
		go func(y0, y1 int) {
			defer wg.Done()
			rasterBand(fb, verts, ntri, y0, y1, p.BaseColor)
		}(y0, y1)
	}
	wg.Wait()
	return nil
}

func rasterBand(fb *Framebuffer, verts []cpuVertex, ntri, y0, y1 int, base uint32) {
	W := fb.W
	color := fb.Color
	depth := fb.Depth

	for t := 0; t < ntri; t++ {
		a := verts[t*3]
		b := verts[t*3+1]
		c := verts[t*3+2]
		if a.w <= 1e-5 || b.w <= 1e-5 || c.w <= 1e-5 {
			continue
		}

		minX := int(minF(a.x, minF(b.x, c.x)))
		maxX := int(maxF(a.x, maxF(b.x, c.x)))
		minY := int(minF(a.y, minF(b.y, c.y)))
		maxY := int(maxF(a.y, maxF(b.y, c.y)))

		if minX < 0 {
			minX = 0
		}
		if maxX >= W {
			maxX = W - 1
		}
		if minY < y0 {
			minY = y0
		}
		if maxY >= y1 {
			maxY = y1 - 1
		}
		if maxX < minX || maxY < minY {
			continue
		}

		v0x, v0y := b.x-a.x, b.y-a.y
		v1x, v1y := c.x-a.x, c.y-a.y
		d00 := v0x*v0x + v0y*v0y
		d01 := v0x*v1x + v0y*v1y
		d11 := v1x*v1x + v1y*v1y
		denom := d00*d11 - d01*d01
		if denom == 0 {
			continue
		}
		inv := 1 / denom

		az, bz, cz := a.z, b.z, c.z
		ai, bi, ci := a.ity, b.ity, c.ity
		ax, ay := a.x, a.y

		for y := minY; y <= maxY; y++ {
			vy := float32(y) + 0.5 - ay
			row := y * W
			for x := minX; x <= maxX; x++ {
				vx := float32(x) + 0.5 - ax
				d20 := vx*v0x + vy*v0y
				d21 := vx*v1x + vy*v1y
				v := (d11*d20 - d01*d21) * inv
				w := (d00*d21 - d01*d20) * inv
				u := 1 - v - w
				if u < 0 || v < 0 || w < 0 {
					continue
				}
				z := u*az + v*bz + w*cz
				key := math.Float32bits(z)
				idx := row + x
				if key > depth[idx] {
					depth[idx] = key
					color[idx] = Shade(base, u*ai+v*bi+w*ci)
				}
			}
		}
	}
}

func minF(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

func maxF(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}
