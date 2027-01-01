//go:build updatetest && windows

package updatetest

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	createWindow     = user32.NewProc("CreateWindowExW")
	getMessage       = user32.NewProc("GetMessageW")
	dispatchMessage  = user32.NewProc("DispatchMessageW")
	isWindow         = user32.NewProc("IsWindow")
	postMessage      = user32.NewProc("PostMessageW")
	setForeground    = user32.NewProc("SetForegroundWindow")
	getWindowRect    = user32.NewProc("GetWindowRect")
	getWindowLong    = user32.NewProc("GetWindowLongPtrW")
	findWindow       = user32.NewProc("FindWindowW")
	keybdEvent       = user32.NewProc("keybd_event")
	fakeEmulators    = []string{"eden", "melonDS"}
	enterKey, closes = uintptr(0x0d), uintptr(0x0010) // VK_RETURN, WM_CLOSE
)

// init: under the name of an emulator, this program is one: a window, which
// asks for nothing, and the end when it is closed.
func init() {
	self, err := os.Executable()
	if err != nil {
		return
	}
	for _, name := range fakeEmulators {
		if strings.EqualFold(filepath.Base(self), name+".exe") {
			emulate()
			os.Exit(0)
		}
	}
}

func emulate() {
	runtime.LockOSThread()
	time.Sleep(time.Second) // as one that loads
	class, title := windows.StringToUTF16Ptr("EDIT"), windows.StringToUTF16Ptr("game")
	const overlappedVisible = 0x00cf0000 | 0x10000000
	window, _, _ := createWindow.Call(0, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(title)), overlappedVisible,
		80, 80, 900, 600, 0, 0, 0, 0)
	if window == 0 {
		os.Exit(1)
	}
	var message [64]byte
	for {
		if on, _, _ := isWindow.Call(window); on == 0 {
			return
		}
		if more, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0); int32(more) <= 0 {
			return
		}
		_, _, _ = dispatchMessage.Call(uintptr(unsafe.Pointer(&message)))
	}
}

// visible gives the windows of a process that a player sees: shown, with a
// size, and not the tool windows Tauri keeps for its messages.
func visible(pid int) []windows.HWND {
	var found []windows.HWND
	callback := windows.NewCallback(func(w windows.HWND, _ uintptr) uintptr {
		var owner uint32
		_, _ = windows.GetWindowThreadProcessId(w, &owner)
		if int(owner) != pid || !windows.IsWindowVisible(w) {
			return 1
		}
		const exStyle, toolWindow = -20, 0x80
		index := exStyle
		if style, _, _ := getWindowLong.Call(uintptr(w), uintptr(index)); style&toolWindow != 0 {
			return 1
		}
		var area [4]int32
		_, _, _ = getWindowRect.Call(uintptr(w), uintptr(unsafe.Pointer(&area)))
		if area[2] > area[0] && area[3] > area[1] {
			found = append(found, w)
		}
		return 1
	})
	_ = windows.EnumWindows(callback, nil)
	return found
}

type winDesk struct {
	t   *testing.T
	in  installed
	app int
	dir string
}

func (k *winDesk) exe(emulator string) string { return filepath.Join(k.dir, emulator+".exe") }

func (k *winDesk) windows() (int, error) { return len(visible(k.app)), nil }

func (k *winDesk) views() (int, error) {
	out, err := powershell("@(Get-CimInstance Win32_Process -Filter \"Name = 'msedgewebview2.exe' AND ParentProcessId = " +
		strconv.Itoa(k.app) + "\").Count")
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(out)
}

func (k *winDesk) rests() bool { return true }

func (k *winDesk) inFront(emulator string) error {
	var front uint32
	_, _ = windows.GetWindowThreadProcessId(windows.GetForegroundWindow(), &front)
	if emulator == "" {
		if int(front) != k.app {
			return fmt.Errorf("the process %d is in front, not SyncSave (%d)", front, k.app)
		}
		return nil
	}
	p, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, front)
	if err != nil {
		return fmt.Errorf("the process %d is in front: %w", front, err)
	}
	defer windows.CloseHandle(p)
	name := make([]uint16, 1024)
	size := uint32(len(name))
	if err := windows.QueryFullProcessImageName(p, 0, &name[0], &size); err != nil {
		return err
	}
	if exe := windows.UTF16ToString(name); !strings.EqualFold(filepath.Base(exe), emulator+".exe") {
		return fmt.Errorf("in front: %s", filepath.Base(exe))
	}
	return nil
}

