; NSIS hooks of the installer of the SyncSave desktop application (story
; 4.1), included by Tauri's installer.nsi through the setting
; bundle.windows.nsis.installerHooks of packaging/windows/tauri.windows.json.
; The installer runs for the current user, without elevation (E04-REQ-23).
;
; - NSIS_HOOK_PREINSTALL and NSIS_HOOK_PREUNINSTALL stop the application and
;   then the Daemon installed next to it (syncsave.exe, a Tauri externalBin),
;   and set their files aside so that they can be replaced or removed. See
;   SYNCSAVE_STOP below. The Daemon writes its state through a temporary file
;   and a rename: being stopped loses nothing.
; - .onInstFailed puts the version in place back and, for an update, starts it
;   again as it was.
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

; An update that failed once SyncSave was closed: its version, and the minutes
; since Windows started at that time.
!define SYNCSAVE_FAILED_VERSION "UpdateFailedVersion"
!define SYNCSAVE_FAILED_AT "UpdateFailedAt"
; [HYPOTHÈSE : trois heures] Before that, the same version does not close
; SyncSave again unless the player asks. As updateAgain in
; internal/client/daemon/update_offer.go, which the Daemon of 0.4.0 lacks.
!define SYNCSAVE_FAILED_MINUTES 180

!define SYNCSAVE_PROCESS_TERMINATE 0x0001
!define SYNCSAVE_PROCESS_QUERY_LIMITED_INFORMATION 0x1000
!define SYNCSAVE_DELETE 0x00010000

; PROCESSENTRY32W (tlhelp32.h): its size and the offset of szExeFile. The
; identifier of the process is at 8 on both.
!if "${NSIS_PTR_SIZE}" > 4
  !define SYNCSAVE_ENTRY_SIZE 568
  !define SYNCSAVE_ENTRY_NAME 44
!else
  !define SYNCSAVE_ENTRY_SIZE 556
  !define SYNCSAVE_ENTRY_NAME 36
!endif

; Tries of 500 ms: 30 s for the files to be free before anything is closed,
; then as long once SyncSave is closed. The Daemon that launched an update
; starts no synchronisation for 2 minutes (updateLeaving): both fit in.
!define SYNCSAVE_FREE_TRIES 60
; Tries of 250 ms after the Restart Manager, which has a limit of its own.
!define SYNCSAVE_STOP_TRIES 60

; A file that cannot be written stops the install: in silence, NSIS would
; skip it and leave two versions side by side. Asked by hand, the question
; stays, without its "Ignore".
AllowSkipFiles off

; The file name of the application, and the version installed: the defines of
; Tauri come after this file, the hooks set both.
Var SyncSaveApp
Var SyncSaveVersion
; The file the functions below work on, in $INSTDIR.
Var SyncSaveExe
; What SyncSaveProcesses does of the processes it finds: nothing, "stop" or
; "end"; and how many it found.
Var SyncSaveAct
Var SyncSaveCount
Var SyncSaveSession
Var SyncSaveTry
; 1 when a file cannot be renamed now.
Var SyncSaveHeld
; 1 once files are set aside; 1 once SyncSave was told to stop.
Var SyncSaveAside
Var SyncSaveStopped
Var SyncSaveArgs
Var SyncSaveNow
Var SyncSaveAutostartOff

!macro SYNCSAVE_FUNCTIONS un

