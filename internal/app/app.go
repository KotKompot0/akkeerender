package app

import (
	"akkeerender/internal/camera"
	"akkeerender/internal/constants"
	"akkeerender/internal/cuda"
	"akkeerender/internal/render"
	"akkeerender/pkg"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

type Options struct {
	ModelPath string
	Width     int
	Height    int
	CudaLib   string
	ForceCPU  bool

	ShotPath   string
	ShotFrames int
}

func DefaultLight() pkg.Vec3f {
	return pkg.Vec3f{X: 1, Y: -1, Z: 1}.NormalizeUnit()
}

type Game struct {
	fb    *render.Framebuffer
	image *ebiten.Image

	cam    *camera.Orbit
	mesh   *pkg.Mesh
	models []string
	meshNo int

	cudaR  render.Renderer
	cpuR   render.Renderer
	active render.Renderer

	dirty      bool
	autoRotate bool
	showHUD    bool

	dragging   bool
	panning    bool
	lastMouseX int
	lastMouseY int

	lastRender time.Duration
	status     string
	statusTill time.Time
	shots      int

	shotPath    string
	shotFrames  int
	drawnFrames int
	shotTaken   bool
}

func New(opt Options) (*Game, error) {
	w, h := opt.Width, opt.Height
	if w <= 0 || h <= 0 {
		w, h = constants.Width, constants.Height
	}

	g := &Game{
		fb:         render.NewFramebuffer(w, h),
		cam:        camera.NewOrbit(),
		showHUD:    true,
		dirty:      true,
		shotPath:   opt.ShotPath,
		shotFrames: opt.ShotFrames,
	}
	if g.shotFrames <= 0 {
		g.shotFrames = 30
	}

	g.image = ebiten.NewImage(w, h)

	g.cpuR = render.NewCPU()

	if opt.ForceCPU {
		log.Printf("renderer: CPU (принудительно, флаг --cpu)")
	} else if cr, err := cuda.New(w, h, opt.CudaLib); err == nil {
		g.cudaR = cr
		log.Printf("renderer: %s", cr.Name())
		log.Printf("  геометрия модели загружается в память GPU один раз; кадр = 1 вызов ядра")
	} else {
		log.Printf("CUDA недоступна: %v", err)
		log.Printf("renderer: %s (фолбэк)", g.cpuR.Name())
	}

	g.active = g.cpuR
	if g.cudaR != nil {
		g.active = g.cudaR
	}

	g.models = discoverModels(opt.ModelPath)
	g.meshNo = 0
	for i, p := range g.models {
		if samePath(p, opt.ModelPath) {
			g.meshNo = i
			break
		}
	}

	mesh, err := pkg.LoadOBJ(g.models[g.meshNo])
	if err != nil {
		g.Close()
		return nil, fmt.Errorf("load model: %w", err)
	}
	g.mesh = mesh
	g.cam.Frame(mesh)
	log.Printf("model: %s | %d треугольников | центр (%.3f %.3f %.3f) радиус %.3f",
		g.models[g.meshNo], mesh.Triangles, mesh.Center.X, mesh.Center.Y, mesh.Center.Z, mesh.Radius)
	return g, nil
}

func (g *Game) Close() error {
	if g.cudaR != nil {
		_ = g.cudaR.Close()
		g.cudaR = nil
	}
	return nil
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return g.fb.W, g.fb.H
}

func (g *Game) Update() error {
	if g.shotTaken {
		return ebiten.Termination
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		return ebiten.Termination
	}

	mx, my := ebiten.CursorPosition()
	dx := float32(mx - g.lastMouseX)
	dy := float32(my - g.lastMouseY)
	g.lastMouseX, g.lastMouseY = mx, my

	shift := ebiten.IsKeyPressed(ebiten.KeyShift)
	left := ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft)
	right := ebiten.IsMouseButtonPressed(ebiten.MouseButtonRight) ||
		ebiten.IsMouseButtonPressed(ebiten.MouseButtonMiddle)

	if right || (left && shift) {
		if !g.panning {
			dx, dy = 0, 0
		}
		if dx != 0 || dy != 0 {
			g.cam.Pan(dx, dy, g.fb.H)
			g.dirty = true
		}
		g.panning = true
		g.dragging = false
	} else if left {
		if !g.dragging {
			dx, dy = 0, 0
		}
		if dx != 0 || dy != 0 {
			g.cam.Rotate(-dx*0.008, -dy*0.006)
			g.dirty = true
		}
		g.dragging = true
		g.panning = false
	} else {
		g.dragging = false
		g.panning = false
	}

	if _, wy := ebiten.Wheel(); wy != 0 {
		f := float32(1 - wy*0.1)
		if f < 0.2 {
			f = 0.2
		}
		g.cam.Zoom(f)
		g.dirty = true
	}

	const orbitSpeed = 0.03
	var ky, kp float32
	if ebiten.IsKeyPressed(ebiten.KeyArrowLeft) || ebiten.IsKeyPressed(ebiten.KeyA) {
		ky -= 1
	}
	if ebiten.IsKeyPressed(ebiten.KeyArrowRight) || ebiten.IsKeyPressed(ebiten.KeyD) {
		ky += 1
	}
	if ebiten.IsKeyPressed(ebiten.KeyArrowUp) || ebiten.IsKeyPressed(ebiten.KeyW) {
		kp += 1
	}
	if ebiten.IsKeyPressed(ebiten.KeyArrowDown) || ebiten.IsKeyPressed(ebiten.KeyS) {
		kp -= 1
	}
	if ky != 0 || kp != 0 {
		g.cam.Rotate(ky*orbitSpeed, kp*orbitSpeed)
		g.dirty = true
	}
	if ebiten.IsKeyPressed(ebiten.KeyEqual) || ebiten.IsKeyPressed(ebiten.KeyNumpadAdd) {
		g.cam.Zoom(0.975)
		g.dirty = true
	}
	if ebiten.IsKeyPressed(ebiten.KeyMinus) || ebiten.IsKeyPressed(ebiten.KeyNumpadSubtract) {
		g.cam.Zoom(1.025)
		g.dirty = true
	}

	if inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		g.autoRotate = !g.autoRotate
	}
	if g.autoRotate {
		g.cam.Rotate(0.01, 0)
		g.dirty = true
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyR) {
		g.cam.Reset()
		g.dirty = true
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF) {
		g.cam.Frame(g.mesh)
		g.dirty = true
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyH) {
		g.showHUD = !g.showHUD
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyTab) {
		g.toggleRenderer()
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyP) {
		g.screenshot()
	}

	for i := 0; i < 9 && i < len(g.models); i++ {
		if inpututil.IsKeyJustPressed(ebiten.Key1 + ebiten.Key(i)) {
			g.loadModel(i)
		}
	}
	return nil
}

