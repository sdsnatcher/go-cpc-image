package fileio

// ScreenFormat names the container a screen was read from. It is what a message
// calls the file, and what tells the callers that a payload is not simply the
// dump it looks like.
type ScreenFormat int

const (
	// ScreenRaw is a payload that is the screen itself: the dump, with its
	// palette block inside it — or without one, when the palette lives in a
	// separate .pal/.kit.
	ScreenRaw ScreenFormat = iota
	// ScreenIMPDraw is a fullscreen picture saved by iMPdraw v2: a BASIC program
	// that displays it, which ReadScreen unwraps into the dump it holds.
	ScreenIMPDraw
)

// String names the format the way a message reads it.
func (f ScreenFormat) String() string {
	switch f {
	case ScreenIMPDraw:
		return "iMPdraw v2 export"
	}
	return "raw screen dump"
}

// ScreenInfo is what a container says about the screen inside it.
type ScreenInfo struct {
	Mode      int  // screen mode the file names
	ModeKnown bool // whether Mode was named: a raw dump usually does not
	CpcPlus   bool // CPC Plus picture and palette
}

// ReadScreen returns the screen dump payload holds together with the format it
// came from. A payload that is no container this package knows is the dump
// itself; an iMPdraw v2 export is unwrapped, its palette block included, so
// convert, pack and unpack all see the same screen whichever file it came out
// of. Reading is all this tool does with these containers — nothing writes one.
func ReadScreen(payload []byte) (screen []byte, format ScreenFormat, info ScreenInfo) {
	if imp, ok := LoadIMPDrawExport(payload); ok {
		return imp.Screen, ScreenIMPDraw, ScreenInfo{Mode: imp.Mode, ModeKnown: true, CpcPlus: imp.CpcPlus}
	}
	return payload, ScreenRaw, ScreenInfo{}
}
