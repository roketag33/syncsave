package console

import "encoding/binary"

// Linux input event types and codes (linux/input-event-codes.h).
const (
	evKey    = 0x01
	evAbs    = 0x03
	absHat0X = 0x10
	absHat0Y = 0x11

	btnSouth     = 0x130
	btnEast      = 0x131
	btnNorth     = 0x133
	btnWest      = 0x134
	btnStart     = 0x13b
	btnMode      = 0x13c
	btnDpadUp    = 0x220
	btnDpadDown  = 0x221
	btnDpadLeft  = 0x222
	btnDpadRight = 0x223
)

// rawEvent is the part of a struct input_event the application reads.
type rawEvent struct {
	Type  uint16
	Code  uint16
	Value int32
}

// decodeEvents decodes the struct input_event of raw, each size bytes: a
// struct timeval (8 bytes on 32-bit ARM, 16 on 64-bit) then type, code and
// value, in the byte order of the machine. A trailing partial event is
// dropped.
func decodeEvents(raw []byte, size int) []rawEvent {
	if size < 8 {
		return nil
	}
	var evs []rawEvent
	for off := 0; off+size <= len(raw); off += size {
		e := raw[off+size-8 : off+size]
		evs = append(evs, rawEvent{
			Type:  binary.NativeEndian.Uint16(e[0:2]),
			Code:  binary.NativeEndian.Uint16(e[2:4]),
			Value: int32(binary.NativeEndian.Uint32(e[4:8])),
		})
	}
	return evs
}

// keyNames are the names of the key overrides of syncsave.conf.
var keyNames = map[string]Button{
	"key_south": ButtonSouth,
	"key_east":  ButtonEast,
	"key_north": ButtonNorth,
	"key_west":  ButtonWest,
	"key_up":    ButtonUp,
	"key_down":  ButtonDown,
	"key_left":  ButtonLeft,
	"key_right": ButtonRight,
	"key_menu":  ButtonMenu,
}

// keyMap maps evdev key codes to buttons: the standard gamepad codes, then
// the overrides of the configuration.
func keyMap(overrides map[string]uint16) map[uint16]Button {
	m := map[uint16]Button{
		btnSouth:     ButtonSouth,
		btnEast:      ButtonEast,
		btnNorth:     ButtonNorth,
		btnWest:      ButtonWest,
		btnDpadUp:    ButtonUp,
		btnDpadDown:  ButtonDown,
		btnDpadLeft:  ButtonLeft,
		btnDpadRight: ButtonRight,
		btnStart:     ButtonMenu,
		btnMode:      ButtonMenu,
	}
	for name, code := range overrides {
		if b, ok := keyNames[name]; ok {
			m[code] = b
		}
	}
	return m
}

// Event is a change of a button: pressed (Down) or released. The zero
// Event (ButtonNone) means that nothing came within the wait.
type Event struct {
	Button Button
	Down   bool
}

// eventOf is the press or the release an evdev event makes (story 6.2: the
// hold of A to choose a version needs the release). A key repeat (value 2)
// means the key is still held: it is no event. A release of the hat of the
// d-pad is no event either: no action needs it.
func eventOf(ev rawEvent, keys map[uint16]Button) (Event, bool) {
	if ev.Type == evKey && ev.Value == 0 {
		if b := keys[ev.Code]; b != ButtonNone {
			return Event{Button: b}, true
		}
		return Event{}, false
	}
	if b := buttonOf(ev, keys); b != ButtonNone {
		return Event{Button: b, Down: true}, true
	}
	return Event{}, false
}

// buttonOf is the button an event presses: a key going down, or the hat of
// the d-pad moving to one side. Releases and repeats press nothing.
func buttonOf(ev rawEvent, keys map[uint16]Button) Button {
	switch ev.Type {
	case evKey:
		if ev.Value == 1 {
			return keys[ev.Code]
		}
	case evAbs:
		switch {
		case ev.Code == absHat0X && ev.Value < 0:
			return ButtonLeft
		case ev.Code == absHat0X && ev.Value > 0:
			return ButtonRight
		case ev.Code == absHat0Y && ev.Value < 0:
			return ButtonUp
		case ev.Code == absHat0Y && ev.Value > 0:
			return ButtonDown
		}
	}
	return ButtonNone
}