; Finds the processes that run $INSTDIR\$SyncSaveExe, and those only: their
; image is that file (QueryFullProcessImageNameW), not their name alone.
;
; Tauri's CheckIfAppIsRunning is not used in silence. Given a file, it shuts
; down every process that holds it, whatever it is, and aborts at once, without
; a word, when one of them cannot be closed (an antivirus that reads a new
; file). The application was then closed, and nobody opened it again.
;
; "stop" registers each process, with its start time, in a session of the
; Restart Manager, which ends it: a console process such as the Daemon receives
; CTRL_C_EVENT, which it handles as an interrupt; a process that does not
; answer is forced to stop (RmForceShutdown). "end" terminates it.
Function ${un}SyncSaveProcesses
  System::Store S
  StrCpy $SyncSaveCount 0
  StrCpy $SyncSaveSession ""
  ${If} $SyncSaveAct == "stop"
    !insertmacro RestartManager_StartSession $SyncSaveSession
  ${EndIf}
  StrCpy $R0 "$INSTDIR\$SyncSaveExe"
  System::Call 'kernel32::GetLongPathNameW(w "$R0", w .r7, i ${NSIS_MAX_STRLEN}) i .r9'
  ${If} $9 > 0
  ${AndIf} $9 < ${NSIS_MAX_STRLEN}
    StrCpy $R0 $7
  ${EndIf}
  ; TH32CS_SNAPPROCESS
  System::Call 'kernel32::CreateToolhelp32Snapshot(i 2, i 0) p .r0'
  System::Alloc ${SYNCSAVE_ENTRY_SIZE}
  Pop $1
  System::Call '*$1(i ${SYNCSAVE_ENTRY_SIZE})'
  System::Call 'kernel32::Process32FirstW(p r0, p r1) i .r2'
  ${While} $2 = 1
    IntPtrOp $6 $1 + ${SYNCSAVE_ENTRY_NAME}
    System::Call '*$6(&w260 .r4)'
    ${If} $4 == $SyncSaveExe
      IntPtrOp $6 $1 + 8
      System::Call '*$6(i .r3)'
      StrCpy $R1 ${SYNCSAVE_PROCESS_QUERY_LIMITED_INFORMATION}
      ${If} $SyncSaveAct == "end"
        IntOp $R1 $R1 | ${SYNCSAVE_PROCESS_TERMINATE}
      ${EndIf}
      System::Call 'kernel32::OpenProcess(i $R1, i 0, i r3) p .r5'
      ${If} $5 <> 0
        StrCpy $7 ""
        System::Call 'kernel32::QueryFullProcessImageNameW(p r5, i 0, w .r7, *i ${NSIS_MAX_STRLEN} r8) i .r9'
        ${If} $9 <> 0
        ${AndIf} $7 == $R0
          IntOp $SyncSaveCount $SyncSaveCount + 1
          ${If} $SyncSaveAct == "end"
            System::Call 'kernel32::TerminateProcess(p r5, i 1)'
          ${ElseIf} $SyncSaveSession != ""
            ; RM_UNIQUE_PROCESS (the identifier, then the creation time), and
            ; room for the three other times.
            System::Alloc 36
            Pop $R2
            System::Call '*$R2(i r3)'
            IntPtrOp $R3 $R2 + 4
            IntPtrOp $R4 $R2 + 12
            IntPtrOp $R5 $R2 + 20
            IntPtrOp $R6 $R2 + 28
            System::Call 'kernel32::GetProcessTimes(p r5, p $R3, p $R4, p $R5, p $R6) i .r9'
            ${If} $9 <> 0
              System::Call 'RSTRTMGR::RmRegisterResources(i $SyncSaveSession, i 0, p 0, i 1, p $R2, i 0, p 0) i .r9'
            ${EndIf}
            System::Free $R2
          ${EndIf}
        ${EndIf}
        System::Call 'kernel32::CloseHandle(p r5)'
      ${EndIf}
    ${EndIf}
    System::Call 'kernel32::Process32NextW(p r0, p r1) i .r2'
  ${EndWhile}
  System::Free $1
  System::Call 'kernel32::CloseHandle(p r0)'
  ${If} $SyncSaveSession != ""
    ${If} $SyncSaveCount > 0
      System::Call 'RSTRTMGR::RmShutdown(i $SyncSaveSession, i ${RmForceShutdown}, p 0) i .r9'
    ${EndIf}
    !insertmacro RestartManager_EndSession $SyncSaveSession
  ${EndIf}
  System::Store L
FunctionEnd

; Stops the processes of $SyncSaveExe; $SyncSaveCount is what is left.
Function ${un}SyncSaveStop
  StrCpy $SyncSaveAct "stop"
  Call ${un}SyncSaveProcesses
  Call ${un}SyncSaveWaitStop
  ${If} $SyncSaveCount > 0
    StrCpy $SyncSaveAct "end"
    Call ${un}SyncSaveProcesses
    Call ${un}SyncSaveWaitStop
  ${EndIf}
FunctionEnd

Function ${un}SyncSaveWaitStop
  StrCpy $SyncSaveAct ""
  ${For} $SyncSaveTry 1 ${SYNCSAVE_STOP_TRIES}
    Call ${un}SyncSaveProcesses
    ${If} $SyncSaveCount = 0
      ${ExitFor}
    ${EndIf}
    Sleep 250
  ${Next}
FunctionEnd

; What an install that was cut left: the file set aside comes back when it has
; no successor, and goes otherwise.
Function ${un}SyncSaveSettle
  ${If} ${FileExists} "$INSTDIR\$SyncSaveExe.old"
    ${If} ${FileExists} "$INSTDIR\$SyncSaveExe"
      Delete "$INSTDIR\$SyncSaveExe.old"
    ${Else}
      Rename "$INSTDIR\$SyncSaveExe.old" "$INSTDIR\$SyncSaveExe"
    ${EndIf}
  ${EndIf}
