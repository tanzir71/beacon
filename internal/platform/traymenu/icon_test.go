package traymenu

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"os"
	"strconv"
	"testing"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/ui/resources"
)

func trayBitmap(t *testing.T, icon []byte) *image.NRGBA {
	t.Helper()
	if len(icon) < 62 || binary.LittleEndian.Uint16(icon[2:4]) != 1 || binary.LittleEndian.Uint16(icon[4:6]) != 1 {
		t.Fatal("tray icon has no single-image ICO/DIB")
	}
	offset := int(binary.LittleEndian.Uint32(icon[18:22]))
	if offset < 22 || offset+40 > len(icon) || binary.LittleEndian.Uint32(icon[offset:offset+4]) != 40 {
		t.Fatal("tray icon has an invalid image offset/header")
	}
	width := int(binary.LittleEndian.Uint32(icon[offset+4 : offset+8]))
	height := int(binary.LittleEndian.Uint32(icon[offset+8:offset+12])) / 2
	if width < 1 || width > 256 || height != width || offset+40+width*height*4 > len(icon) {
		t.Fatal("tray bitmap dimensions/pixels are invalid")
	}
	decoded := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			pixel := offset + 40 + ((height-1-y)*width+x)*4
			decoded.SetNRGBA(x, y, color.NRGBA{R: icon[pixel+2], G: icon[pixel+1], B: icon[pixel], A: icon[pixel+3]})
		}
	}
	return decoded
}

func TestTrayUsesCanonicalBeamAndAmberDotInEveryState(t *testing.T) {
	t.Parallel()
	for _, state := range []State{Running, Warning, Sharing, Paused} {
		bitmap := trayBitmap(t, Icon(state))
		if bitmap.Bounds().Dx() < 32 {
			t.Errorf("state %d has only %dpx artwork", state, bitmap.Bounds().Dx())
		}
		for _, sample := range []struct {
			x, y int
			want color.NRGBA
		}{
			{36, 84, color.NRGBA{R: 0xF5, G: 0xA5, B: 0x24, A: 255}},
			{90, 28, color.NRGBA{R: 0xEE, G: 0xF1, B: 0xF3, A: 255}},
			{60, 110, color.NRGBA{R: 0x0D, G: 0x10, B: 0x13, A: 255}},
		} {
			x, y := sample.x*bitmap.Bounds().Dx()/120, sample.y*bitmap.Bounds().Dy()/120
			if got := bitmap.NRGBAAt(x, y); got != sample.want {
				t.Errorf("state %d canonical point (%d,%d) = %v, want %v", state, sample.x, sample.y, got, sample.want)
			}
		}
	}
}

func TestTrayCatalogHasOneAppActionsAndStateWords(t *testing.T) {
	t.Parallel()
	if got := Labels("bn"); len(got) != 7 || got[0] != "Beacon khulun" || got[3] != "Beacon apatoto bondho korun" {
		t.Fatalf("Banglish action labels = %v", got)
	}
	for _, language := range []string{"en", "bn"} {
		seen := make(map[string]bool)
		for _, state := range []State{Running, Warning, Sharing, Paused} {
			word := Tooltip(language, state)
			if word == "" || seen[word] || bytes.Contains([]byte(word), []byte("tray.")) {
				t.Errorf("%s state %d has no distinct state words: %q", language, state, word)
			}
			seen[word] = true
		}
		if i18n.Text(language, "tray.resume") == "tray.resume" || UpdateLabel(" 1.4.0 ", language) == "tray.versionRelease" {
			t.Error("resume/release copy did not resolve")
		}
	}
}

func TestStoppedTrayCannotAdvertisePublicSharing(t *testing.T) {
	t.Parallel()
	if CurrentState(false, true) != Paused || CurrentState(false, false) != Paused || CurrentState(true, true) != Sharing || CurrentState(true, false) != Running {
		t.Fatal("tray state does not prioritize stopped application state")
	}
}

func TestTrayPNGMatchesWindowsBitmapAndStateBadges(t *testing.T) {
	t.Parallel()
	var output *os.Root
	if directory := os.Getenv("BEACON_TRAY_PREVIEW_DIRECTORY"); directory != "" {
		var err error
		output, err = os.OpenRoot(directory)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = output.Close() }()
	}
	reference := trayBitmap(t, Icon(Running))
	seen := make(map[string]bool)
	for _, state := range []State{Running, Warning, Sharing, Paused} {
		icon, bitmap := Icon(state), trayBitmap(t, Icon(state))
		encoded := PNG(state)
		decoded, err := png.Decode(bytes.NewReader(encoded))
		if err != nil {
			t.Fatal(err)
		}
		if seen[string(encoded)] {
			t.Fatal("state differs only by words/color, without a distinct shape")
		}
		seen[string(encoded)] = true
		width := bitmap.Bounds().Dx()
		maskOffset := 22 + 40 + width*width*4
		maskStride := ((width + 31) / 32) * 4
		for y := range width {
			for x := range width {
				pixel := bitmap.NRGBAAt(x, y)
				if got := color.NRGBAModel.Convert(decoded.At(x, y)).(color.NRGBA); got != pixel {
					t.Fatalf("PNG and ICO state %d differ at %d,%d", state, x, y)
				}
				masked := icon[maskOffset+(width-1-y)*maskStride+x/8]&(0x80>>uint(x%8)) != 0
				if masked != (pixel.A == 0) {
					t.Fatalf("ICO transparency mask differs at %d,%d", x, y)
				}
				if (x*120/width < 60 || y*120/width < 68) && pixel != reference.NRGBAAt(x, y) {
					t.Fatal("state badge changed the canonical brand mark")
				}
			}
		}
		if output != nil {
			if err := output.WriteFile("tray-"+strconv.Itoa(int(state))+".png", encoded, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestTrayGeometryMatchesBundledMark(t *testing.T) {
	t.Parallel()
	mark, err := resources.Read("beam.svg")
	if err != nil {
		t.Fatal(err)
	}
	for _, geometry := range []string{`viewBox="0 0 120 120"`, `d="M52 66L88 10L110 34Z"`, `cx="36" cy="84" r="17"`} {
		if !bytes.Contains(mark, []byte(geometry)) {
			t.Fatalf("bundled mark changed; reconcile tray geometry with %s", geometry)
		}
	}
}
