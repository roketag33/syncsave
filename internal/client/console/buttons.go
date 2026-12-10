package console

// Button is a physical button, named by its position on the pad as evdev
// names them (BTN_SOUTH is the bottom face button).
type Button int

// Buttons.
const (
	ButtonNone Button = iota
	ButtonSouth
	ButtonEast
	ButtonNorth
	ButtonWest
	ButtonUp
	ButtonDown
	ButtonLeft
	ButtonRight
	ButtonMenu
)

// Action is what a button does in the application.
type Action int

// Actions.
const (
	ActionNone Action = iota
	ActionConfirm
	ActionBack
	ActionNewCode
	ActionUp
	ActionDown
	ActionQuit
)

// ActionOf maps a button to its action in a layout. On the "nintendo"
// layout (the default) A is the right button, B the bottom one and X the
// top one; on "xbox" A is the bottom button, B the right one and Y the top
// one. The top button asks for a new pairing code; Menu quits.
func ActionOf(layout string, b Button) Action {
	switch b {
	case ButtonUp:
		return ActionUp
	case ButtonDown:
		return ActionDown
	case ButtonMenu:
		return ActionQuit
	}
	if layout == LayoutXbox {
		switch b {
		case ButtonSouth:
			return ActionConfirm
		case ButtonEast:
			return ActionBack
		case ButtonNorth:
			return ActionNewCode
		}
		return ActionNone
	}
	switch b {
	case ButtonEast:
		return ActionConfirm
	case ButtonSouth:
		return ActionBack
	case ButtonNorth:
		return ActionNewCode
	}
	return ActionNone
}

// Label is the glyph of the button of an action, as printed on the pad, for
// the help bar (E06-REQ-30).
func Label(layout string, a Action) string {
	switch a {
	case ActionConfirm:
		return "A"
	case ActionBack:
		return "B"
	case ActionNewCode:
		if layout == LayoutXbox {
			return "Y"
		}
		return "X"
	case ActionUp:
		return "↑"
	case ActionDown:
		return "↓"
	case ActionQuit:
		return "Menu"
	}
	return ""
}