FunctionEnd

; Sets $SyncSaveHeld to 1 when $SyncSaveExe cannot be renamed now. SyncSave
; itself does not prevent it: Windows lets a running program be renamed.
Function ${un}SyncSaveLook
  Call ${un}SyncSaveSettle
  ${If} ${FileExists} "$INSTDIR\$SyncSaveExe.old"
    StrCpy $SyncSaveHeld 1
  ${EndIf}
  ${If} ${FileExists} "$INSTDIR\$SyncSaveExe"
    System::Store S
    ; Shared with everybody (7), OPEN_EXISTING (3).
    System::Call 'kernel32::CreateFileW(w "$INSTDIR\$SyncSaveExe", i ${SYNCSAVE_DELETE}, i 7, p 0, i 3, i 0, p 0) p .r0'
    ${If} $0 = -1
      StrCpy $SyncSaveHeld 1
    ${Else}
      System::Call 'kernel32::CloseHandle(p r0)'
    ${EndIf}
    System::Store L
  ${EndIf}
FunctionEnd

; Waits for both files to be free, while SyncSave goes on.
Function ${un}SyncSaveWaitFree
  ${For} $SyncSaveTry 1 ${SYNCSAVE_FREE_TRIES}
    StrCpy $SyncSaveHeld 0
    StrCpy $SyncSaveExe $SyncSaveApp
    Call ${un}SyncSaveLook
    StrCpy $SyncSaveExe "${SYNCSAVE_DAEMON_EXE}"
    Call ${un}SyncSaveLook
    ${If} $SyncSaveHeld = 0
      ${ExitFor}
    ${EndIf}
    Sleep 500
  ${Next}
FunctionEnd

Function ${un}SyncSaveMove
  ${If} ${FileExists} "$INSTDIR\$SyncSaveExe"
    ClearErrors
    Rename "$INSTDIR\$SyncSaveExe" "$INSTDIR\$SyncSaveExe.old"
    ${If} ${Errors}
      StrCpy $SyncSaveHeld 1
    ${Else}
      StrCpy $SyncSaveAside 1
    ${EndIf}
    ClearErrors
  ${EndIf}
FunctionEnd

; Sets both files aside, or none: $SyncSaveHeld is 1 when it could not.
Function ${un}SyncSaveSetAside
  StrCpy $SyncSaveExe $SyncSaveApp
  Call ${un}SyncSaveSettle
  StrCpy $SyncSaveExe "${SYNCSAVE_DAEMON_EXE}"
  Call ${un}SyncSaveSettle
  ${For} $SyncSaveTry 1 ${SYNCSAVE_FREE_TRIES}
    StrCpy $SyncSaveHeld 0
    StrCpy $SyncSaveExe $SyncSaveApp
    Call ${un}SyncSaveMove
    StrCpy $SyncSaveExe "${SYNCSAVE_DAEMON_EXE}"
    Call ${un}SyncSaveMove
    ${If} $SyncSaveHeld = 0
      ${ExitFor}
    ${EndIf}
    Sleep 500
  ${Next}
  ${If} $SyncSaveHeld = 1
    Call ${un}SyncSaveRollback
  ${EndIf}
FunctionEnd

; Puts the files set aside back in place of whatever took it.
Function ${un}SyncSaveRollback
  ${If} $SyncSaveAside = 1
    ${For} $SyncSaveTry 1 ${SYNCSAVE_FREE_TRIES}
      StrCpy $SyncSaveExe $SyncSaveApp
      Call ${un}SyncSaveBack
      StrCpy $SyncSaveExe "${SYNCSAVE_DAEMON_EXE}"
      Call ${un}SyncSaveBack
      ${IfNot} ${FileExists} "$INSTDIR\$SyncSaveApp.old"
      ${AndIfNot} ${FileExists} "$INSTDIR\${SYNCSAVE_DAEMON_EXE}.old"
        StrCpy $SyncSaveAside 0
        ${ExitFor}
      ${EndIf}
      Sleep 500
    ${Next}
  ${EndIf}
FunctionEnd

Function ${un}SyncSaveBack
  ${If} ${FileExists} "$INSTDIR\$SyncSaveExe.old"
    Delete "$INSTDIR\$SyncSaveExe"
    Rename "$INSTDIR\$SyncSaveExe.old" "$INSTDIR\$SyncSaveExe"
  ${EndIf}
