package fileio

import (
	"bytes"
	"testing"

	"github.com/ikari-pl/go-cpc-image/pkg/cpc"
)

// impdrawPicture builds a 96x272 picture with a pattern that changes line by
// line and column by column, so a shift of one line cannot pass unnoticed.
func impdrawTestPicture() []byte {
	cols, lines := cpc.OverscanCols, cpc.OverscanLines
	pic := make([]byte, cpc.BitmapSize(cols, lines))
	for line := 0; line < lines; line++ {
		at := cpc.CpcAddress(line, cols, lines)
		for col := 0; col < cols; col++ {
			pic[at+col] = byte(line*7 + col*13)
		}
	}
	return pic
}

// impdrawTestExport wraps a picture the way iMPdraw v2 saves it: a boot section,
// the picture moved one line down (the first line of &0200 belongs to the boot),
// and the palette table behind it — 16 CpcVGA ink letters at &7F00 for a classic
// screen, the 33-byte CPC Plus block at &0801 for a Plus one.
func impdrawTestExport(picture []byte, mode int, plus bool, inks []byte, plusBlock []byte) []byte {
	payload := make([]byte, 32512) // boot 0x90 + picture + tail, as KARMA.SCR is
	copy(payload[6:], " iMP v2")
	payload[0x14] = []byte{0x0E, 0x0F, 0x10}[mode]
	copy(payload[0x1D:], []byte{0x01, 0x30, 0x02, 0x32, 0x06, 0x22, 0x07, 0x23, 0x0C, 0x0D})
	copy(payload[0x8C:], []byte{0xC3, 0x18, 0xBB})
	if plus {
		payload[0x3C] = 1
	}

	cols, lines := cpc.OverscanCols, cpc.OverscanLines
	for line := 0; line < lines-1; line++ {
		from := cpc.CpcAddress(line, cols, lines)
		to := cpc.CpcAddress(line+1, cols, lines)
		copy(payload[0x90+to:0x90+to+cols], picture[from:from+cols])
	}

	if plus {
		copy(payload[0x691:], plusBlock)
	} else {
		for i, ink := range inks {
			payload[0x7D90+i] = CpcVGA[ink]
		}
	}
	return payload
}

func TestLoadIMPDrawExport(t *testing.T) {
	picture := impdrawTestPicture()
	inks := []byte{0, 23, 25, 10, 4, 3, 12, 15, 26, 22, 17, 14, 16, 1, 7, 13}

	t.Run("classic screen, mode 1", func(t *testing.T) {
		imp, ok := LoadIMPDrawExport(impdrawTestExport(picture, 1, false, inks, nil))
		if !ok {
			t.Fatal("an export written to the specification was not read")
		}
		if imp.Mode != 1 || imp.CpcPlus {
			t.Errorf("mode = %d, CpcPlus = %v; want 1, false", imp.Mode, imp.CpcPlus)
		}
		checkIMPDrawSetScreen(t, imp.Screen, picture, []byte{1, 0, 23, 25, 10, 4, 3, 12, 15, 26, 22, 17, 14, 16, 1, 7, 13})
	})

	t.Run("CPC Plus screen, mode 2", func(t *testing.T) {
		block := make([]byte, 33)
		block[0] = 0x80 // the export's block, mode bits not trusted
		for i := 1; i < 33; i++ {
			block[i] = byte(i * 3)
		}
		imp, ok := LoadIMPDrawExport(impdrawTestExport(picture, 2, true, nil, block))
		if !ok {
			t.Fatal("a CPC Plus export written to the specification was not read")
		}
		if imp.Mode != 2 || !imp.CpcPlus {
			t.Errorf("mode = %d, CpcPlus = %v; want 2, true", imp.Mode, imp.CpcPlus)
		}
		want := append([]byte{0x8C | 2}, block[1:]...)
		if !bytes.Equal(imp.Screen[cpc.OverscanModePalOffset:cpc.OverscanModePalOffset+33], want) {
			t.Errorf("ModePal block at 0x%X is not the export's, in mode 2",
				cpc.OverscanModePalOffset)
		}
		// The block lives inside the picture area in this layout, so a few of the
		// picture's own bytes are the block's instead: nothing else may differ,
		// and the last line is blank like the classic case.
		cols, lines := cpc.OverscanCols, cpc.OverscanLines
		lastLine := cpc.CpcAddress(lines-1, cols, lines)
		diff := 0
		for i := 0; i < lastLine; i++ {
			if imp.Screen[i] != picture[i] {
				diff++
			}
		}
		if diff > 33 {
			t.Errorf("%d picture bytes differ from the export's picture, want at most the 33 its block covers", diff)
		}
		for i := lastLine; i < len(imp.Screen); i++ {
			if imp.Screen[i] != 0 {
				t.Fatalf("byte %d of the last line is 0x%02X, want it blank", i, imp.Screen[i])
			}
		}
	})

	t.Run("not an export", func(t *testing.T) {
		good := impdrawTestExport(picture, 0, false, inks, nil)
		cases := map[string][]byte{
			"no signature":        func() []byte { b := append([]byte{}, good...); copy(b[6:], " no v2.."); return b }(),
			"truncated":           good[:len(good)-4000],
			"mode out of range":   func() []byte { b := append([]byte{}, good...); b[0x14] = 0x11; return b }(),
			"plus flag unknown":   func() []byte { b := append([]byte{}, good...); b[0x3C] = 2; return b }(),
			"geometry not 96x272": func() []byte { b := append([]byte{}, good...); b[0x22] = 0x19; return b }(),
			"palette not letters": func() []byte { b := append([]byte{}, good...); b[0x7D90] = 0x00; return b }(),
		}
		for name, payload := range cases {
			if _, ok := LoadIMPDrawExport(payload); ok {
				t.Errorf("%s: accepted as an iMPdraw v2 export", name)
			}
		}
	})
}

// checkIMPDrawSetScreen verifies the dump an export yields: the picture behind
// the one-line shift, with the ModePal block at the overscan slot and the last
// line blank (the export does not store it).
func checkIMPDrawSetScreen(t *testing.T, screen, picture, modePal []byte) {
	t.Helper()
	if len(screen) != len(picture) {
		t.Fatalf("screen is %d bytes, want %d", len(screen), len(picture))
	}
	cols, lines := cpc.OverscanCols, cpc.OverscanLines
	lastLine := cpc.CpcAddress(lines-1, cols, lines)
	block := cpc.OverscanModePalOffset

	for i := 0; i < len(screen); i++ {
		switch {
		case i >= lastLine:
			if screen[i] != 0 {
				t.Fatalf("byte %d of the last line is 0x%02X, want it blank (the export does not store it)", i, screen[i])
			}
		case i >= block && i < block+len(modePal):
			if got, want := screen[i], modePal[i-block]; got != want {
				t.Fatalf("ModePal byte %d = 0x%02X, want 0x%02X", i-block, got, want)
			}
		case screen[i] != picture[i]:
			t.Fatalf("picture byte %d = 0x%02X, want 0x%02X (the shift of one line must undo the export's)", i, screen[i], picture[i])
		}
	}
	if !bytes.Equal(screen[block:block+len(modePal)], modePal) {
		t.Errorf("ModePal block at 0x%X differs from the one the export carries", block)
	}
}
