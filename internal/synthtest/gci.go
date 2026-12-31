package synthtest

import "encoding/binary"

// GCI returns an invented GCI file: the header Dolphin reads (game and maker
// codes, internal name, number of blocks), then the blocks, which start with
// text.
func GCI(game, name string, blocks int, text string) []byte {
	const header, block = 0x40, 0x2000
	out := make([]byte, header+blocks*block)
	copy(out, game)
	copy(out[0x08:0x28], name)
	binary.BigEndian.PutUint16(out[0x38:], uint16(blocks))
	copy(out[header:], text)
	return out
}
