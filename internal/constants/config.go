package constants

const (
	Width  = 1280
	Height = 800
	Depth  = 255

	Title = "akkeerender — CUDA renderer"

	Background = uint32(0x22) | uint32(0x1e)<<8 | uint32(0x1a)<<16 | uint32(0xff)<<24

	BaseColor = uint32(0xff) | uint32(0xff)<<8 | uint32(0xff)<<16 | uint32(0xff)<<24

	Ambient = float32(0.15)
)