FunctionEnd

; The new files are in place, or the old ones are to go. What a program still
; reads goes at the next install (SyncSaveSettle).
Function ${un}SyncSaveClean
  ${For} $SyncSaveTry 1 10
    Delete "$INSTDIR\$SyncSaveApp.old"
    Delete "$INSTDIR\${SYNCSAVE_DAEMON_EXE}.old"
    ${IfNot} ${FileExists} "$INSTDIR\$SyncSaveApp.old"
    ${AndIfNot} ${FileExists} "$INSTDIR\${SYNCSAVE_DAEMON_EXE}.old"
      ${ExitFor}
    ${EndIf}
    Sleep 300
  ${Next}
  StrCpy $SyncSaveAside 0
  ClearErrors
FunctionEnd

!macroend
!insertmacro SYNCSAVE_FUNCTIONS ""
!insertmacro SYNCSAVE_FUNCTIONS "un."

; Sets $SyncSaveNow to the minutes since Windows started: no date is read.
Function SyncSaveUptime
  System::Store S
  System::Call 'kernel32::GetTickCount64() l .r0'
  System::Int64Op $0 / 60000
  Pop $SyncSaveNow
  System::Store L
FunctionEnd

; Sets $SyncSaveHeld to 1 when this version closed SyncSave for nothing a
; short while ago and the player did not ask for it.
Function SyncSaveTooSoon
  StrCpy $SyncSaveHeld 0
  ${GetOptions} $CMDLINE "/ARGS" $SyncSaveArgs
  ReadRegStr $SyncSaveTry HKCU "${SYNCSAVE_SETTINGS_KEY}" "${SYNCSAVE_FAILED_VERSION}"
  ${If} $SyncSaveArgs == "--background"
  ${AndIf} $SyncSaveTry == $SyncSaveVersion
    Call SyncSaveUptime
    ReadRegDWORD $SyncSaveTry HKCU "${SYNCSAVE_SETTINGS_KEY}" "${SYNCSAVE_FAILED_AT}"
    IntOp $SyncSaveTry $SyncSaveNow - $SyncSaveTry
    ${If} $SyncSaveTry >= 0
    ${AndIf} $SyncSaveTry < ${SYNCSAVE_FAILED_MINUTES}
      StrCpy $SyncSaveHeld 1
    ${EndIf}
  ${EndIf}
  ClearErrors
FunctionEnd

; The install stopped, here or in Tauri's part. The version in place comes
; back whole. After an update (/S /R), it runs again as it did (/ARGS), unless
; it was never closed.
Function .onInstFailed
  Call SyncSaveRollback
  ${If} ${Silent}
  ${AndIf} $SyncSaveStopped = 1
    ${GetOptions} $CMDLINE "/R" $SyncSaveArgs
    ${IfNot} ${Errors}
      Call SyncSaveUptime
      WriteRegStr HKCU "${SYNCSAVE_SETTINGS_KEY}" "${SYNCSAVE_FAILED_VERSION}" $SyncSaveVersion
      WriteRegDWORD HKCU "${SYNCSAVE_SETTINGS_KEY}" "${SYNCSAVE_FAILED_AT}" $SyncSaveNow
      StrCpy $SyncSaveExe $SyncSaveApp
      StrCpy $SyncSaveAct ""
      Call SyncSaveProcesses
      ${If} $SyncSaveCount = 0
        ${GetOptions} $CMDLINE "/ARGS" $SyncSaveArgs
        Exec '"$INSTDIR\$SyncSaveApp" $SyncSaveArgs'
      ${EndIf}
    ${EndIf}
  ${EndIf}
FunctionEnd

Function un.onUninstFailed
  Call un.SyncSaveRollback
FunctionEnd

; Stops everything, with the reason on the console in silence, in a message
; otherwise.
!macro SYNCSAVE_GIVE_UP message
  !ifmacrodef WriteErrorToConsole
    ${If} ${Silent}
      !insertmacro WriteErrorToConsole "${message}$\n"
    ${EndIf}
  !endif
  MessageBox MB_ICONSTOP|MB_OK "${message}" /SD IDOK
  Abort "${message}"
!macroend

