//! The mark over a real window, on a real Windows desktop (the CI): what
//! Windows says of its window, and what it costs. Nothing here runs elsewhere.
#![cfg(windows)]

mod common;

use std::ptr::{null, null_mut};
use std::sync::atomic::{AtomicUsize, Ordering};
use std::sync::{Arc, Mutex, MutexGuard, PoisonError};
use std::thread;
use std::time::{Duration, Instant};

use syncsave_overlay::draw::Picture;
use syncsave_overlay::rules::Shortcut;
use syncsave_overlay::win::{Overlay, Pace, CLASS};
use syncsave_overlay::{Kind, Link, Play, Settings};
use windows_sys::Win32::Foundation::{FILETIME, HWND, POINT, RECT};
use windows_sys::Win32::Graphics::Gdi::{
    BitBlt, CreateCompatibleBitmap, CreateCompatibleDC, DeleteDC, DeleteObject, GetDC, GetDIBits,
    ReleaseDC, SelectObject, BITMAPINFO, BITMAPINFOHEADER, CAPTUREBLT, DIB_RGB_COLORS, SRCCOPY,
};
use windows_sys::Win32::System::LibraryLoader::GetModuleHandleW;
use windows_sys::Win32::System::Threading::{GetCurrentProcess, GetProcessTimes};
use windows_sys::Win32::UI::Input::KeyboardAndMouse::{
    GetFocus, RegisterHotKey, SendInput, SetFocus, UnregisterHotKey, INPUT, INPUT_0,
    INPUT_KEYBOARD, KEYBDINPUT, KEYEVENTF_KEYUP, MOD_CONTROL, MOD_SHIFT, VK_CONTROL, VK_SHIFT,
};
use windows_sys::Win32::UI::WindowsAndMessaging::{
    CreateWindowExW, DestroyWindow, DispatchMessageW, FindWindowW, GetForegroundWindow,
    GetWindowLongPtrW, GetWindowRect, IsWindowVisible, PeekMessageW, SetForegroundWindow,
    WindowFromPoint, GWL_EXSTYLE, MSG, PM_REMOVE, WS_EX_APPWINDOW, WS_EX_LAYERED, WS_EX_NOACTIVATE,
    WS_EX_TOOLWINDOW, WS_EX_TOPMOST, WS_EX_TRANSPARENT, WS_OVERLAPPEDWINDOW, WS_VISIBLE,
};

/// One desktop, one shortcut: the tests take turns.
static DESKTOP: Mutex<()> = Mutex::new(());

fn desktop() -> MutexGuard<'static, ()> {
    DESKTOP.lock().unwrap_or_else(PoisonError::into_inner)
}

/// A Daemon that knows one emulator: this test.
struct Daemon {
    play: Mutex<Play>,
    answer: Kind,
    takes: Duration,
    sent: AtomicUsize,
    looks: AtomicUsize,
}

impl Link for Daemon {
    fn look(&self) -> Option<Play> {
        self.looks.fetch_add(1, Ordering::SeqCst);
        Some(self.play.lock().unwrap().clone())
    }

    fn send(&self) -> Kind {
        self.sent.fetch_add(1, Ordering::SeqCst);
        thread::sleep(self.takes);
        self.answer
    }
}

fn own_name() -> String {
    let path = std::env::current_exe().unwrap();
    path.file_name().unwrap().to_string_lossy().to_lowercase()
}

fn daemon(answer: Kind, takes: Duration) -> Arc<Daemon> {
    Arc::new(Daemon {
        play: Mutex::new(Play {
            processes: vec![own_name()],
            notice: None,
        }),
        answer,
        takes,
        sent: AtomicUsize::new(0),
        looks: AtomicUsize::new(0),
    })
}

fn pace() -> Pace {
    Pace {
        look: Duration::from_millis(300),
        ..Pace::default()
    }
}

fn settings() -> Settings {
    Settings {
        shortcut: Some(Shortcut::S),
        reminder: true,
        texts: common::texts("fr"),
    }
}