func (g *Game) Draw(screen *ebiten.Image) {
	if g.dirty {
		g.renderFrame()
		g.dirty = false
	}

	screen.DrawImage(g.image, nil)

	if g.showHUD {
		ebitenutil.DebugPrintAt(screen, g.hudText(), 8, 8)
	}

	if g.shotPath != "" && !g.shotTaken {
		g.drawnFrames++
		if g.drawnFrames >= g.shotFrames {
			g.shotTaken = true
			if err := g.saveWindowShot(screen); err != nil {
				log.Printf("window shot: %v", err)
			}
		}
	}
}

func (g *Game) saveWindowShot(screen *ebiten.Image) error {
	b := screen.Bounds()
	w, h := b.Dx(), b.Dy()
	buf := make([]byte, w*h*4)
	screen.ReadPixels(buf)
	if dir := filepath.Dir(g.shotPath); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	if err := pkg.SavePNGBytes(g.shotPath, w, h, buf); err != nil {
		return err
	}
	log.Printf("window shot: %s (%dx%d)", g.shotPath, w, h)
	return nil
}

func (g *Game) renderFrame() {
	p := render.Params{
		MVP:        g.cam.MVP(float32(g.fb.W) / float32(g.fb.H)),
		Light:      DefaultLight(),
		Ambient:    constants.Ambient,
		BaseColor:  constants.BaseColor,
		Background: constants.Background,
	}

	start := time.Now()
	err := g.active.Render(g.fb, g.mesh, p)
	g.lastRender = time.Since(start)

	if err != nil {
		log.Printf("render error (%s): %v", g.active.Name(), err)
		g.setStatus("RENDER ERROR: " + err.Error())

		if g.active != g.cpuR {
			g.active = g.cpuR
			start = time.Now()
			if err2 := g.active.Render(g.fb, g.mesh, p); err2 == nil {
				g.lastRender = time.Since(start)
			}
		}
	}

	g.image.WritePixels(g.fb.Pixels())
}

