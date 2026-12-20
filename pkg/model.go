package pkg

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
)

type Mesh struct {
	Positions []float32

	Normals []float32

	Triangles int

	Min, Max Vec3f
	Center   Vec3f
	Radius   float32
}

func (m *Mesh) Vertices() int { return m.Triangles * 3 }

type corner struct {
	v, n int32
}

func LoadOBJ(filename string) (*Mesh, error) {
	f, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var (
		verts   []float32
		norms   []float32
		corners []corner
	)

	br := bufio.NewReaderSize(f, 1<<20)
	buf := make([]byte, 0, 512)
	idx := make([]corner, 0, 16)

	for {
		line, err := readLine(br, buf)
		buf = line
		if len(line) > 0 {
			line = trimEOL(line)
			switch {
			case hasPrefix(line, "v "):
				if x, y, z, ok := parse3f(line[2:]); ok {
					verts = append(verts, x, y, z)
				}
			case hasPrefix(line, "vn "):
				if x, y, z, ok := parse3f(line[3:]); ok {
					norms = append(norms, x, y, z)
				}
			case hasPrefix(line, "f "):
				idx = parseFace(line[2:], idx)
				if len(idx) >= 3 {

					for i := 2; i < len(idx); i++ {
						corners = append(corners, idx[0], idx[i-1], idx[i])
					}
				}
			}
		}
		if err != nil {
			if err == io.EOF {
				break
			}
			return nil, fmt.Errorf("read %s: %w", filename, err)
		}
	}

	if len(corners) == 0 {
		return nil, errors.New("obj: no faces found")
	}

	nv := len(verts) / 3
	nn := len(norms) / 3

	m := &Mesh{
		Triangles: len(corners) / 3,
		Positions: make([]float32, 0, len(corners)*3),
		Normals:   make([]float32, 0, len(corners)*3),
	}

	for _, c := range corners {
		vi := int(resolveIndex(c.v, nv))
		if vi < 0 || vi >= nv {
			m.Positions = append(m.Positions, 0, 0, 0)
		} else {
			m.Positions = append(m.Positions, verts[vi*3], verts[vi*3+1], verts[vi*3+2])
		}

		ni := int(resolveIndex(c.n, nn))
		if ni < 0 || ni >= nn {
			m.Normals = append(m.Normals, 0, 0, 0)
		} else {
			n := Vec3f{X: norms[ni*3], Y: norms[ni*3+1], Z: norms[ni*3+2]}.NormalizeUnit()
			m.Normals = append(m.Normals, n.X, n.Y, n.Z)
		}
	}

	for t := 0; t < m.Triangles; t++ {
		base := t * 9
		p0 := Vec3f{m.Positions[base], m.Positions[base+1], m.Positions[base+2]}
		p1 := Vec3f{m.Positions[base+3], m.Positions[base+4], m.Positions[base+5]}
		p2 := Vec3f{m.Positions[base+6], m.Positions[base+7], m.Positions[base+8]}

		missing := false
		for j := 0; j < 3; j++ {
			o := base + j*3
			if m.Normals[o] == 0 && m.Normals[o+1] == 0 && m.Normals[o+2] == 0 {
				missing = true
				break
			}
		}
		if missing {
			fn := p1.Sub(p0).Cross(p2.Sub(p0)).NormalizeUnit()
			for j := 0; j < 3; j++ {
				o := base + j*3
				m.Normals[o], m.Normals[o+1], m.Normals[o+2] = fn.X, fn.Y, fn.Z
			}
		}
	}

	m.computeBounds()
	return m, nil
}

func (m *Mesh) computeBounds() {
	if len(m.Positions) < 3 {
		return
	}
	minP := Vec3f{X: math.MaxFloat32, Y: math.MaxFloat32, Z: math.MaxFloat32}
	maxP := Vec3f{X: -math.MaxFloat32, Y: -math.MaxFloat32, Z: -math.MaxFloat32}
	for i := 0; i+2 < len(m.Positions); i += 3 {
		p := Vec3f{m.Positions[i], m.Positions[i+1], m.Positions[i+2]}
		minP = minP.Min(p)
		maxP = maxP.Max(p)
	}
	m.Min, m.Max = minP, maxP
	m.Center = minP.Add(maxP).Scale(0.5)

	r2 := float32(0)
	for i := 0; i+2 < len(m.Positions); i += 3 {
		p := Vec3f{m.Positions[i], m.Positions[i+1], m.Positions[i+2]}
		d := p.Sub(m.Center)
		if d2 := d.Dot(d); d2 > r2 {
			r2 = d2
		}
	}
	m.Radius = float32(math.Sqrt(float64(r2)))
}

func readLine(br *bufio.Reader, buf []byte) ([]byte, error) {
	buf = buf[:0]
	for {
		chunk, err := br.ReadSlice('\n')
		buf = append(buf, chunk...)
		if err == bufio.ErrBufferFull {
			continue
		}
		return buf, err
	}
}