fn wide(text: &str) -> Vec<u16> {
    text.encode_utf16().chain(Some(0)).collect()
}

/// Lets the windows of this test live until `done`, or until `limit`.
fn until(limit: Duration, mut done: impl FnMut() -> bool) -> bool {
    let start = Instant::now();
    loop {
        let mut message = MSG::default();
        while unsafe { PeekMessageW(&mut message, null_mut(), 0, 0, PM_REMOVE) } != 0 {
            unsafe { DispatchMessageW(&message) };
        }
        if done() {
            return true;
        }
        if start.elapsed() >= limit {
            return false;
        }
        thread::sleep(Duration::from_millis(10));
    }
}

/// The window of the game, in front with the focus.
struct Game(HWND);

impl Game {
    fn open() -> Game {
        let (class, title) = (wide("EDIT"), wide("game"));
        let window = unsafe {
            CreateWindowExW(
                0,
                class.as_ptr(),
                title.as_ptr(),
                WS_OVERLAPPEDWINDOW | WS_VISIBLE,
                60,
                60,
                800,
                560,
                null_mut(),
                null_mut(),
                GetModuleHandleW(null()),
                null(),
            )
        };
        assert!(!window.is_null(), "no window on this desktop");
        let front = until(Duration::from_secs(10), || unsafe {
            SetForegroundWindow(window);
            GetForegroundWindow() == window
        });
        assert!(front, "the window of the game does not come to the front");
        unsafe { SetFocus(window) };
        Game(window)
    }
}

impl Drop for Game {
    fn drop(&mut self) {
        unsafe { DestroyWindow(self.0) };
    }
}

/// The window of the mark, when there is one.
fn mark() -> Option<HWND> {
    let class = wide(CLASS);
    let window = unsafe { FindWindowW(class.as_ptr(), null()) };
    (!window.is_null()).then_some(window)
}

fn press_shortcut() {
    let key = |vk: u16, flags: u32| INPUT {
        r#type: INPUT_KEYBOARD,
        Anonymous: INPUT_0 {
            ki: KEYBDINPUT {
                wVk: vk,
                wScan: 0,
                dwFlags: flags,
                time: 0,
                dwExtraInfo: 0,
            },
        },
    };
    let s = Shortcut::S.key() as u16;
    let keys = [
        key(VK_CONTROL, 0),
        key(VK_SHIFT, 0),
        key(s, 0),
        key(s, KEYEVENTF_KEYUP),
        key(VK_SHIFT, KEYEVENTF_KEYUP),
        key(VK_CONTROL, KEYEVENTF_KEYUP),
    ];
    let size = size_of::<INPUT>() as i32;
    let sent = unsafe { SendInput(keys.len() as u32, keys.as_ptr(), size) };
    assert_eq!(sent as usize, keys.len());
}

/// Whether another program could take the shortcut now.
fn shortcut_is_free() -> bool {
    unsafe {
        let with = MOD_CONTROL | MOD_SHIFT;
        let free = RegisterHotKey(null_mut(), 7, with, Shortcut::S.key()) != 0;
        if free {
            UnregisterHotKey(null_mut(), 7);
        }
        free
    }
}

fn wait_for_shortcut(free: bool) -> bool {
    until(Duration::from_secs(10), || shortcut_is_free() == free)
}

/// What the screen shows in `area`.
fn screen(area: RECT) -> Picture {
    let (width, height) = (area.right - area.left, area.bottom - area.top);
    let mut pixels = vec![0u32; (width * height) as usize];
    unsafe {
        let from = GetDC(null_mut());
        let to = CreateCompatibleDC(from);
        let bitmap = CreateCompatibleBitmap(from, width, height);
        let before = SelectObject(to, bitmap);
        let how = SRCCOPY | CAPTUREBLT;
        BitBlt(to, 0, 0, width, height, from, area.left, area.top, how);
        SelectObject(to, before);
        let mut shape = BITMAPINFO {
            bmiHeader: BITMAPINFOHEADER {
                biSize: size_of::<BITMAPINFOHEADER>() as u32,
                biWidth: width,
                biHeight: -height,
                biPlanes: 1,
                biBitCount: 32,
                ..Default::default()
            },
            ..Default::default()
        };
        let bits = pixels.as_mut_ptr().cast();
        GetDIBits(
            to,
            bitmap,
            0,
            height as u32,
            bits,
            &mut shape,
            DIB_RGB_COLORS,
        );
        DeleteObject(bitmap);
        DeleteDC(to);
        ReleaseDC(null_mut(), from);
    }
    for pixel in &mut pixels {
        *pixel |= 0xff00_0000;
    }
    Picture {
        width: width as usize,
        height: height as usize,
        pixels,
    }
}

