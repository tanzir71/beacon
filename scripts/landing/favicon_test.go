package main

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"os"
	"strings"
	"testing"
)

func TestLandingFaviconFallbackResolvesInEveryPublicationTree(t *testing.T) {
	for _, page := range []string{"index.html", "en/index.html", "bn/index.html", "docs/index.html", "docs/en/index.html", "docs/bn/index.html"} {
		data, err := os.ReadFile("../../" + page) // #nosec G304 -- fixed generated page names.
		if err != nil {
			t.Fatal(err)
		}
		base := "../"
		if page == "index.html" || page == "docs/index.html" {
			base = "./"
		}
		if !strings.Contains(string(data), `type="image/x-icon" href="`+base+`assets/favicon.ico"`) {
			t.Errorf("%s has no conventional favicon fallback", page)
		}
	}
	source, err := os.ReadFile("../../assets/favicon.ico")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"favicon.ico", "docs/favicon.ico", "docs/assets/favicon.ico"} {
		data, err := os.ReadFile("../../" + name) // #nosec G304 -- fixed generated favicon aliases.
		if err != nil || !bytes.Equal(data, source) {
			t.Errorf("favicon alias %s is missing or stale: %v", name, err)
		}
	}
	if len(source) < 54 || binary.LittleEndian.Uint16(source[2:4]) != 1 || binary.LittleEndian.Uint16(source[4:6]) != 3 {
		t.Fatal("favicon must be a real three-size ICO")
	}
	for index, size := range []int{16, 32, 48} {
		entry := source[6+16*index : 22+16*index]
		length, offset := uint64(binary.LittleEndian.Uint32(entry[8:12])), uint64(binary.LittleEndian.Uint32(entry[12:16]))
		if offset+length > uint64(len(source)) {
			t.Fatal("favicon image points outside the ICO")
		}
		image, err := png.Decode(bytes.NewReader(source[offset : offset+length]))
		if err != nil || image.Bounds().Dx() != size || image.Bounds().Dy() != size {
			t.Fatalf("favicon %dpx image is invalid: %v", size, err)
		}
		// The amber dot and white beam must survive small-icon rasterization.
		r, g, b, _ := image.At(size*36/120, size*84/120).RGBA()
		if r>>8 < 225 || g>>8 < 145 || g>>8 > 185 || b>>8 > 60 {
			t.Errorf("%dpx favicon lost its amber dot", size)
		}
		r, g, b, _ = image.At(size*83/120, size*38/120).RGBA()
		if r>>8 < 215 || g>>8 < 215 || b>>8 < 215 {
			t.Errorf("%dpx favicon lost its white beam", size)
		}
	}
}