func trimEOL(b []byte) []byte {
	for len(b) > 0 {
		c := b[len(b)-1]
		if c == '\n' || c == '\r' || c == ' ' || c == '\t' {
			b = b[:len(b)-1]
			continue
		}
		break
	}
	return b
}

func hasPrefix(b []byte, s string) bool {
	if len(b) < len(s) {
		return false
	}
	for i := 0; i < len(s); i++ {
		if b[i] != s[i] {
			return false
		}
	}
	return true
}

func skipSpace(b []byte) []byte {
	for len(b) > 0 && (b[0] == ' ' || b[0] == '\t') {
		b = b[1:]
	}
	return b
}

func token(b []byte) (tok, rest []byte) {
	b = skipSpace(b)
	i := 0
	for i < len(b) && b[i] != ' ' && b[i] != '\t' {
		i++
	}
	return b[:i], b[i:]
}

func parse3f(b []byte) (x, y, z float32, ok bool) {
	var t []byte
	t, b = token(b)
	if len(t) == 0 {
		return 0, 0, 0, false
	}
	x, ok = parseFloat32(t)
	if !ok {
		return 0, 0, 0, false
	}
	t, b = token(b)
	if len(t) == 0 {
		return 0, 0, 0, false
	}
	y, ok = parseFloat32(t)
	if !ok {
		return 0, 0, 0, false
	}
	t, _ = token(b)
	if len(t) == 0 {
		return 0, 0, 0, false
	}
	z, ok = parseFloat32(t)
	if !ok {
		return 0, 0, 0, false
	}
	return x, y, z, true
}

func parseFace(b []byte, out []corner) []corner {
	out = out[:0]
	for {
		b = skipSpace(b)
		if len(b) == 0 {
			break
		}
		tok, rest := token(b)
		b = rest
		if len(tok) == 0 {
			break
		}

		s1 := -1
		for i := 0; i < len(tok); i++ {
			if tok[i] == '/' {
				s1 = i
				break
			}
		}
		c := corner{v: 0, n: 0}

		vs := tok
		if s1 >= 0 {
			vs = tok[:s1]
		}
		vi, ok := parseInt32(vs)
		if !ok {
			continue
		}
		c.v = vi

		if s1 >= 0 {
			rest := tok[s1+1:]
			s2 := -1
			for i := 0; i < len(rest); i++ {
				if rest[i] == '/' {
					s2 = i
					break
				}
			}
			if s2 >= 0 {
				if ni, ok := parseInt32(rest[s2+1:]); ok {
					c.n = ni
				}
			}
		}

		out = append(out, c)
	}
	return out
}

func resolveIndex(i int32, count int) int32 {
	if i > 0 {
		return i - 1
	}
	if i < 0 {
		return int32(count) + i
	}
	return -1
}

func parseFloat32(b []byte) (float32, bool) {
	if len(b) == 0 {
		return 0, false
	}
	i := 0
	neg := false
	if b[i] == '+' || b[i] == '-' {
		neg = b[i] == '-'
		i++
	}

	var intPart float64
	digits := 0
	for i < len(b) && b[i] >= '0' && b[i] <= '9' {
		intPart = intPart*10 + float64(b[i]-'0')
		i++
		digits++
	}

	frac := 0.0
	scale := 1.0
	if i < len(b) && b[i] == '.' {
		i++
		for i < len(b) && b[i] >= '0' && b[i] <= '9' {
			frac = frac*10 + float64(b[i]-'0')
			scale *= 10
			i++
			digits++
		}
	}
	if digits == 0 {
		return 0, false
	}

	val := intPart + frac/scale
	if i < len(b) && (b[i] == 'e' || b[i] == 'E') {
		i++
		eneg := false
		if i < len(b) && (b[i] == '+' || b[i] == '-') {
			eneg = b[i] == '-'
			i++
		}
		e := 0
		ed := 0
		for i < len(b) && b[i] >= '0' && b[i] <= '9' {
			e = e*10 + int(b[i]-'0')
			i++
			ed++
		}
		if ed == 0 {
			return 0, false
		}
		if eneg {
			e = -e
		}
		val *= math.Pow(10, float64(e))
	}
	if i != len(b) {
		return 0, false
	}
	if neg {
		val = -val
	}
	return float32(val), true
}

func parseInt32(b []byte) (int32, bool) {
	if len(b) == 0 {
		return 0, false
	}
	i := 0
	neg := false
	if b[i] == '+' || b[i] == '-' {
		neg = b[i] == '-'
		i++
	}
	if i >= len(b) {
		return 0, false
	}
	var v int64
	for i < len(b) {
		c := b[i]
		if c < '0' || c > '9' {
			return 0, false
		}
		v = v*10 + int64(c-'0')
		if v > math.MaxInt32 {
			return 0, false
		}
		i++
	}
	if neg {
		v = -v
	}
	return int32(v), true
}