func (g *Game) toggleRenderer() {
	switch {
	case g.active == g.cudaR && g.cpuR != nil:
		g.active = g.cpuR
		g.setStatus("renderer: CPU")
	case g.cpuR != nil && g.cudaR != nil:
		g.active = g.cudaR
		g.setStatus("renderer: " + g.cudaR.Name())
	default:
		g.setStatus("CUDA недоступна — только CPU")
	}
	g.dirty = true
}

func (g *Game) loadModel(i int) {
	if i < 0 || i >= len(g.models) || i == g.meshNo {
		return
	}
	path := g.models[i]
	start := time.Now()
	mesh, err := pkg.LoadOBJ(path)
	if err != nil {
		log.Printf("load %s: %v", path, err)
		g.setStatus("LOAD ERROR: " + err.Error())
		return
	}
	g.mesh = mesh
	g.meshNo = i
	g.cam.Frame(mesh)
	g.dirty = true
	log.Printf("model: %s | %d треугольников | загрузка %v", path, mesh.Triangles, time.Since(start))
}

func (g *Game) screenshot() {
	if err := os.MkdirAll("output", 0o755); err != nil {
		g.setStatus("SCREENSHOT ERROR: " + err.Error())
		return
	}
	g.shots++
	path := filepath.Join("output", fmt.Sprintf("screenshot_%d.png", g.shots))
	if err := pkg.SavePNG(path, g.fb.W, g.fb.H, g.fb.Color); err != nil {
		g.setStatus("SCREENSHOT ERROR: " + err.Error())
		return
	}
	log.Printf("screenshot: %s", path)
	g.setStatus("saved " + path)
}

func (g *Game) setStatus(s string) {
	g.status = s
	g.statusTill = time.Now().Add(3 * time.Second)
}

func (g *Game) hudText() string {
	lines := make([]string, 0, 8)
	lines = append(lines, fmt.Sprintf("FPS %.0f | render %.2f ms", ebiten.ActualFPS(), float64(g.lastRender.Microseconds())/1000.0))
	lines = append(lines, fmt.Sprintf("renderer: %s", g.active.Name()))
	lines = append(lines, fmt.Sprintf("model: %s | %d tris", filepath.Base(g.models[g.meshNo]), g.mesh.Triangles))

	yawDeg := float64(g.cam.Yaw * 180 / math.Pi)
	pitchDeg := float64(g.cam.Pitch * 180 / math.Pi)
	lines = append(lines, fmt.Sprintf("camera: yaw %.0f deg, pitch %.0f deg, dist %.2f%s",
		yawDeg, pitchDeg, g.cam.Distance, map[bool]string{true: " | auto-rotate"}[g.autoRotate]))

	if time.Now().Before(g.statusTill) && g.status != "" {
		lines = append(lines, "status: "+g.status)
	}

	lines = append(lines, "")
	lines = append(lines, "LMB / arrows / WASD - orbit   RMB / Shift+LMB - pan   wheel / +/- - zoom")
	lines = append(lines, "1-9 - model   Space - auto-rotate   R - reset view   F - fit model")
	lines = append(lines, "Tab - CUDA/CPU   P - screenshot   H - hide HUD   Esc - quit")
	return joinLines(lines)
}

func joinLines(lines []string) string {
	out := ""
	for i, l := range lines {
		if i > 0 {
			out += "\n"
		}
		out += l
	}
	return out
}

func discoverModels(first string) []string {
	var out []string
	if first != "" {
		out = append(out, first)
	}
	if matches, err := filepath.Glob("obj/*.obj"); err == nil {
		sort.Strings(matches)
		for _, m := range matches {
			if !samePath(m, first) {
				out = append(out, m)
			}
		}
	}
	if len(out) == 0 {
		out = append(out, "obj/african_head.obj")
	}
	return out
}

func samePath(a, b string) bool {
	aa, err1 := filepath.Abs(a)
	bb, err2 := filepath.Abs(b)
	if err1 != nil || err2 != nil {
		return a == b
	}
	if os.PathSeparator == '\\' {

		return len(aa) == len(bb) && equalFoldASCII(aa, bb)
	}
	return aa == bb
}

func equalFoldASCII(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca, cb := a[i], b[i]
		if ca >= 'A' && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if cb >= 'A' && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}
