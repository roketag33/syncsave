//! Windows: the processes by a snapshot, their windows by `EnumWindows`, their
//! end by a handle that only allows to wait for it.

use std::ptr::null_mut;
use std::time::Duration;

use windows_sys::Win32::Foundation::{
    CloseHandle, GetLastError, ERROR_INVALID_PARAMETER, HANDLE, HWND, INVALID_HANDLE_VALUE, LPARAM,
    RECT,
};
use windows_sys::Win32::System::Diagnostics::ToolHelp::{
    CreateToolhelp32Snapshot, Process32FirstW, Process32NextW, PROCESSENTRY32W, TH32CS_SNAPPROCESS,
};
use windows_sys::Win32::System::SystemInformation::GetTickCount64;
use windows_sys::Win32::System::Threading::{
    OpenProcess, WaitForSingleObject, INFINITE, PROCESS_SYNCHRONIZE,
};
use windows_sys::Win32::System::WindowsProgramming::QueryUnbiasedInterruptTime;
use windows_sys::Win32::UI::WindowsAndMessaging::{
    AllowSetForegroundWindow, EnumWindows, GetForegroundWindow, GetSystemMetrics, GetWindow,
    GetWindowLongPtrW, GetWindowRect, GetWindowThreadProcessId, IsWindowVisible,
    SetForegroundWindow, ASFW_ANY, GWL_EXSTYLE, GW_OWNER, SM_SHUTTINGDOWN, WS_EX_TOOLWINDOW,
};

use super::{started, Process};
use crate::play::Seen;

pub const SEES_WINDOWS: bool = true;

/// The processes that run before the emulator. The application is in front, for
/// the player has just pressed "Play": it lets the emulator, which the Daemon
/// starts from behind, take its place.
pub fn before() -> Vec<u32> {
    unsafe { AllowSetForegroundWindow(ASFW_ANY) };
    processes().into_iter().map(|p| p.id).collect()
}

fn processes() -> Vec<Process> {
    let mut all = Vec::new();
    unsafe {
        let list = CreateToolhelp32Snapshot(TH32CS_SNAPPROCESS, 0);
        if list == INVALID_HANDLE_VALUE {
            return all;
        }
        let mut entry = PROCESSENTRY32W {
            dwSize: size_of::<PROCESSENTRY32W>() as u32,
            ..Default::default()
        };
        let mut more = Process32FirstW(list, &mut entry);
        while more != 0 {
            let name = &entry.szExeFile;
            let end = name.iter().position(|c| *c == 0).unwrap_or(name.len());
            all.push(Process {
                id: entry.th32ProcessID,
                parent: entry.th32ParentProcessID,
                name: String::from_utf16_lossy(&name[..end]).to_lowercase(),
            });
            more = Process32NextW(list, &mut entry);
        }
        CloseHandle(list);
    }
    all
}

pub fn look(daemon: &str, before: &[u32], last: Option<u32>) -> Seen {
    let found = started(&processes(), daemon, before, last);
    match found.iter().find(|id| window_of(**id).is_some()) {
        Some(id) => Seen::Shows(*id),
        None => found.first().map_or(Seen::Nothing, |id| Seen::Runs(*id)),
    }
}

struct Search {
    id: u32,
    found: HWND,
}

/// Called by Windows for each window, the front one first; 0 ends it.
unsafe extern "system" fn is_it(window: HWND, search: LPARAM) -> i32 {
    unsafe {
        let search = &mut *(search as *mut Search);
        let mut id = 0;
        GetWindowThreadProcessId(window, &mut id);
        let mut area = RECT::default();
        let shows = id == search.id
            && IsWindowVisible(window) != 0
            && GetWindow(window, GW_OWNER).is_null()
            && GetWindowLongPtrW(window, GWL_EXSTYLE) as u32 & WS_EX_TOOLWINDOW == 0
            && GetWindowRect(window, &mut area) != 0
            && area.right > area.left
            && area.bottom > area.top;
        if shows {
            search.found = window;
        }
        i32::from(!shows)
    }
}

fn window_of(id: u32) -> Option<HWND> {
    let mut search = Search {
        id,
        found: null_mut(),
    };
    unsafe { EnumWindows(Some(is_it), &mut search as *mut Search as LPARAM) };
    (!search.found.is_null()).then_some(search.found)
}

/// Gives the front and the keyboard to the program. Windows lets the
/// application in front do so, and only it: a player who went elsewhere
/// meanwhile is not disturbed.
pub fn to_front(id: u32) {
    unsafe {
        let mut front = 0;
        GetWindowThreadProcessId(GetForegroundWindow(), &mut front);
        if front == id {
            return;
        }
        if let Some(window) = window_of(id) {
            SetForegroundWindow(window);
        }
    }
}

/// A program whose end can be waited for.
pub struct Running(Option<HANDLE>);

// The handle is ours alone, and every thread may use it.
unsafe impl Send for Running {}

impl Running {
    /// `None` when Windows does not let us wait for it.
    pub fn of(id: u32) -> Option<Self> {
        unsafe {
            let handle = OpenProcess(PROCESS_SYNCHRONIZE, 0, id);
            if !handle.is_null() {
                return Some(Running(Some(handle)));
            }
            // No such process: it ended already.
            (GetLastError() == ERROR_INVALID_PARAMETER).then_some(Running(None))
        }
    }

    /// Sleeps until the program ended.
    pub fn wait(&self) {
        if let Some(handle) = self.0 {
            unsafe { WaitForSingleObject(handle, INFINITE) };
        }
    }
}

impl Drop for Running {
    fn drop(&mut self) {
        if let Some(handle) = self.0.take() {
            unsafe { CloseHandle(handle) };
        }
    }
}

/// Whether a program of these names runs, `but` the one that has just ended;
/// `None` without names.
pub fn any_runs(names: &[String], but: u32) -> Option<bool> {
    (!names.is_empty()).then(|| {
        processes()
            .iter()
            .any(|p| p.id != but && names.contains(&p.name))
    })
}

/// How long the device slept since it started.
pub fn slept() -> Duration {
    let mut awake = 0;
    let all = unsafe {
        QueryUnbiasedInterruptTime(&mut awake);
        GetTickCount64()
    };
    // In units of 100 ns.
    Duration::from_millis(all.saturating_sub(awake / 10_000))
}

/// Whether the session of the player ends.
pub fn session_ends() -> bool {
    unsafe { GetSystemMetrics(SM_SHUTTINGDOWN) != 0 }
}
