package cover

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"strings"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

func Decode(b []byte) (image.Image, error) {
	if len(b) == 0 {
		return nil, fmt.Errorf("no cover")
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	return square(img), nil
}

func square(img image.Image) image.Image {
	r := img.Bounds()
	side := min(r.Dx(), r.Dy())
	x, y := r.Min.X+(r.Dx()-side)/2, r.Min.Y+(r.Dy()-side)/2
	out := image.NewRGBA(image.Rect(0, 0, side, side))
	draw.Copy(out, image.Point{}, img, image.Rect(x, y, x+side, y+side), draw.Src, nil)
	return out
}

func resize(img image.Image, w, h int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(out, out.Bounds(), img, img.Bounds(), draw.Src, nil)
	return out
}

func Blocks(img image.Image, w, h int) []string {
	small := resize(img, w, h*2)
	lines := make([]string, h)
	for y := range h {
		var b strings.Builder
		for x := range w {
			top, low := small.RGBAAt(x, y*2), small.RGBAAt(x, y*2+1)
			fmt.Fprintf(&b, "\x1b[38;2;%d;%d;%dm\x1b[48;2;%d;%d;%dm▀", top.R, top.G, top.B, low.R, low.G, low.B)
		}
		lines[y] = b.String() + "\x1b[0m"
	}
	return lines
}

func Average(img image.Image) color.RGBA {
	return resize(img, 1, 1).RGBAAt(0, 0)
}

const placeholder = "\U0010EEEE"

func Placeholders(id, w, h int) []string {
	lines := make([]string, h)
	for y := range h {
		var b strings.Builder
		fmt.Fprintf(&b, "\x1b[38;2;%d;%d;%dm", id>>16&255, id>>8&255, id&255)
		for x := range w {
			b.WriteString(placeholder)
			b.WriteRune(marks[y])
			b.WriteRune(marks[x])
		}
		lines[y] = b.String() + "\x1b[39m"
	}
	return lines
}

func MaxCells() int { return len(marks) }

func Upload(img image.Image, id, w, h int, tmux bool) (string, error) {
	var b bytes.Buffer
	side := min(img.Bounds().Dx(), 640)
	if err := png.Encode(&b, resize(img, side, side)); err != nil {
		return "", err
	}
	data := base64.StdEncoding.EncodeToString(b.Bytes())
	var out strings.Builder
	first := true
	for len(data) > 0 {
		n := min(4096, len(data))
		more := 0
		if n < len(data) {
			more = 1
		}
		head := fmt.Sprintf("q=2,m=%d", more)
		if first {
			head = fmt.Sprintf("f=100,a=T,U=1,i=%d,c=%d,r=%d,q=2,m=%d", id, w, h, more)
			first = false
		}
		out.WriteString(wrap("\x1b_G"+head+";"+data[:n]+"\x1b\\", tmux))
		data = data[n:]
	}
	return out.String(), nil
}

func Drop(id int, tmux bool) string {
	return wrap(fmt.Sprintf("\x1b_Ga=d,d=I,i=%d,q=2\x1b\\", id), tmux)
}

func wrap(s string, tmux bool) string {
	if !tmux {
		return s
	}
	return "\x1bPtmux;" + strings.ReplaceAll(s, "\x1b", "\x1b\x1b") + "\x1b\\"
}