#[test]
fn the_shortcut_shows_a_message_that_never_disturbs_the_game() {
    let _turn = desktop();
    let daemon = daemon(Kind::Sent, Duration::from_millis(50));
    let overlay = Overlay::with_pace(daemon.clone(), pace());
    let game = Game::open();
    assert!(overlay.set(Some(settings())));
    assert!(wait_for_shortcut(false), "the shortcut is not held in game");
    assert!(!overlay.taken(Shortcut::S), "our own shortcut is not taken");
    assert!(mark().is_none(), "a window before any message");

    press_shortcut();
    assert!(
        until(Duration::from_secs(5), || mark().is_some()),
        "no message after the shortcut"
    );
    let shown = Instant::now();
    let window = mark().unwrap();
    assert_eq!(daemon.sent.load(Ordering::SeqCst), 1);
    assert!(until(Duration::from_secs(1), || unsafe {
        IsWindowVisible(window) != 0
    }));
    unsafe {
        let style = GetWindowLongPtrW(window, GWL_EXSTYLE) as u32;
        for (name, bit) in [
            ("layered", WS_EX_LAYERED),
            ("transparent to clicks", WS_EX_TRANSPARENT),
            ("never active", WS_EX_NOACTIVATE),
            ("out of the task bar and of Alt+Tab", WS_EX_TOOLWINDOW),
            ("above the others", WS_EX_TOPMOST),
        ] {
            assert_ne!(style & bit, 0, "the window is not {name}");
        }
        assert_eq!(style & WS_EX_APPWINDOW, 0);
        assert_eq!(GetForegroundWindow(), game.0, "the game lost the front");
        assert_eq!(GetFocus(), game.0, "the game lost the focus");

        let (mut area, mut around) = (RECT::default(), RECT::default());
        GetWindowRect(window, &mut area);
        GetWindowRect(game.0, &mut around);
        assert!(area.left > around.left && area.top > around.top);
        assert!(area.left < around.left + 60 && area.top < around.top + 90);
        let middle = POINT {
            x: (area.left + area.right) / 2,
            y: (area.top + area.bottom) / 2,
        };
        assert_eq!(
            WindowFromPoint(middle),
            game.0,
            "the click is not the game's"
        );

        thread::sleep(Duration::from_millis(200));
        let seen = screen(area);
        let board = seen.pixels.iter().filter(|p| **p == 0xff0e_2130).count();
        common::write_png("windows-desktop.png", &screen(around), |_, _| 0);
        assert!(
            board > seen.pixels.len() / 4,
            "the message is not on the screen: {board} pixels of its board"
        );
    }
    assert!(
        until(Duration::from_secs(6), || mark().is_none()),
        "the message stays"
    );
    let lasted = shown.elapsed();
    assert!(
        lasted >= Duration::from_millis(2500),
        "gone after {lasted:?}"
    );
    assert!(lasted <= Duration::from_secs(5), "gone after {lasted:?}");
    println!("the message showed for {lasted:?}");

    // Turned off, nothing stays.
    assert!(overlay.set(None));
    assert!(shortcut_is_free());
    assert!(mark().is_none());
}

