package pkg

import (
	"bufio"
	"encoding/binary"
	"image"
	"image/png"
	"os"
	"unsafe"
)

func WriteTGA(path string, w, h int, pixels []uint32) error {
	if len(pixels) < w*h {
		return os.ErrInvalid
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	var hdr [18]byte
	hdr[2] = 2
	binary.LittleEndian.PutUint16(hdr[12:14], uint16(w))
	binary.LittleEndian.PutUint16(hdr[14:16], uint16(h))
	hdr[16] = 32
	hdr[17] = 0x28

	bw := bufio.NewWriterSize(f, 1<<20)
	if _, err := bw.Write(hdr[:]); err != nil {
		return err
	}

	row := make([]byte, w*4)
	for y := 0; y < h; y++ {
		src := pixels[y*w : (y+1)*w]
		for x, p := range src {
			o := x * 4
			row[o+0] = byte(p >> 16)
			row[o+1] = byte(p >> 8)
			row[o+2] = byte(p)
			row[o+3] = byte(p >> 24)
		}
		if _, err := bw.Write(row); err != nil {
			return err
		}
	}
	return bw.Flush()
}

func SavePNG(path string, w, h int, pixels []uint32) error {
	if len(pixels) < w*h || w <= 0 || h <= 0 {
		return os.ErrInvalid
	}
	return SavePNGBytes(path, w, h, unsafe.Slice((*byte)(unsafe.Pointer(&pixels[0])), len(pixels)*4))
}

func SavePNGBytes(path string, w, h int, rgba []byte) error {
	if len(rgba) < w*h*4 || w <= 0 || h <= 0 {
		return os.ErrInvalid
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	img := &image.RGBA{
		Pix:    rgba[:w*h*4],
		Stride: w * 4,
		Rect:   image.Rect(0, 0, w, h),
	}
	return png.Encode(f, img)
}
