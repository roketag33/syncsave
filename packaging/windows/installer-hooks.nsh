; NSIS hooks of the installer of the SyncSave desktop application (story
; 4.1), included by Tauri's installer.nsi through the setting
; bundle.windows.nsis.installerHooks of packaging/windows/tauri.windows.json.
; The installer runs for the current user, without elevation (E04-REQ-23).
;
; - NSIS_HOOK_PREINSTALL and NSIS_HOOK_PREUNINSTALL stop the Daemon of this
;   user (syncsave.exe, installed next to the application as a Tauri
;   externalBin) so that its file can be replaced or removed: Tauri stops
;   the application itself, not the Daemon. Tauri's CheckIfAppIsRunning
;   macro does it for the current user only: silently with /S, after asking
;   otherwise, and it aborts rather than leave a half-removed install when
;   the Daemon cannot be stopped. The Daemon writes its state through a
;   temporary file and a rename: being stopped loses nothing.
; - NSIS_HOOK_POSTINSTALL makes the application start with the session of
;   the user (E04-REQ-26): a value of the Run key of HKCU naming the
;   installed application. NSIS_HOOK_POSTUNINSTALL removes that value.
; - E04-REQ-27, INV-3: these hooks never name, change nor remove the state
;   folder of the Daemon nor any save folder; the uninstaller removes only
;   the files it installed.
;
; [HYPOTHÈSE : OQ-31] No publisher identity is set: Tauri derives the
; publisher from the identifier until the user chooses one.
; [HYPOTHÈSE : the setting to turn the session start off comes with story
; 4.6] Until then, every install writes the Run value.

!define SYNCSAVE_RUN_KEY "Software\Microsoft\Windows\CurrentVersion\Run"
!define SYNCSAVE_RUN_VALUE "SyncSave"
!define SYNCSAVE_DAEMON_EXE "syncsave.exe"
!define SYNCSAVE_DAEMON_NAME "SyncSave Daemon"

; Each hook inserts CheckIfAppIsRunning itself, as Tauri documents it, then
; leaves Windows the time to release the file of a stopped Daemon.
!macro NSIS_HOOK_PREINSTALL
  !insertmacro CheckIfAppIsRunning "${SYNCSAVE_DAEMON_EXE}" "${SYNCSAVE_DAEMON_NAME}"
  Sleep 1000
!macroend

!macro NSIS_HOOK_POSTINSTALL
  !ifndef MAINBINARYNAME
    !error "installer-hooks.nsh: Tauri's installer.nsi no longer defines MAINBINARYNAME"
  !endif
  ; The quoted path of the installed application, which starts the Daemon.
  WriteRegStr HKCU "${SYNCSAVE_RUN_KEY}" "${SYNCSAVE_RUN_VALUE}" '"$INSTDIR\${MAINBINARYNAME}.exe"'
!macroend

!macro NSIS_HOOK_PREUNINSTALL
  !insertmacro CheckIfAppIsRunning "${SYNCSAVE_DAEMON_EXE}" "${SYNCSAVE_DAEMON_NAME}"
  Sleep 1000
!macroend

!macro NSIS_HOOK_POSTUNINSTALL
  DeleteRegValue HKCU "${SYNCSAVE_RUN_KEY}" "${SYNCSAVE_RUN_VALUE}"
!macroend