#[test]
fn a_slow_answer_says_that_it_is_on_its_way() {
    let _turn = desktop();
    let daemon = daemon(Kind::Offline, Duration::from_millis(1500));
    let overlay = Overlay::with_pace(daemon.clone(), pace());
    let _game = Game::open();
    overlay.set(Some(settings()));
    assert!(wait_for_shortcut(false));
    press_shortcut();
    assert!(until(Duration::from_secs(1), || mark().is_some()));
    let first = mark();
    // Pressed again meanwhile: one sending only.
    press_shortcut();
    assert!(
        until(Duration::from_secs(4), || mark().is_some()
            && mark() != first),
        "the answer does not take the place of the first message"
    );
    assert_eq!(daemon.sent.load(Ordering::SeqCst), 1);
}

#[test]
fn a_long_sending_does_not_stay_over_the_game() {
    let _turn = desktop();
    let daemon = daemon(Kind::Sent, Duration::from_millis(3000));
    let short = Pace {
        show: Duration::from_millis(600),
        ..pace()
    };
    let overlay = Overlay::with_pace(daemon.clone(), short);
    let _game = Game::open();
    overlay.set(Some(settings()));
    assert!(wait_for_shortcut(false));
    press_shortcut();
    assert!(until(Duration::from_secs(1), || mark().is_some()));
    assert!(
        until(Duration::from_millis(1600), || mark().is_none()),
        "the message stays over the game while the save leaves"
    );
    assert!(
        until(Duration::from_secs(4), || mark().is_some()),
        "the answer does not show"
    );
    assert_eq!(daemon.sent.load(Ordering::SeqCst), 1);
}

#[test]
fn a_notice_shows_once() {
    let _turn = desktop();
    let daemon = daemon(Kind::Sent, Duration::ZERO);
    let overlay = Overlay::with_pace(daemon.clone(), pace());
    let _game = Game::open();
    overlay.set(Some(settings()));
    assert!(wait_for_shortcut(false));
    daemon.play.lock().unwrap().notice = Some(("a-1".to_owned(), Kind::Silence));
    assert!(until(Duration::from_secs(3), || mark().is_some()));
    assert!(until(Duration::from_secs(5), || mark().is_none()));
    assert!(
        !until(Duration::from_secs(2), || mark().is_some()),
        "the same notice comes back"
    );
}

#[test]
fn the_shortcut_goes_back_when_the_game_leaves_the_front() {
    let _turn = desktop();
    let daemon = daemon(Kind::Sent, Duration::ZERO);
    let overlay = Overlay::with_pace(daemon.clone(), pace());
    let game = Game::open();
    // Another program is in front: an emulator is not.
    daemon.play.lock().unwrap().processes = vec!["another.exe".to_owned()];
    overlay.set(Some(settings()));
    assert!(until(Duration::from_secs(3), || {
        daemon.looks.load(Ordering::SeqCst) > 0
    }));
    thread::sleep(Duration::from_millis(300));
    assert!(shortcut_is_free(), "held without an emulator in front");
    overlay.set(None);

    daemon.play.lock().unwrap().processes = vec![own_name()];
    overlay.set(Some(settings()));
    assert!(wait_for_shortcut(false));
    daemon.play.lock().unwrap().notice = Some(("a-1".to_owned(), Kind::Sent));
    assert!(until(Duration::from_secs(3), || mark().is_some()));
    drop(game);
    assert!(wait_for_shortcut(true), "still held after the game");
    assert!(mark().is_none(), "a message stays after the game");
}

#[test]
fn a_shortcut_held_by_another_program_is_told() {
    let _turn = desktop();
    let daemon = daemon(Kind::Sent, Duration::ZERO);
    let overlay = Overlay::with_pace(daemon.clone(), pace());
    let with = MOD_CONTROL | MOD_SHIFT;
    let held = unsafe { RegisterHotKey(null_mut(), 7, with, Shortcut::S.key()) };
    assert_ne!(held, 0);
    assert!(overlay.taken(Shortcut::S), "off");
    let _game = Game::open();
    overlay.set(Some(settings()));
    assert!(until(Duration::from_secs(3), || {
        daemon.looks.load(Ordering::SeqCst) > 1
    }));
    assert!(overlay.taken(Shortcut::S), "in game");
    // Given back, it is taken at the next look.
    unsafe { UnregisterHotKey(null_mut(), 7) };
    assert!(wait_for_shortcut(false));
    assert!(!overlay.taken(Shortcut::S));
}

