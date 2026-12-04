package fileio

import (
	"bytes"
	"testing"

	"github.com/ikari-pl/go-cpc-image/pkg/cpc"
)

// TestReadScreen pins the format layer that convert, pack and unpack share: a
// plain screen comes back untouched and named as one, and an iMPdraw v2 export
// comes back unwrapped and named for what it is.
func TestReadScreen(t *testing.T) {
	inks := []byte{0, 23, 25, 10, 4, 3, 12, 15, 26, 22, 17, 14, 16, 1, 7, 13}
	dump := impdrawTestPicture()

	screen, format, info := ReadScreen(dump)
	if format != ScreenRaw {
		t.Errorf("a plain dump read as %v, want raw", format)
	}
	if info.ModeKnown || info.CpcPlus {
		t.Errorf("a plain dump reported mode %d (known %v) and Plus %v", info.Mode, info.ModeKnown, info.CpcPlus)
	}
	if format.String() != "raw screen dump" {
		t.Errorf("format name = %q, want %q", format.String(), "raw screen dump")
	}
	if !bytes.Equal(screen, dump) {
		t.Error("ReadScreen changed a plain dump")
	}

	screen, format, info = ReadScreen(impdrawTestExport(dump, 1, false, inks, nil))
	if format != ScreenIMPDraw {
		t.Fatalf("an export read as %v, want iMPdraw", format)
	}
	if format.String() != "iMPdraw v2 export" {
		t.Errorf("format name = %q, want %q", format.String(), "iMPdraw v2 export")
	}
	if !info.ModeKnown || info.Mode != 1 || info.CpcPlus {
		t.Errorf("export reported mode %d (known %v) and Plus %v; want 1, true, false",
			info.Mode, info.ModeKnown, info.CpcPlus)
	}
	if want := cpc.BitmapSize(cpc.OverscanCols, cpc.OverscanLines); len(screen) != want {
		t.Errorf("unwrapped screen is %d bytes, want %d", len(screen), want)
	}
}
