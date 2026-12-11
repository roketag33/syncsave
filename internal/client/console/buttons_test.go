package console

import "testing"

func TestActionOf(t *testing.T) {
	tests := []struct {
		layout string
		b      Button
		want   Action
	}{
		{"nintendo", ButtonEast, ActionConfirm},
		{"nintendo", ButtonSouth, ActionBack},
		{"nintendo", ButtonNorth, ActionNewCode},
		{"nintendo", ButtonWest, ActionNone},
		{"xbox", ButtonSouth, ActionConfirm},
		{"xbox", ButtonEast, ActionBack},
		{"xbox", ButtonNorth, ActionNewCode},
		{"xbox", ButtonWest, ActionNone},
		{"", ButtonEast, ActionConfirm}, // unknown layout: nintendo
		{"nintendo", ButtonUp, ActionUp},
		{"xbox", ButtonDown, ActionDown},
		{"nintendo", ButtonMenu, ActionQuit},
		{"xbox", ButtonMenu, ActionQuit},
		{"nintendo", ButtonLeft, ActionLeft},
		{"xbox", ButtonRight, ActionRight},
		{"xbox", ButtonNone, ActionNone},
	}
	for _, tt := range tests {
		if got := ActionOf(tt.layout, tt.b); got != tt.want {
			t.Errorf("ActionOf(%q, %v) = %v, want %v", tt.layout, tt.b, got, tt.want)
		}
	}
}

func TestLabel(t *testing.T) {
	tests := []struct {
		layout string
		a      Action
		want   string
	}{
		{"nintendo", ActionConfirm, "A"},
		{"xbox", ActionConfirm, "A"},
		{"nintendo", ActionBack, "B"},
		{"xbox", ActionBack, "B"},
		{"nintendo", ActionNewCode, "X"},
		{"xbox", ActionNewCode, "Y"},
		{"nintendo", ActionNone, ""},
	}
	for _, tt := range tests {
		if got := Label(tt.layout, tt.a); got != tt.want {
			t.Errorf("Label(%q, %v) = %q, want %q", tt.layout, tt.a, got, tt.want)
		}
	}
}

// The help bar names the button that asks for a new code: X (BTN_NORTH)
// on the nintendo layout, Y (BTN_NORTH too: the top button of both pads)
// on the xbox layout.
func TestNewCodeLabelMatchesItsButton(t *testing.T) {
	if ActionOf("nintendo", ButtonNorth) != ActionNewCode || Label("nintendo", ActionNewCode) != "X" {
		t.Error("nintendo: the new code is X")
	}
	if ActionOf("xbox", ButtonNorth) != ActionNewCode || Label("xbox", ActionNewCode) != "Y" {
		t.Error("xbox: the new code is Y")
	}
}