/// The time the processor spent on this process.
fn spent() -> Duration {
    let mut times = [FILETIME::default(); 4];
    let [made, ended, kernel, user] = &mut times;
    assert_ne!(
        unsafe { GetProcessTimes(GetCurrentProcess(), made, ended, kernel, user) },
        0
    );
    let ticks = |t: &FILETIME| u64::from(t.dwHighDateTime) << 32 | u64::from(t.dwLowDateTime);
    Duration::from_nanos((ticks(kernel) + ticks(user)) * 100)
}

/// With the real pace, an emulator in front and nothing to say. The Daemon of
/// this test answers at once: the cost of its own answer is not in the figure.
#[test]
fn it_costs_next_to_nothing_while_it_waits() {
    let _turn = desktop();
    let daemon = daemon(Kind::Sent, Duration::ZERO);
    let overlay = Overlay::new(daemon.clone());
    let _game = Game::open();
    overlay.set(Some(settings()));
    assert!(wait_for_shortcut(false));
    let before = spent();
    thread::sleep(Duration::from_secs(32));
    let used = spent() - before;
    let looks = daemon.looks.load(Ordering::SeqCst);
    println!("cost: {used:?} of processor in 32 s of game, {looks} looks at the Daemon");
    assert!(used <= Duration::from_millis(50), "{used:?}");
    assert!((3..=5).contains(&looks), "{looks} looks");

    let start = Instant::now();
    let picture = syncsave_overlay::draw::draw(Kind::Silence, settings().text(Kind::Silence), 240);
    println!(
        "cost: {:?} to draw a message of {} x {} at 250 %",
        start.elapsed(),
        picture.width,
        picture.height
    );
}

/// DIAGNOSIS, not kept: why the shortcut is sometimes not taken at the real
/// pace.
#[test]
fn zz_diagnosis() {
    let _turn = desktop();
    for busy in [false, true] {
        let (mut taken, mut refused, mut unseen) = (0, 0, 0);
        let mut lost = 0;
        for _ in 0..1500 {
            let game = Game::open();
            let daemon = daemon(Kind::Sent, Duration::ZERO);
            let overlay = Overlay::new(daemon.clone());
            overlay.set(Some(settings()));
            let start = Instant::now();
            let mut held = false;
            while !held && start.elapsed() < Duration::from_millis(300) {
                held = if busy {
                    !shortcut_is_free()
                } else {
                    until(Duration::from_millis(300), || !shortcut_is_free())
                };
            }
            if held {
                taken += 1;
            } else {
                if unsafe { GetForegroundWindow() } != game.0 {
                    lost += 1;
                }
                if daemon.looks.load(Ordering::SeqCst) > 1 {
                    refused += 1;
                } else {
                    unseen += 1;
                }
            }
            overlay.set(None);
        }
        println!("DIAGNOSIS: busy {busy}: taken {taken}, game seen but shortcut refused {refused}, game not seen {unseen}, game no longer in front {lost}");
    }
    // The shortcut is busy at the one moment it is asked for.
    let _game = Game::open();
    let daemon = daemon(Kind::Sent, Duration::ZERO);
    let overlay = Overlay::new(daemon.clone());
    let with = MOD_CONTROL | MOD_SHIFT;
    unsafe { RegisterHotKey(null_mut(), 7, with, Shortcut::S.key()) };
    overlay.set(Some(settings()));
    until(Duration::from_secs(5), || {
        daemon.looks.load(Ordering::SeqCst) > 1
    });
    unsafe { UnregisterHotKey(null_mut(), 7) };
    let start = Instant::now();
    let within = wait_for_shortcut(false);
    until(Duration::from_secs(20), || !shortcut_is_free());
    println!(
        "DIAGNOSIS: refused once: taken within the 10 s of the test: {within}; taken after {:?}",
        start.elapsed()
    );
}