func (k *winDesk) cpu() time.Duration {
	k.t.Helper()
	p, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(k.app))
	if err != nil {
		k.t.Fatal(err)
	}
	defer windows.CloseHandle(p)
	var created, ended, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(p, &created, &ended, &kernel, &user); err != nil {
		k.t.Fatal(err)
	}
	ticks := func(f windows.Filetime) int64 { return int64(f.HighDateTime)<<32 | int64(f.LowDateTime) }
	return time.Duration((ticks(kernel) + ticks(user)) * 100)
}

func keys(down ...uintptr) {
	for _, key := range down {
		_, _, _ = keybdEvent.Call(key, 0, 0, 0)
	}
	for i := len(down) - 1; i >= 0; i-- {
		_, _, _ = keybdEvent.Call(down[i], 0, 2, 0)
	}
}

func (k *winDesk) enter() { keys(enterKey) }

// openWindow: a second start shows the window of the first. What the test
// starts has no right to the front: the player's click gives it.
func (k *winDesk) openWindow() {
	k.t.Helper()
	if err := exec.Command(k.in.app).Run(); err != nil {
		k.t.Fatal(err)
	}
	waitFor(k.t, "the window of SyncSave", time.Minute, func() error {
		if found := visible(k.app); len(found) > 0 {
			_, _, _ = setForeground.Call(uintptr(found[0]))
			return nil
		}
		return fmt.Errorf("no window")
	})
}

func (k *winDesk) run(emulator string) {
	k.t.Helper()
	cmd := exec.Command(k.exe(emulator))
	cmd.Dir = k.dir
	if err := cmd.Start(); err != nil {
		k.t.Fatal(err)
	}
	go func() { _ = cmd.Wait() }()
}

func (k *winDesk) close(emulator string) {
	k.t.Helper()
	waitFor(k.t, emulator+" to close", 20*time.Second, func() error {
		p, err := one(k.exe(emulator))
		if err != nil {
			return err
		}
		found := visible(p.ProcessID)
		if len(found) == 0 {
			return fmt.Errorf("no window of %s", emulator)
		}
		_, _, _ = postMessage.Call(uintptr(found[0]), closes, 0, 0)
		return nil
	})
}

func (k *winDesk) picture(name string) {
	dir := os.Getenv("UPDATE_SCREENSHOTS")
	if dir == "" {
		return
	}
	if _, err := powershell("Add-Type -AssemblyName System.Windows.Forms, System.Drawing; " +
		"$s = [Windows.Forms.Screen]::PrimaryScreen.Bounds; $b = New-Object Drawing.Bitmap $s.Width, $s.Height; " +
		"[Drawing.Graphics]::FromImage($b).CopyFromScreen($s.Location, [Drawing.Point]::Empty, $s.Size); " +
		"$b.Save('" + filepath.Join(dir, name+".png") + "')"); err != nil {
		k.t.Logf("no picture %s: %v", name, err)
	}
}

// TestPlayNSIS: "Play" gives the screen and the keyboard to the emulator, the
// window of SyncSave goes, the mark over the game still works, and the window
// comes back when the game ends.
func TestPlayNSIS(t *testing.T) {
	current, _ := versions(t)
	in := install(t, current)
	if err := os.RemoveAll(in.stateDir); err != nil {
		t.Fatal(err)
	}
	k := &winDesk{t: t, in: in, dir: filepath.Join(t.TempDir(), "Mes émulateurs")}
	if err := os.MkdirAll(k.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range fakeEmulators {
		copyFile(t, k.exe(name), self, 0o755)
		t.Cleanup(func() { _ = exec.Command("taskkill", "/F", "/IM", name+".exe").Run() })
	}
	d := newDevice(t, startService(t), in.daemon, in.stateDir)
	in.start(t, "--background")
	d.becomes(t, current, 90*time.Second)
	app, err := one(in.app)
	if err != nil {
		t.Fatal(err)
	}
	k.app = app.ProcessID

	playTest(t, d, k, func() {
		// The shortcut of the mark over the game: its message shows, and takes
		// nothing from the game.
		mark := windows.StringToUTF16Ptr("SyncSaveInGame")
		time.Sleep(3 * time.Second)
		keys(0x11, 0x10, 'S') // Ctrl, Shift
		waitFor(t, "the message over the game", 10*time.Second, func() error {
			if w, _, _ := findWindow.Call(uintptr(unsafe.Pointer(mark)), 0); w == 0 {
				return fmt.Errorf("no message")
			}
			return nil
		})
		if err := k.inFront("eden"); err != nil {
			t.Errorf("under the message: %v", err)
		}
		k.picture("play-2b-mark")
		waitFor(t, "the end of the message", 10*time.Second, func() error {
			if w, _, _ := findWindow.Call(uintptr(unsafe.Pointer(mark)), 0); w != 0 {
				return fmt.Errorf("it still shows")
			}
			return nil
		})
	})
}
