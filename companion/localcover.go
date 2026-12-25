package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"sync"
)

// Covers sent by the plugin, taken from the book itself. Discord only shows
// images from a public address, so they are used only when the helper has an
// https:// away-from-home (Tailscale Funnel) address. Each cover gets a random
// address that can't be guessed, and only the most recent few are kept.

const (
	coverSize       = 600
	maxCoverUpload  = 4 << 20
	maxCoverPixels  = 40_000_000
	maxCoverSide    = 8000
	keptCoverImages = 20
)

type storedCover struct {
	book  string
	token string
	png   []byte
}

type CoverStore struct {
	mu      sync.Mutex
	byBook  map[string]*storedCover
	byToken map[string]*storedCover
	order   []string // books, oldest first
}

func NewCoverStore() *CoverStore {
	return &CoverStore{byBook: map[string]*storedCover{}, byToken: map[string]*storedCover{}}
}

func (cs *CoverStore) Has(book string) bool {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	_, ok := cs.byBook[book]
	return ok
}

// Token returns the random name of the book's cover, if there is one.
func (cs *CoverStore) Token(book string) string {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if c, ok := cs.byBook[book]; ok {
		return c.token
	}
	return ""
}

func (cs *CoverStore) Get(token string) []byte {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if c, ok := cs.byToken[token]; ok {
		return c.png
	}
	return nil
}

func (cs *CoverStore) Put(book string, pngData []byte) string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	token := hex.EncodeToString(b)
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if old, ok := cs.byBook[book]; ok {
		delete(cs.byToken, old.token)
		for i, name := range cs.order {
			if name == book {
				cs.order = append(cs.order[:i], cs.order[i+1:]...)
				break
			}
		}
	}
	c := &storedCover{book: book, token: token, png: pngData}
	cs.byBook[book], cs.byToken[token] = c, c
	cs.order = append(cs.order, book)
	for len(cs.order) > keptCoverImages {
		oldest := cs.byBook[cs.order[0]]
		delete(cs.byBook, oldest.book)
		delete(cs.byToken, oldest.token)
		cs.order = cs.order[1:]
	}
	return token
}

// PrepareCover checks that data is a JPEG, PNG or GIF of sane size, and
// redraws it as a fresh square PNG: the cover centred on a transparent
// background, as Discord crops images to a square. Nothing of the original
// file but its pixels is passed on.
func PrepareCover(data []byte) ([]byte, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("not a JPEG, PNG or GIF image")
	}
	if format != "jpeg" && format != "png" && format != "gif" {
		return nil, errors.New("unsupported image format")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxCoverSide || cfg.Height > maxCoverSide ||
		cfg.Width*cfg.Height > maxCoverPixels {
		return nil, errors.New("image is too large")
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("image could not be read")
	}

	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	scale := float64(coverSize) / float64(max(sw, sh))
	dw, dh := max(1, int(float64(sw)*scale+0.5)), max(1, int(float64(sh)*scale+0.5))
	offX, offY := (coverSize-dw)/2, (coverSize-dh)/2
	out := image.NewNRGBA(image.Rect(0, 0, coverSize, coverSize))
	minX, minY := src.Bounds().Min.X, src.Bounds().Min.Y

	// Area-average resampling: each output pixel is the mean of the source
	// pixels it covers, which keeps downscaled covers smooth.
	for y := 0; y < dh; y++ {
		y0 := y * sh / dh
		y1 := max(y0+1, (y+1)*sh/dh)
		for x := 0; x < dw; x++ {
			x0 := x * sw / dw
			x1 := max(x0+1, (x+1)*sw/dw)
			var r, g, b, a, n uint64
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					cr, cg, cb, ca := src.At(minX+sx, minY+sy).RGBA()
					r, g, b, a, n = r+uint64(cr), g+uint64(cg), b+uint64(cb), a+uint64(ca), n+1
				}
			}
			if a == 0 {
				continue
			}
			// RGBA() is premultiplied; NRGBA wants straight colour.
			out.SetNRGBA(offX+x, offY+y, color.NRGBA{
				R: uint8(r * 0xff / a), G: uint8(g * 0xff / a), B: uint8(b * 0xff / a), A: uint8(a / n >> 8),
			})
		}
	}
	var buf bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, out); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
