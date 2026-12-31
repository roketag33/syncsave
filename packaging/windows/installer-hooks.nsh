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
;   installed application, unless the player turned the start with the
;   session off in the Settings tab (story 4.6): the application then sets
;   the DWORD AutostartDisabled = 1 under HKCU\Software\SyncSave, and an
;   update keeps the Run value away. NSIS_HOOK_POSTUNINSTALL removes the Run
;   value but keeps that marker: Tauri's installer.nsi (tauri-bundler 2.x,
;   includes/pages/reinstall.nsh) runs the uninstaller of the version in
;   place before installing a new one ("uninstall before installing", the
;   first choice of its reinstall page, and the passive mode) without
;   /UPDATE, so the hook cannot tell that uninstall from the player's own;
;   a marker removed there would let the POSTINSTALL of the new version
;   write the Run value back against the choice of the player. Like the
;   state folder, the choice outlives an uninstall
;   [HYPOTHÈSE : le marqueur AutostartDisabled survit à la désinstallation,
;   comme le dossier d'état ; une réinstallation garde le démarrage coupé].
; - E04-REQ-27, INV-3: these hooks never name, change nor remove the state
;   folder of the Daemon nor any save folder; the uninstaller removes only
;   the files it installed.
;
; [HYPOTHÈSE : OQ-31] No publisher identity is set: Tauri derives the
; publisher from the identifier until the user chooses one.
; [HYPOTHÈSE : désactiver le démarrage sous Windows pose un marqueur que
; l'installateur respecte] (story 4.6).

!define SYNCSAVE_RUN_KEY "Software\Microsoft\Windows\CurrentVersion\Run"
!define SYNCSAVE_RUN_VALUE "SyncSave"
; The marker of the Settings tab (apps/desktop/src-tauri/src/autostart.rs).
!define SYNCSAVE_SETTINGS_KEY "Software\SyncSave"
!define SYNCSAVE_AUTOSTART_OFF "AutostartDisabled"
!define SYNCSAVE_DAEMON_EXE "syncsave.exe"
!define SYNCSAVE_DAEMON_NAME "SyncSave Daemon"

; Restart Manager (RestartManager.h), read by SYNCSAVE_RM_STOP_DAEMON.
; RM_PROCESS_INFO holds no pointer: RM_UNIQUE_PROCESS (a DWORD and a
; FILETIME, 12 bytes, first), two WCHAR arrays (256 and 64) and four
; DWORDs, 668 bytes on x86 as on x64.
!define SYNCSAVE_RM_INFO_SIZE 668
!define SYNCSAVE_RM_MAX 16
!define /math SYNCSAVE_RM_BUFFER_SIZE ${SYNCSAVE_RM_MAX} * ${SYNCSAVE_RM_INFO_SIZE}
!define SYNCSAVE_PROCESS_QUERY_LIMITED_INFORMATION 0x1000

; Tries of 500 ms: 30 s for the Daemon to stop after the Restart Manager
; asked it to, 15 s more after taskkill.
!define SYNCSAVE_WAIT_STOP_TRIES 60
!define SYNCSAVE_WAIT_KILL_TRIES 30

Var SyncSaveTry
Var SyncSaveLocked
Var SyncSaveHandle
Var SyncSaveUser
Var SyncSaveDaemonPath
Var SyncSaveRmList
Var SyncSaveRmStop
Var SyncSaveRmBuffer
Var SyncSaveRmCount
Var SyncSaveRmIndex
Var SyncSaveRmEntry
Var SyncSaveRmOurs
Var SyncSaveRmResult
Var SyncSaveAutostartOff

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

; Waits up to tries x 500 ms for the installed Daemon file to be released.
!macro SYNCSAVE_WAIT_DAEMON_FILE tries
  ${For} $SyncSaveTry 1 ${tries}
    !insertmacro SYNCSAVE_DAEMON_FILE_LOCKED
    ${If} $SyncSaveLocked = 0
      ${ExitFor}
    ${EndIf}
    Sleep 500
  ${Next}
!macroend

; Asks the Restart Manager to stop the processes that run the installed
; Daemon, and those only, and never aborts: the file decides afterwards.
;
; Tauri's CheckIfAppIsRunning is not used for the Daemon. Given a file, it
; shuts down every process that holds it, whatever it is (Explorer reading
; its icon, a scanner, another user's process), and aborts the whole
; install or uninstall, silently with /S, as soon as one holder cannot be
; closed or RmShutdown returns anything but 0, before the hook can wait or
; fall back. A scanner reading the Daemon just started, or a transient error
; of the Restart Manager (ERROR_SEM_TIMEOUT), was enough to leave the
; uninstaller in place, its uninstall entry and the Daemon with it.
;
; Here a first session lists the holders of the file (RmGetList); each
; holder whose image is the installed Daemon (QueryFullProcessImageNameW,
; compared with the long path of the file, case-insensitively) is
; registered by process, with its start time, in a second session, which
; RmShutdown then stops: a console process such as the Daemon receives
; CTRL_C_EVENT, which it handles as an interrupt, and is forced to stop if
; it does not answer (RmForceShutdown). No other holder is touched. Sets
; $SyncSaveRmOurs to the number of Daemon processes registered and
; $SyncSaveRmResult to the result of RmShutdown ("" when not called).
; Saves and restores $0 to $9.
!macro SYNCSAVE_RM_STOP_DAEMON
  StrCpy $SyncSaveRmOurs 0
  StrCpy $SyncSaveRmResult ""
  ${If} ${FileExists} "$INSTDIR\${SYNCSAVE_DAEMON_EXE}"
    Push $0
    Push $1
    Push $2
    Push $3
    Push $4
    Push $5
    Push $6
    Push $7
    Push $8
    Push $9
    StrCpy $SyncSaveDaemonPath "$INSTDIR\${SYNCSAVE_DAEMON_EXE}"
    System::Call 'kernel32::GetLongPathNameW(w "$SyncSaveDaemonPath", w .r7, i ${NSIS_MAX_STRLEN}) i .r9'
    ${If} $9 > 0
    ${AndIf} $9 < ${NSIS_MAX_STRLEN}
      StrCpy $SyncSaveDaemonPath $7
    ${EndIf}
    !insertmacro RestartManager_StartSession $SyncSaveRmList
    ${If} $SyncSaveRmList != ""
      !insertmacro RestartManager_StartSession $SyncSaveRmStop
      ${If} $SyncSaveRmStop != ""
        ; RestartManager_RegisterFile writes its result to $0.
        !insertmacro RestartManager_RegisterFile $SyncSaveRmList "$SyncSaveDaemonPath"
        ${If} $0 = 0
          System::Alloc ${SYNCSAVE_RM_BUFFER_SIZE}
          Pop $SyncSaveRmBuffer
          ${If} $SyncSaveRmBuffer != 0
            System::Call 'RSTRTMGR::RmGetList(i $SyncSaveRmList, *i .r1, *i ${SYNCSAVE_RM_MAX} r2, p $SyncSaveRmBuffer, *i .r3) i .r0'
            ; 0: $2 entries filled. ERROR_MORE_DATA (more than
            ; SYNCSAVE_RM_MAX holders) or an error: none read, the file
            ; and the fallback decide.
            ${If} $0 = 0
              StrCpy $SyncSaveRmCount $2
              StrCpy $SyncSaveRmIndex 0
              ${While} $SyncSaveRmIndex < $SyncSaveRmCount
                IntOp $4 $SyncSaveRmIndex * ${SYNCSAVE_RM_INFO_SIZE}
                IntPtrOp $SyncSaveRmEntry $SyncSaveRmBuffer + $4
                ; RM_UNIQUE_PROCESS.dwProcessId, at offset 0.
                System::Call '*$SyncSaveRmEntry(i .r5)'
                System::Call 'kernel32::OpenProcess(i ${SYNCSAVE_PROCESS_QUERY_LIMITED_INFORMATION}, i 0, i r5) p .r6'
                ${If} $6 <> 0
                  StrCpy $7 ""
                  System::Call 'kernel32::QueryFullProcessImageNameW(p r6, i 0, w .r7, *i ${NSIS_MAX_STRLEN} r8) i .r9'
                  System::Call 'kernel32::CloseHandle(p r6)'
                  ${If} $9 <> 0
                  ${AndIf} $7 == $SyncSaveDaemonPath
                    System::Call 'RSTRTMGR::RmRegisterResources(i $SyncSaveRmStop, i 0, p 0, i 1, p $SyncSaveRmEntry, i 0, p 0) i .r9'
                    ${If} $9 = 0
                      IntOp $SyncSaveRmOurs $SyncSaveRmOurs + 1
                    ${EndIf}
                  ${EndIf}
                ${EndIf}
                IntOp $SyncSaveRmIndex $SyncSaveRmIndex + 1
              ${EndWhile}
            ${EndIf}
            System::Free $SyncSaveRmBuffer
          ${EndIf}
        ${EndIf}
        ${If} $SyncSaveRmOurs > 0
          System::Call 'RSTRTMGR::RmShutdown(i $SyncSaveRmStop, i ${RmForceShutdown}, p 0) i .r0'
          StrCpy $SyncSaveRmResult $0
        ${EndIf}
        !insertmacro RestartManager_EndSession $SyncSaveRmStop
      ${EndIf}
      !insertmacro RestartManager_EndSession $SyncSaveRmList
    ${EndIf}
    Pop $9
    Pop $8
    Pop $7
    Pop $6
    Pop $5
    Pop $4
    Pop $3
    Pop $2
    Pop $1
    Pop $0
  ${EndIf}
!macroend

; Stops the application, then the Daemon installed in $INSTDIR, and waits
; until the file of the Daemon is released.
;
; - The application goes first, through Tauri's CheckIfAppIsRunning with its
;   full path (Tauri calls it again after this hook): it would launch the
;   Daemon again while it runs, and stops the Daemon it launched when it
;   exits. A bare file name matches no process, which is why the
;   uninstaller once left the Daemon running.
; - The Daemon is stopped by SYNCSAVE_RM_STOP_DAEMON, which never aborts;
;   then the hook waits up to 30 s for its file to be released (a
;   graceful stop, a busy runner, a scanner still reading the file).
; - If the file is still held, the Restart Manager could not help (no
;   session, the process of another user): taskkill /F stops the
;   syncsave.exe processes of the current user only, then the hook waits
;   15 s more and aborts rather than leave a half-removed or half-updated
;   install.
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
  !ifmacrondef RestartManager_StartSession
    !error "installer-hooks.nsh: Tauri's installer.nsi no longer includes Win\RestartManager.nsh"
  !endif
  !insertmacro CheckIfAppIsRunning "$INSTDIR\${MAINBINARYNAME}.exe" "${PRODUCTNAME}"
  !insertmacro SYNCSAVE_RM_STOP_DAEMON
  !insertmacro SYNCSAVE_WAIT_DAEMON_FILE ${SYNCSAVE_WAIT_STOP_TRIES}
  ${If} $SyncSaveLocked = 1
    ReadEnvStr $SyncSaveUser USERNAME
    ${If} $SyncSaveUser != ""
      nsExec::Exec '"$SYSDIR\taskkill.exe" /F /IM ${SYNCSAVE_DAEMON_EXE} /FI "USERNAME eq $SyncSaveUser"'
      Pop $SyncSaveHandle ; exit code of taskkill, judged by the file below
      !insertmacro SYNCSAVE_WAIT_DAEMON_FILE ${SYNCSAVE_WAIT_KILL_TRIES}
    ${EndIf}
  ${EndIf}
  ${If} $SyncSaveLocked = 1
    !ifmacrodef WriteErrorToConsole
      ${If} ${Silent}
        !insertmacro WriteErrorToConsole "${SYNCSAVE_DAEMON_NAME} is still running or its file is in use: $INSTDIR\${SYNCSAVE_DAEMON_EXE} (Daemon processes stopped by the Restart Manager: $SyncSaveRmOurs, RmShutdown: $SyncSaveRmResult).$\n"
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
  ; The quoted path of the installed application, which starts the Daemon,
  ; unless the player turned the start with the session off (story 4.6). A
  ; missing marker reads as empty and sets the error flag, cleared here.
  ClearErrors
  ReadRegDWORD $SyncSaveAutostartOff HKCU "${SYNCSAVE_SETTINGS_KEY}" "${SYNCSAVE_AUTOSTART_OFF}"
  ClearErrors
  ${If} $SyncSaveAutostartOff != 1
    WriteRegStr HKCU "${SYNCSAVE_RUN_KEY}" "${SYNCSAVE_RUN_VALUE}" '"$INSTDIR\${MAINBINARYNAME}.exe" --background'
  ${EndIf}
!macroend

!macro NSIS_HOOK_PREUNINSTALL
  !insertmacro SYNCSAVE_STOP_DAEMON
!macroend

!macro NSIS_HOOK_POSTUNINSTALL
  ; The marker SYNCSAVE_AUTOSTART_OFF stays: see the head of this file.
  DeleteRegValue HKCU "${SYNCSAVE_RUN_KEY}" "${SYNCSAVE_RUN_VALUE}"
!macroend
