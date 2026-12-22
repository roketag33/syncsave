package mobile

import (
	"errors"
	"testing"
)

// A write needs the state of the emulator, and an unknown state counts as
// running (E10-REQ-37).
func TestWriteNeedsTheEmulator(t *testing.T) {
	s := NewSaves(listed{"a.srm"})
	if _, err := s.Write(&Save{Dir: "/", File: "a.srm"}, &WriteRequest{}, nil); err == nil {
		t.Error("a write without an emulator is accepted")
	}
	res, err := s.Write(&Save{Dir: "/", File: "a.srm"}, &WriteRequest{}, unknown{})
	if err != nil || res.Written || res.Reason != ReasonEmulatorRunning {
		t.Errorf("Write = %+v, %v", res, err)
	}
}

type unknown struct{}

func (unknown) MayRun() (bool, error) { return false, errors.New("unknown") }
