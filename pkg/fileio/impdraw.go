// Package fileio provides CPC file format I/O operations including SCR files with AMSDOS headers.
package fileio

import (
	"bytes"

	"github.com/ikari-pl/go-cpc-image/pkg/cpc"
)

// Layout of a fullscreen picture saved by iMPdraw v2 ("i2"), the CPC drawing
// program by AsT/iMPact (impdraw.wikidot.com). The program writes the picture as
// a BASIC program of 32k that displays it — `10 ' iMP v2` and
// `20 Mode x:call &1ad` — so the file is headed by an AMSDOS header that loads it
// at impdrawLoadAddress and every offset below is an address of that program's
// own memory map. The addresses are the author's specification
// (impdraw.wikidot.com/le-format-impdraw-v2):
//
//	&0170..&01FF  boot section: the BASIC lines, then the fields read here
//	&0184         mode: 0x0E = mode 0, 0x0F = mode 1, 0x10 = mode 2
//	&018D..&0196  CRTC register/value pairs, 1=&30 (48 chars = 96 bytes a line)
//	              and 6=&22 (34 rows = 272 lines) for a fullscreen picture
//	&01AC         1 = CPC Plus, 0 = classic CPC
//	&0200..&7EFF  the picture
//	&0801..&0821  the 33-byte CPC Plus palette block, inside the picture area
//	&7F00..&7F0F  the classic palette: 16 pen inks, one CpcVGA letter each
//
// The picture sits one line below the start of its region: the first line of
// &0200 belongs to the boot section, not to the picture. That detail is not in
// the specification — it was checked row by row against an emulator capture of
// KARMA.SCR, the sample this reader was written for (92% of its pixels land on
// the same pen with the shift, 42% without).
const (
	impdrawLoadAddress    = 0x0170
	impdrawSignatureAddr  = 0x0176 // " iMP v2", the REM text of the first BASIC line
	impdrawModeAddr       = 0x0184
	impdrawCrtcAddr       = 0x018D
	impdrawPlusFlagAddr   = 0x01AC
	impdrawImageAddr      = 0x0200
	impdrawPlusPalAddr    = 0x0801
	impdrawClassicPalAddr = 0x7F00

	// iMPdrawSignature marks a saved fullscreen picture: the REM of its first
	// BASIC line, which no other CPC file carries there.
	iMPdrawSignature = "iMP v2"
)

// impdrawFileOffset turns an address of the program's memory map into an offset
// in the file's payload (the bytes behind the AMSDOS header).
func impdrawFileOffset(addr int) int { return addr - impdrawLoadAddress }

// IMPDrawExport is the screen an iMPdraw v2 export carries.
type IMPDrawExport struct {
	// Screen is the 96x272 dump of the picture, with its ModePal block written
	// at cpc.OverscanModePalOffset — the slot this package's own overscan saves
	// use — so the renderer, --palette and the packers need no special case.
	Screen []byte
	// Mode is the screen mode the export names (0, 1 or 2).
	Mode int
	// CpcPlus reports whether the picture and its palette are CPC Plus ones.
	CpcPlus bool
}

// LoadIMPDrawExport reads the fullscreen picture an iMPdraw v2 export holds, and
// reports whether payload is one. It understands the fullscreen saves (96x272)
// the program writes for every CPC screen mode; a file whose boot section names
// another geometry, mode or palette kind is not taken for one, so a caller can
// say what it is instead of rendering a shifted picture.
func LoadIMPDrawExport(payload []byte) (*IMPDrawExport, bool) {
	if len(payload) < impdrawFileOffset(impdrawImageAddr)+cpc.BitmapSize(cpc.OverscanCols, cpc.OverscanLines) {
		return nil, false
	}
	sig := impdrawFileOffset(impdrawSignatureAddr)
	if !bytes.Contains(payload[sig:sig+32], []byte(iMPdrawSignature)) {
		return nil, false
	}

	// Mode: the export stores it as a BASIC digit code, one value per mode.
	var mode int
	switch payload[impdrawFileOffset(impdrawModeAddr)] {
	case 0x0E:
		mode = 0
	case 0x0F:
		mode = 1
	case 0x10:
		mode = 2
	default:
		return nil, false
	}

	// Geometry: the CRTC table names it — R1 characters a line, R6 rows.
	crtc := payload[impdrawFileOffset(impdrawCrtcAddr):]
	if crtc[0] != 0x01 || int(crtc[1])*2 != cpc.OverscanCols ||
		crtc[4] != 0x06 || int(crtc[5])*8 != cpc.OverscanLines {
		return nil, false
	}

	var plus bool
	switch payload[impdrawFileOffset(impdrawPlusFlagAddr)] {
	case 0:
	case 1:
		plus = true
	default:
		return nil, false
	}

	// Palette: a CPC Plus block inside the picture area, or 16 ink letters at
	// &7F00 for a classic screen.
	var modePal []byte
	if plus {
		at := impdrawFileOffset(impdrawPlusPalAddr)
		if at+33 > len(payload) {
			return nil, false
		}
		block := payload[at : at+33]
		if block[0]&0x80 == 0 {
			return nil, false
		}
		modePal = make([]byte, 33)
		copy(modePal, block)
		modePal[0] = 0x8C | byte(mode)
	} else {
		at := impdrawFileOffset(impdrawClassicPalAddr)
		if at+16 > len(payload) {
			return nil, false
		}
		modePal = make([]byte, 17)
		modePal[0] = byte(mode)
		for i, ch := range payload[at : at+16] {
			ink := bytes.IndexByte([]byte(CpcVGA), ch)
			if ink < 0 {
				return nil, false
			}
			modePal[1+i] = byte(ink)
		}
	}

	screen := impdrawPicture(payload)
	return &IMPDrawExport{
		Screen:  cpc.EmbedModePalAt(screen, cpc.OverscanModePalOffset, modePal),
		Mode:    mode,
		CpcPlus: plus,
	}, true
}

// impdrawPicture lifts the picture out of the payload and moves it up by one
// line: the export stores it starting one line below &0200, and a screen dump
// has its first picture line first. The line that moves off the top is the boot
// section's. The one the display would show at the bottom is not stored in the
// export at all — an emulator capture of KARMA.SCR shows the display's own wrap
// pattern there, not picture bytes — so it is left blank rather than filled with
// whatever the address wrap would read (271 of the 272 lines match the capture
// pixel for pixel; only that last one does not).
func impdrawPicture(payload []byte) []byte {
	cols, lines := cpc.OverscanCols, cpc.OverscanLines
	at := impdrawFileOffset(impdrawImageAddr)
	src := payload[at : at+cpc.BitmapSize(cols, lines)]

	out := make([]byte, len(src))
	for line := 0; line < lines-1; line++ {
		from := cpc.CpcAddress(line+1, cols, lines)
		to := cpc.CpcAddress(line, cols, lines)
		if from+cols > len(src) || to+cols > len(out) {
			continue
		}
		copy(out[to:to+cols], src[from:from+cols])
	}
	return out
}
