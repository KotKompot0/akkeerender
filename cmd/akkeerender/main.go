package main

import (
	"akkeerender/internal/app"
	"akkeerender/internal/camera"
	"akkeerender/internal/console"
	"akkeerender/internal/constants"
	"akkeerender/internal/cuda"
	"akkeerender/internal/render"
	"akkeerender/pkg"
	"flag"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

func main() {
	console.EnableUTF8()

	var (
		modelPath = flag.String("model", "obj/african_head.obj", "OBJ-модель для рендера")
		outPath   = flag.String("out", "output/output.tga", "файл для --headless (.tga или .png)")
		headless  = flag.Bool("headless", false, "отрендерить один кадр в файл и выйти (без окна)")
		width     = flag.Int("width", constants.Width, "ширина фреймбуфера")
		height    = flag.Int("height", constants.Height, "высота фреймбуфера")
		cudaLib   = flag.String("cuda-lib", "", "путь к akkeecuda.dll / libakkeecuda.so")
		forceCPU  = flag.Bool("cpu", false, "принудительно использовать CPU-рендерер")
		winShot   = flag.String("window-shot", "", "сохранить кадр окна (с HUD) в PNG и выйти")
		shotAfter = flag.Int("window-shot-frames", 30, "сколько кадров нарисовать перед --window-shot")
	)
	flag.Parse()

	if *headless {
		renderHeadless(*modelPath, *outPath, *width, *height, *cudaLib, *forceCPU)
		return
	}

	game, err := app.New(app.Options{
		ModelPath:  *modelPath,
		Width:      *width,
		Height:     *height,
		CudaLib:    *cudaLib,
		ForceCPU:   *forceCPU,
		ShotPath:   *winShot,
		ShotFrames: *shotAfter,
	})
	if err != nil {
		log.Fatal(err)
	}
	defer game.Close()

	ebiten.SetWindowSize(constants.Width, constants.Height)
	ebiten.SetWindowTitle(constants.Title)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)

	if err := ebiten.RunGame(game); err != nil {
		log.Fatal(err)
	}
}

func renderHeadless(modelPath, outPath string, width, height int, cudaLib string, forceCPU bool) {
	start := time.Now()
	mesh, err := pkg.LoadOBJ(modelPath)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("model %s: %d треугольников, загрузка %v", modelPath, mesh.Triangles, time.Since(start))

	var r render.Renderer
	if !forceCPU {
		if cr, err := cuda.New(width, height, cudaLib); err == nil {
			defer cr.Close()
			r = cr
			log.Printf("renderer: %s", cr.Name())
		} else {
			log.Printf("CUDA недоступна (%v) — используется CPU-рендерер", err)
		}
	}
	if r == nil {
		r = render.NewCPU()
		log.Printf("renderer: %s", r.Name())
	}

	fb := render.NewFramebuffer(width, height)
	cam := camera.NewOrbit()
	cam.Frame(mesh)

	params := render.Params{
		MVP:        cam.MVP(float32(width) / float32(height)),
		Light:      app.DefaultLight(),
		Ambient:    constants.Ambient,
		BaseColor:  constants.BaseColor,
		Background: constants.Background,
	}

	start = time.Now()
	if err := r.Render(fb, mesh, params); err != nil {
		log.Fatal(err)
	}
	log.Printf("render %dx%d: %v", width, height, time.Since(start))

	if dir := filepath.Dir(outPath); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			log.Fatal(err)
		}
	}

	switch strings.ToLower(filepath.Ext(outPath)) {
	case ".png":
		err = pkg.SavePNG(outPath, width, height, fb.Color)
	default:
		err = pkg.WriteTGA(outPath, width, height, fb.Color)
	}
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("saved %s", outPath)
}
