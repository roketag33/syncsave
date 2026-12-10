//go:build linux

package console

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// eventSize is sizeof(struct input_event): a struct timeval, 8 bytes on
// 32-bit ARM and 16 on 64-bit, then type, code and value.
var eventSize = int(unsafe.Sizeof(unix.Timeval{})) + 8

var errInputClosed = errors.New("the console buttons are closed")

// evdevInput reads every /dev/input/event* device, one goroutine each.
type evdevInput struct {
	files []*os.File
	ch    chan Event
	stop  chan struct{}
	once  sync.Once
}

// OpenInput opens every readable /dev/input/event* device. keys overrides
// the evdev codes of the buttons by name (key_south, ..., key_menu).
func OpenInput(keys map[string]uint16) (Input, error) {
	paths, err := filepath.Glob("/dev/input/event*")
	if err != nil {
		return nil, err
	}
	km := keyMap(keys)
	in := &evdevInput{ch: make(chan Event, 32), stop: make(chan struct{})}
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		in.files = append(in.files, f)
	}
	if len(in.files) == 0 {
		return nil, errors.New("no readable input device in /dev/input")
	}
	for _, f := range in.files {
		go in.read(f, km)
	}
	return in, nil
}

func (in *evdevInput) read(f *os.File, km map[uint16]Button) {
	buf := make([]byte, eventSize*64)
	for {
		n, err := f.Read(buf)
		if err != nil {
			return
		}
		for _, ev := range decodeEvents(buf[:n], eventSize) {
			e, ok := eventOf(ev, km)
			if !ok {
				continue
			}
			if !e.Down {
				// A release is never dropped: a hold of A whose release is lost
				// would choose a version the player let go of (CONF-6).
				select {
				case in.ch <- e:
				case <-in.stop:
					return
				}
				continue
			}
			select {
			case in.ch <- e:
			case <-in.stop:
				return
			default: // the application is behind: drop the event
			}
		}
	}
}

// Next returns the next press or release, or the zero Event after wait
// without one.
func (in *evdevInput) Next(ctx context.Context, wait time.Duration) (Event, error) {
	t := time.NewTimer(max(wait, time.Millisecond))
	defer t.Stop()
	select {
	case e := <-in.ch:
		return e, nil
	case <-t.C:
		return Event{}, nil
	case <-ctx.Done():
		return Event{}, ctx.Err()
	case <-in.stop:
		return Event{}, errInputClosed
	}
}

// Close stops the readers and closes the devices.
func (in *evdevInput) Close() error {
	var err error
	in.once.Do(func() {
		close(in.stop)
		for _, f := range in.files {
			if cerr := f.Close(); cerr != nil && err == nil {
				err = cerr
			}
		}
	})
	return err
}