; Frees the files of the application and of the Daemon in $INSTDIR.
;
; In silence (an update, a silent uninstall):
; 1. it waits up to 30 s for the files to be free, and gives up without
;    closing anything when they are not;
; 2. it stops the application, which would launch the Daemon again, then the
;    Daemon, and no other process;
; 3. it renames both files, for up to 30 s more. The new ones are written
;    beside them, so that nobody reads them yet, and Tauri's own check, which
;    follows this hook, finds no file, hence nobody to close.
;
; By hand, Tauri's check of the application asks first, as always. When the
; files cannot be renamed, they stay, and what follows asks as always.
!macro SYNCSAVE_STOP un
  !ifndef MAINBINARYNAME
    !error "installer-hooks.nsh: Tauri's installer.nsi no longer defines MAINBINARYNAME"
  !endif
  !ifndef PRODUCTNAME
    !error "installer-hooks.nsh: Tauri's installer.nsi no longer defines PRODUCTNAME"
  !endif
  !ifndef VERSION
    !error "installer-hooks.nsh: Tauri's installer.nsi no longer defines VERSION"
  !endif
  !ifmacrondef CheckIfAppIsRunning
    !error "installer-hooks.nsh: Tauri's installer.nsi no longer defines CheckIfAppIsRunning"
  !endif
  !ifmacrondef RestartManager_StartSession
    !error "installer-hooks.nsh: Tauri's installer.nsi no longer includes Win\RestartManager.nsh"
  !endif
  StrCpy $SyncSaveApp "${MAINBINARYNAME}.exe"
  StrCpy $SyncSaveVersion "${VERSION}"
  StrCpy $SyncSaveAside 0
  StrCpy $SyncSaveStopped 0
  ${If} ${Silent}
    !if "${un}" == ""
      Call SyncSaveTooSoon
      ${If} $SyncSaveHeld = 1
        !insertmacro SYNCSAVE_GIVE_UP "This version could not be installed a short while ago."
      ${EndIf}
    !endif
    Call ${un}SyncSaveWaitFree
    ${If} $SyncSaveHeld = 1
      !insertmacro SYNCSAVE_GIVE_UP "Another program uses a file of ${PRODUCTNAME} in $INSTDIR. Nothing was changed."
    ${EndIf}
  ${Else}
    !insertmacro CheckIfAppIsRunning "$INSTDIR\${MAINBINARYNAME}.exe" "${PRODUCTNAME}"
  ${EndIf}
  StrCpy $SyncSaveStopped 1
  StrCpy $SyncSaveExe $SyncSaveApp
  Call ${un}SyncSaveStop
  ${If} $SyncSaveCount > 0
    !insertmacro SYNCSAVE_GIVE_UP "${PRODUCTNAME} is still running."
  ${EndIf}
  StrCpy $SyncSaveExe "${SYNCSAVE_DAEMON_EXE}"
  Call ${un}SyncSaveStop
  ${If} $SyncSaveCount > 0
    !insertmacro SYNCSAVE_GIVE_UP "${SYNCSAVE_DAEMON_NAME} is still running."
  ${EndIf}
  Call ${un}SyncSaveSetAside
  ${If} $SyncSaveHeld = 1
  ${AndIf} ${Silent}
    !insertmacro SYNCSAVE_GIVE_UP "Another program uses a file of ${PRODUCTNAME} in $INSTDIR. The version in place stays."
  ${EndIf}
!macroend

!macro NSIS_HOOK_PREINSTALL
  !insertmacro SYNCSAVE_STOP ""
!macroend

!macro NSIS_HOOK_POSTINSTALL
  !ifndef MAINBINARYNAME
    !error "installer-hooks.nsh: Tauri's installer.nsi no longer defines MAINBINARYNAME"
  !endif
  Call SyncSaveClean
  DeleteRegValue HKCU "${SYNCSAVE_SETTINGS_KEY}" "${SYNCSAVE_FAILED_VERSION}"
  DeleteRegValue HKCU "${SYNCSAVE_SETTINGS_KEY}" "${SYNCSAVE_FAILED_AT}"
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
  !insertmacro SYNCSAVE_STOP "un."
!macroend

!macro NSIS_HOOK_POSTUNINSTALL
  Call un.SyncSaveClean
  ; Tauri tried before the files set aside were gone.
  RMDir "$INSTDIR"
  DeleteRegValue HKCU "${SYNCSAVE_SETTINGS_KEY}" "${SYNCSAVE_FAILED_VERSION}"
  DeleteRegValue HKCU "${SYNCSAVE_SETTINGS_KEY}" "${SYNCSAVE_FAILED_AT}"
  ; The marker SYNCSAVE_AUTOSTART_OFF stays: see the head of this file.
  DeleteRegValue HKCU "${SYNCSAVE_RUN_KEY}" "${SYNCSAVE_RUN_VALUE}"
!macroend
