; NSIS hooks of the installer of the SyncSave desktop application (story
; 4.1), included by Tauri's installer.nsi through the setting
; bundle.windows.nsis.installerHooks of packaging/windows/tauri.windows.json.
; The installer runs for the current user, without elevation (E04-REQ-23).
;
; - NSIS_HOOK_PREINSTALL and NSIS_HOOK_PREUNINSTALL stop the application and
;   then the Daemon installed next to it (syncsave.exe, a Tauri externalBin)
;   so that their files can be replaced or removed: Tauri stops the
;   application itself, after the hook, but never the Daemon. See
;   SYNCSAVE_STOP_DAEMON below. The Daemon writes its state through a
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

Var SyncSaveTry
Var SyncSaveLocked
Var SyncSaveHandle
Var SyncSaveUser

; Sets $SyncSaveLocked to 1 while the installed Daemon file cannot be opened
; for writing (a running process maps it), to 0 otherwise or when it is
; absent. Only a file that exists is opened: mode "a" would create it.
!macro SYNCSAVE_DAEMON_FILE_LOCKED
  StrCpy $SyncSaveLocked 0
  ${If} ${FileExists} "$INSTDIR\${SYNCSAVE_DAEMON_EXE}"
    ClearErrors
    FileOpen $SyncSaveHandle "$INSTDIR\${SYNCSAVE_DAEMON_EXE}" a
    ${If} ${Errors}
      StrCpy $SyncSaveLocked 1
    ${Else}
      FileClose $SyncSaveHandle
    ${EndIf}
  ${EndIf}
!macroend

; Waits up to 10 s for the installed Daemon file to be released.
!macro SYNCSAVE_WAIT_DAEMON_FILE
  ${For} $SyncSaveTry 1 20
    !insertmacro SYNCSAVE_DAEMON_FILE_LOCKED
    ${If} $SyncSaveLocked = 0
      ${ExitFor}
    ${EndIf}
    Sleep 500
  ${Next}
!macroend

; Stops the application, then the Daemon installed in $INSTDIR, and waits
; until the file of the Daemon is released.
;
; Tauri 2's CheckIfAppIsRunning (process.nsh of @tauri-apps/cli 2.13) takes
; the full path of an executable: it asks the Restart Manager which processes
; hold that file, then shuts them down (a console process such as the Daemon
; receives CTRL_C_EVENT, which it handles as an interrupt, and is forced to
; stop if it does not answer), silently with /S and after asking otherwise;
; it aborts when a process cannot be stopped (another user's, elevated). A
; bare file name matches no process: the macro then did nothing and the
; Daemon kept running, which is why the uninstaller once left it.
;
; - The application goes first: it would launch the Daemon again while it
;   runs, and stops the Daemon it launched when it exits.
; - The Restart Manager does nothing when its session cannot start. If the
;   file is still held after 10 s, taskkill /F stops the syncsave.exe
;   processes of the current user only, then the hook waits 10 s more and
;   aborts rather than leave a half-removed or half-updated install.
!macro SYNCSAVE_STOP_DAEMON
  !ifndef MAINBINARYNAME
    !error "installer-hooks.nsh: Tauri's installer.nsi no longer defines MAINBINARYNAME"
  !endif
  !ifndef PRODUCTNAME
    !error "installer-hooks.nsh: Tauri's installer.nsi no longer defines PRODUCTNAME"
  !endif
  !ifmacrondef CheckIfAppIsRunning
    !error "installer-hooks.nsh: Tauri's installer.nsi no longer defines CheckIfAppIsRunning"
  !endif
  !insertmacro CheckIfAppIsRunning "$INSTDIR\${MAINBINARYNAME}.exe" "${PRODUCTNAME}"
  !insertmacro CheckIfAppIsRunning "$INSTDIR\${SYNCSAVE_DAEMON_EXE}" "${SYNCSAVE_DAEMON_NAME}"
  !insertmacro SYNCSAVE_WAIT_DAEMON_FILE
  ${If} $SyncSaveLocked = 1
    ReadEnvStr $SyncSaveUser USERNAME
    ${If} $SyncSaveUser != ""
      nsExec::Exec '"$SYSDIR\taskkill.exe" /F /IM ${SYNCSAVE_DAEMON_EXE} /FI "USERNAME eq $SyncSaveUser"'
      Pop $SyncSaveHandle ; exit code of taskkill, judged by the file below
      !insertmacro SYNCSAVE_WAIT_DAEMON_FILE
    ${EndIf}
  ${EndIf}
  ${If} $SyncSaveLocked = 1
    !ifmacrodef WriteErrorToConsole
      ${If} ${Silent}
        !insertmacro WriteErrorToConsole "${SYNCSAVE_DAEMON_NAME} is still running.$\n"
      ${EndIf}
    !endif
    MessageBox MB_ICONSTOP|MB_OK "${SYNCSAVE_DAEMON_NAME} is still running." /SD IDOK
    Abort "${SYNCSAVE_DAEMON_NAME} is still running."
  ${EndIf}
!macroend

!macro NSIS_HOOK_PREINSTALL
  !insertmacro SYNCSAVE_STOP_DAEMON
!macroend

!macro NSIS_HOOK_POSTINSTALL
  !ifndef MAINBINARYNAME
    !error "installer-hooks.nsh: Tauri's installer.nsi no longer defines MAINBINARYNAME"
  !endif
  ; The quoted path of the installed application, which starts the Daemon.
  WriteRegStr HKCU "${SYNCSAVE_RUN_KEY}" "${SYNCSAVE_RUN_VALUE}" '"$INSTDIR\${MAINBINARYNAME}.exe"'
!macroend

!macro NSIS_HOOK_PREUNINSTALL
  !insertmacro SYNCSAVE_STOP_DAEMON
!macroend

!macro NSIS_HOOK_POSTUNINSTALL
  DeleteRegValue HKCU "${SYNCSAVE_RUN_KEY}" "${SYNCSAVE_RUN_VALUE}"
!macroend
