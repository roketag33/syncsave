// Package imkvdb reads the save data index of the Ryujinx forks
// (E03-REQ-20, story 3.2). Ryujinx and its forks keep every save in
// bis/user/save/<SaveDataId>/0, where the SaveDataId is an id of the device;
// only the index imkvdb.arc ties it to a TitleID and a profile.
//
// The package only decodes bytes: it never opens, creates, changes nor
// removes the index (E03-REQ-21, OQ-18). The format comes from the spike of
// the plan of story 3.2 (Switchbrew, Atmosphère, Ryubing and Eden sources):
// little-endian; a header of 0xC bytes ("IMKV", a reserved u32, the u32
// number of entries); then each entry: "IMEN", the u32 size of its key, the
// u32 size of its value, the key (a SaveDataAttribute of 0x40 bytes) and the
// value (a SaveDataExtraData head of 0x40 bytes); no padding. The file is
// exactly 12 + n×(12+0x40+0x40) bytes long, which Eden also requires.
package imkvdb

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// IndexPath is the path of the index under the root of a fork, '/'
// separated. It lies in bis/system, on the deny list of the Core (INV-2):
// it is read, never part of a Version.
const IndexPath = "bis/system/save/8000000000000000/0/imkvdb.arc"

// MaxIndexBytes bounds the size of an index the Daemon reads: past it the
// index is unreadable.
const MaxIndexBytes = 16 << 20

// Errors of Parse.
var (
	// ErrTruncated: the index ends before its header or an entry does.
	ErrTruncated = errors.New("imkvdb: truncated index")
	// ErrUnknownFormat: a magic, a key or value size, or the length of the
	// index is not the one of the known format.
	ErrUnknownFormat = errors.New("imkvdb: unknown index format")
)

// Values of the fields of an account save.
const (
	// TypeAccount is the SaveDataType of a save of a user account.
	TypeAccount = 1
	// RankPrimary is the primary SaveDataRank.
	RankPrimary = 0
	// SpaceUser is the SaveDataSpaceId of the user partition.
	SpaceUser = 1
)

// Sizes of the format.
const (
	HeaderSize      = 0xC
	EntryHeaderSize = 0xC
	// KeySize and ValueSize are the only sizes of a key and a value.
	KeySize   = 0x40
	ValueSize = 0x40
)

// Magics of the header and of an entry.
const (
	IndexMagic = "IMKV"
	EntryMagic = "IMEN"
)

// SaveEntry is one entry of the index: its key (SaveDataAttribute) and the
// fields of its value that the Daemon reads.
type SaveEntry struct {
	// ProgramID is the TitleID of the game.
	ProgramID uint64
	// UserHigh and UserLow are the two halves of the UserId (the profile).
	UserHigh, UserLow uint64
	StaticSaveDataID  uint64
	Type              uint8
	Rank              uint8
	Index             uint16
	// SaveDataID names the folder of the save under bis/user/save.
	SaveDataID uint64
	SpaceID    uint8
}

// AccountSave reports whether e is the primary save of a game for a user
// account in the user partition: the only saves the Daemon synchronises.
func (e SaveEntry) AccountSave() bool {
	return e.Type == TypeAccount && e.Rank == RankPrimary && e.Index == 0 && e.SpaceID == SpaceUser && e.StaticSaveDataID == 0
}

// Parse decodes an index. It returns every entry, of every type; an index
// of zero entries is valid.
func Parse(data []byte) ([]SaveEntry, error) {
	if len(data) < HeaderSize {
		return nil, ErrTruncated
	}
	if string(data[0:4]) != IndexMagic {
		return nil, ErrUnknownFormat
	}
	count := binary.LittleEndian.Uint32(data[8:12])
	rest := data[HeaderSize:]
	// No allocation follows the count: a count far above what the data can
	// hold ends in ErrTruncated.
	var out []SaveEntry
	for i := uint32(0); i < count; i++ {
		if len(rest) < EntryHeaderSize {
			return nil, ErrTruncated
		}
		if string(rest[0:4]) != EntryMagic {
			return nil, ErrUnknownFormat
		}
		keySize := binary.LittleEndian.Uint32(rest[4:8])
		valueSize := binary.LittleEndian.Uint32(rest[8:12])
		if keySize != KeySize || valueSize != ValueSize {
			return nil, ErrUnknownFormat
		}
		rest = rest[EntryHeaderSize:]
		if len(rest) < KeySize+ValueSize {
			return nil, ErrTruncated
		}
		key, value := rest[:KeySize], rest[KeySize:KeySize+ValueSize]
		out = append(out, SaveEntry{
			ProgramID:        binary.LittleEndian.Uint64(key[0x00:]),
			UserHigh:         binary.LittleEndian.Uint64(key[0x08:]),
			UserLow:          binary.LittleEndian.Uint64(key[0x10:]),
			StaticSaveDataID: binary.LittleEndian.Uint64(key[0x18:]),
			Type:             key[0x20],
			Rank:             key[0x21],
			Index:            binary.LittleEndian.Uint16(key[0x22:]),
			SaveDataID:       binary.LittleEndian.Uint64(value[0x00:]),
			SpaceID:          value[0x18],
		})
		rest = rest[KeySize+ValueSize:]
	}
	if len(rest) != 0 {
		// More bytes than the entries announced.
		return nil, ErrUnknownFormat
	}
	return out, nil
}

// Profile returns the profile folder name Ryujinx gives a UserId: the high
// half then the low half, 32 lower-case hex digits (the default profile is
// 00000000000000010000000000000000).
func Profile(high, low uint64) string { return fmt.Sprintf("%016x%016x", high, low) }

// Title returns the canonical TitleID of a ProgramId: 16 upper-case hex
// digits.
func Title(programID uint64) string { return fmt.Sprintf("%016X", programID) }

// SaveDataDir returns the folder name of a SaveDataId under bis/user/save:
// 16 lower-case hex digits.
func SaveDataDir(id uint64) string { return fmt.Sprintf("%016x", id) }
