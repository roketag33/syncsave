<#
.SYNOPSIS
CI test of the Windows installer (story 4.1, E04-REQ-23, E04-REQ-26,
E04-REQ-27). Meant for a throwaway runner: it installs, then uninstalls.

.DESCRIPTION
1. The installer asks for no elevation (its manifest says asInvoker).
2. A silent install (/S) writes its uninstall entry under HKCU, in a folder
   under LOCALAPPDATA (never Program Files, never the state folder of the
   Daemon), with the application, syncsave.exe and uninstall.exe.
3. The Run value SyncSave of HKCU names the installed application. With
   the marker HKCU\Software\SyncSave\AutostartDisabled = 1 (start turned off
   in the Settings tab, story 4.6), installing again writes no Run value;
   without it, installing again writes it back.
4. A synchronised device is simulated: a state.json in the default state
   folder of the Daemon (LOCALAPPDATA\SyncSave) and a save folder under
   TEMP. The installed Daemon is started on a separate state folder, as
   the application starts it (CREATE_NO_WINDOW), so that the uninstaller
   must stop it to remove its file.
5. A silent uninstall exits with code 0, removes the application, the
   Daemon, the uninstaller, the uninstall entry and the Run value, stops
   the running Daemon, waits for a program of another user that reads the
   application and leaves it alone, keeps the AutostartDisabled marker, and keeps the state folder, its state.json and the
   save folder byte for byte (INV-3). When it fails, the test prints why:
   the exit code of the uninstaller and its console output, the state of
   the Daemon, the syncsave.exe processes, the processes that hold the
   installed Daemon file (Restart Manager) and what is left installed.

.EXAMPLE
pwsh -NoProfile -File packaging/windows/test-install.ps1 -Installer app_0.1.0_x64-setup.exe
#>
#Requires -Version 7.0
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)]
    [string] $Installer
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

$uninstallRoot = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall'
$runKey = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run'
$runValue = 'SyncSave'
# The marker of the Settings tab (story 4.6, apps/desktop/src-tauri/src/autostart.rs).
$settingsKey = 'HKCU:\Software\SyncSave'
$autostartOff = 'AutostartDisabled'
# Longer than the worst case of the hooks of the uninstaller (30 s for the
# files, the Restart Manager, 30 s more), so that its own verdict is read.
$uninstallTimeout = [TimeSpan]::FromSeconds(300)
# The uninstaller and its output, set by step 5, read by the diagnosis.
$script:uninstallProcess = $null
$script:uninstallOut = $null
$script:uninstallErr = $null

function Fail([string] $message) {
    Write-Host "test-install: FAIL: $message"
    exit 1
}

function Step([string] $message) {
    Write-Host "test-install: $message"
}

# Whether $path is $root itself or inside it, case-insensitively.
function Test-Under([string] $path, [string] $root) {
    if ([string]::IsNullOrEmpty($root)) {
        return $false
    }
    $p = $path.TrimEnd('\')
    $r = $root.TrimEnd('\')
    return [string]::Equals($p, $r, [System.StringComparison]::OrdinalIgnoreCase) -or
        $p.StartsWith($r + '\', [System.StringComparison]::OrdinalIgnoreCase)
}

function Get-RunValue {
    $item = Get-ItemProperty -LiteralPath $runKey -Name $runValue -ErrorAction SilentlyContinue
    if ($null -eq $item) {
        return $null
    }
    return $item.$runValue
}

# SHA-256 of every file under $dir, by relative path.
function Get-Snapshot([string] $dir) {
    $root = (Resolve-Path -LiteralPath $dir).ProviderPath.TrimEnd('\')
    $lines = Get-ChildItem -LiteralPath $root -Recurse -File -Force | Sort-Object FullName | ForEach-Object {
        $relative = $_.FullName.Substring($root.Length + 1)
        '{0} {1}' -f (Get-FileHash -LiteralPath $_.FullName -Algorithm SHA256).Hash, $relative
    }
    return ($lines -join "`n")
}

# The processes that hold $path, from the Restart Manager, as the hooks of
# the uninstaller see them. Compiled only when a diagnosis needs it.
function Get-FileHolders([string] $path) {
    if (-not ('SyncSaveCi.RestartManager' -as [type])) {
        Add-Type -TypeDefinition @'
using System;
using System.Collections.Generic;
using System.Runtime.InteropServices;

namespace SyncSaveCi {
    public static class RestartManager {
        [StructLayout(LayoutKind.Sequential)]
        struct RM_UNIQUE_PROCESS {
            public int dwProcessId;
            public uint ProcessStartTimeLow;
            public uint ProcessStartTimeHigh;
        }

        [StructLayout(LayoutKind.Sequential, CharSet = CharSet.Unicode)]
        struct RM_PROCESS_INFO {
            public RM_UNIQUE_PROCESS Process;
            [MarshalAs(UnmanagedType.ByValTStr, SizeConst = 256)] public string strAppName;
            [MarshalAs(UnmanagedType.ByValTStr, SizeConst = 64)] public string strServiceShortName;
            public int ApplicationType;
            public uint AppStatus;
            public uint TSSessionId;
            [MarshalAs(UnmanagedType.Bool)] public bool bRestartable;
        }

        [DllImport("rstrtmgr.dll", CharSet = CharSet.Unicode)]
        static extern int RmStartSession(out uint handle, int flags, System.Text.StringBuilder key);

        [DllImport("rstrtmgr.dll")]
        static extern int RmEndSession(uint handle);

        [DllImport("rstrtmgr.dll", CharSet = CharSet.Unicode)]
        static extern int RmRegisterResources(uint handle, uint nFiles, string[] files, uint nApplications, IntPtr applications, uint nServices, string[] services);

        [DllImport("rstrtmgr.dll")]
        static extern int RmGetList(uint handle, out uint needed, ref uint count, [In, Out] RM_PROCESS_INFO[] infos, ref uint rebootReasons);

        public static string[] Holders(string path) {
            uint handle;
            int rc = RmStartSession(out handle, 0, new System.Text.StringBuilder(33));
            if (rc != 0) {
                return new[] { "RmStartSession failed: " + rc };
            }
            try {
                rc = RmRegisterResources(handle, 1, new[] { path }, 0, IntPtr.Zero, 0, null);
                if (rc != 0) {
                    return new[] { "RmRegisterResources failed: " + rc };
                }
                uint needed, count = 0, reasons = 0;
                rc = RmGetList(handle, out needed, ref count, null, ref reasons);
                if (rc == 0) {
                    return new string[0];
                }
                if (rc != 234) {
                    return new[] { "RmGetList failed: " + rc };
                }
                RM_PROCESS_INFO[] infos = new RM_PROCESS_INFO[needed + 4];
                count = (uint)infos.Length;
                rc = RmGetList(handle, out needed, ref count, infos, ref reasons);
                if (rc != 0) {
                    return new[] { "RmGetList failed: " + rc };
                }
                List<string> holders = new List<string>();
                for (int i = 0; i < count; i++) {
                    holders.Add(string.Format("process {0} '{1}' (type {2}, status {3}, service '{4}', session {5}; reboot reasons of the list: {6})",
                        infos[i].Process.dwProcessId, infos[i].strAppName, infos[i].ApplicationType, infos[i].AppStatus,
                        infos[i].strServiceShortName, infos[i].TSSessionId, reasons));
                }
                return holders.ToArray();
            } finally {
                RmEndSession(handle);
            }
        }
    }
}
'@
    }
    return [SyncSaveCi.RestartManager]::Holders($path)
}

# Prints why the uninstall failed; never fails itself.
function Write-UninstallDiagnosis {
    Step '--- diagnosis of the uninstall ---'
    try {
        if ($null -ne $script:uninstallProcess) {
            if ($script:uninstallProcess.HasExited) {
                Step "uninstaller: exit code $($script:uninstallProcess.ExitCode) (0 done, 1 cancelled, 2 aborted by the script: a hook or Tauri's check of the application)"
            }
            else {
                Step 'uninstaller: still running'
            }
            foreach ($stream in @($script:uninstallOut, $script:uninstallErr)) {
                if ($null -ne $stream -and $stream.Wait(2000) -and $stream.Result) {
                    Step "uninstaller output: $($stream.Result.Trim())"
                }
            }
        }
    }
    catch {
        Step "uninstaller: $($_.Exception.Message)"
    }
    try {
        $daemon.Refresh()
        if ($daemon.HasExited) {
            Step "Daemon started by the test: exited with code $($daemon.ExitCode)"
            if ($daemonErr.Wait(2000) -and $daemonErr.Result) {
                Step "Daemon stderr: $($daemonErr.Result.Trim())"
            }
        }
        else {
            Step "Daemon started by the test: still running (process $($daemon.Id))"
        }
    }
    catch {
        Step "Daemon started by the test: $($_.Exception.Message)"
    }
    try {
        $processes = @(Get-CimInstance -ClassName Win32_Process -Filter "Name = 'syncsave.exe'")
        Step "syncsave.exe processes: $($processes.Count)"
        foreach ($p in $processes) {
            $owner = Invoke-CimMethod -InputObject $p -MethodName GetOwner
            Step ("  process {0}, parent {1}, owner {2}\{3}, path {4}, command line: {5}" -f $p.ProcessId, $p.ParentProcessId, $owner.Domain, $owner.User, $p.ExecutablePath, $p.CommandLine)
        }
    }
    catch {
        Step "syncsave.exe processes: $($_.Exception.Message)"
    }
    if (Test-Path -LiteralPath $daemonExe) {
        # As the hooks judge it: NSIS FileOpen "a" asks for write access and
        # shares reading only.
        try {
            $stream = [System.IO.File]::Open($daemonExe, [System.IO.FileMode]::Open, [System.IO.FileAccess]::ReadWrite, [System.IO.FileShare]::Read)
            $stream.Dispose()
            Step "installed Daemon file: opens for writing ($daemonExe)"
        }
        catch {
            Step "installed Daemon file: cannot be opened for writing: $($_.Exception.Message)"
        }
        try {
            $holders = @(Get-FileHolders $daemonExe)
            Step "holders of the installed Daemon file: $($holders.Count)"
            foreach ($holder in $holders) {
                Step "  $holder"
            }
        }
        catch {
            Step "holders of the installed Daemon file: $($_.Exception.Message)"
        }
    }
    try {
        if (Test-Path -LiteralPath $installDir) {
            $left = (@(Get-ChildItem -LiteralPath $installDir -Force) | ForEach-Object { $_.Name }) -join ', '
            Step "left in ${installDir}: $left"
        }
        else {
            Step "$installDir removed"
        }
        Step "uninstall entry still there: $(Test-Path -LiteralPath $entryKey.PSPath)"
        Step "Run value: $(Get-RunValue)"
    }
    catch {
        Step "install folder: $($_.Exception.Message)"
    }
    Step '--- end of the diagnosis ---'
}

function Fail-Uninstall([string] $message) {
    Write-UninstallDiagnosis
    Fail $message
}

$installerPath = (Resolve-Path -LiteralPath $Installer).ProviderPath
if (-not $env:LOCALAPPDATA) {
    Fail 'LOCALAPPDATA is not set'
}
$stateDir = Join-Path $env:LOCALAPPDATA 'SyncSave'
$stateFile = Join-Path $stateDir 'state.json'
if (Test-Path -LiteralPath $stateFile) {
    Fail "$stateFile already exists: run this test on a throwaway machine only"
}

# --- 1. No elevation --------------------------------------------------------

# NSIS writes RequestExecutionLevel into the manifest of the installer, kept
# as plain text in its resources: "user" gives asInvoker.
$text = [System.Text.Encoding]::Latin1.GetString([System.IO.File]::ReadAllBytes($installerPath))
if ($text -notmatch 'requestedExecutionLevel[^>]*level=["'']asInvoker["'']') {
    Fail 'the manifest of the installer does not say requestedExecutionLevel asInvoker'
}
if ($text -match 'level=["''](requireAdministrator|highestAvailable)["'']') {
    Fail 'the manifest of the installer asks for elevation'
}
Step 'the installer asks for no elevation (asInvoker)'

# --- 2. Silent install ------------------------------------------------------

$before = @(Get-ChildItem -LiteralPath $uninstallRoot -ErrorAction SilentlyContinue | ForEach-Object { $_.PSChildName })
$install = Start-Process -FilePath $installerPath -ArgumentList '/S' -Wait -PassThru
if ($install.ExitCode -ne 0) {
    Fail "the installer exited with code $($install.ExitCode)"
}

$entries = @(Get-ChildItem -LiteralPath $uninstallRoot -ErrorAction SilentlyContinue | Where-Object { $before -notcontains $_.PSChildName })
if ($entries.Count -ne 1) {
    Fail "expected one new uninstall entry under HKCU, found $($entries.Count)"
}
$entryKey = $entries[0]
$entryName = $entryKey.PSChildName
$uninstallProperty = (Get-ItemProperty -LiteralPath $entryKey.PSPath).PSObject.Properties['UninstallString']
if ($null -eq $uninstallProperty) {
    Fail "the uninstall entry $entryName has no UninstallString"
}
$uninstallString = [string] $uninstallProperty.Value
if ($uninstallString -match '^\s*"?(?<exe>[^"]+?\.exe)"?') {
    $uninstaller = $Matches['exe']
}
else {
    Fail "unexpected UninstallString: $uninstallString"
}
$installDir = Split-Path -Parent $uninstaller
Step "installed in $installDir (uninstall entry $entryName)"

if (-not (Test-Under $installDir $env:LOCALAPPDATA)) {
    Fail "the install folder $installDir is not under LOCALAPPDATA"
}
foreach ($programFiles in @($env:ProgramFiles, ${env:ProgramFiles(x86)}, $env:ProgramW6432)) {
    if (Test-Under $installDir $programFiles) {
        Fail "the install folder $installDir is under $programFiles"
    }
}
if ((Test-Under $installDir $stateDir) -or (Test-Under $stateDir $installDir)) {
    Fail "the install folder $installDir overlaps the state folder of the Daemon"
}
$machineEntry = Join-Path 'HKLM:\Software\Microsoft\Windows\CurrentVersion\Uninstall' $entryName
if (Test-Path -LiteralPath $machineEntry) {
    Fail "the installer wrote a machine-wide uninstall entry: $machineEntry"
}

$daemonExe = Join-Path $installDir 'syncsave.exe'
if (-not (Test-Path -LiteralPath $daemonExe -PathType Leaf)) {
    Fail "syncsave.exe is not installed in $installDir"
}
if (-not (Test-Path -LiteralPath $uninstaller -PathType Leaf)) {
    Fail "the uninstaller $uninstaller is missing"
}
$apps = @(Get-ChildItem -LiteralPath $installDir -Filter '*.exe' -File | Where-Object { $_.Name -ne 'syncsave.exe' -and $_.Name -ne 'uninstall.exe' })
if ($apps.Count -ne 1) {
    $found = (@(Get-ChildItem -LiteralPath $installDir -File) | ForEach-Object { $_.Name }) -join ', '
    Fail "expected the application, syncsave.exe and uninstall.exe in $installDir, found: $found"
}
$appExe = Join-Path $installDir $apps[0].Name
$version = & $daemonExe version
if ($LASTEXITCODE -ne 0 -or "$version" -notmatch '^syncsave/') {
    Fail "the installed Daemon does not run: $version"
}
Step "application $($apps[0].Name) and Daemon ($version) installed for the user"

# --- 3. Start with the session ---------------------------------------------

$run = Get-RunValue
$expectedRun = '"' + $appExe + '" --background'
if ($null -eq $run) {
    Fail "no Run value $runValue under HKCU"
}
if (-not [string]::Equals($run, $expectedRun, [System.StringComparison]::OrdinalIgnoreCase)) {
    Fail "the Run value is $run, expected $expectedRun"
}
Step "Run value $runValue = $run"

# --- 3b. The start turned off in the Settings tab (story 4.6) ---------------
# The application sets the marker and removes the Run value; installing again
# (an update) keeps the Run value away; without the marker it comes back.

function Get-AutostartOff {
    $item = Get-ItemProperty -LiteralPath $settingsKey -Name $autostartOff -ErrorAction SilentlyContinue
    if ($null -eq $item) {
        return $null
    }
    return $item.$autostartOff
}

function Install-Again([string] $why) {
    $again = Start-Process -FilePath $installerPath -ArgumentList '/S' -Wait -PassThru
    if ($again.ExitCode -ne 0) {
        Fail "the installer exited with code $($again.ExitCode) ($why)"
    }
}

New-Item -Path $settingsKey -Force | Out-Null
New-ItemProperty -LiteralPath $settingsKey -Name $autostartOff -PropertyType DWord -Value 1 -Force | Out-Null
Remove-ItemProperty -LiteralPath $runKey -Name $runValue
Install-Again 'start turned off'
if ($null -ne (Get-RunValue)) {
    Fail "installing again wrote the Run value back although $autostartOff = 1"
}
Remove-ItemProperty -LiteralPath $settingsKey -Name $autostartOff
Install-Again 'start turned on'
$run = Get-RunValue
if (-not [string]::Equals($run, $expectedRun, [System.StringComparison]::OrdinalIgnoreCase)) {
    Fail "without $autostartOff, installing again gave the Run value '$run', expected $expectedRun"
}
Step "the marker $autostartOff keeps the Run value away across an install; without it the Run value comes back"

# --- 4. A synchronised device -----------------------------------------------

New-Item -ItemType Directory -Path (Join-Path $stateDir 'archives') -Force | Out-Null
Set-Content -LiteralPath $stateFile -Value '{"simulated":"state of a device that synchronised","bindings":1}' -Encoding utf8NoBOM
[System.IO.File]::WriteAllBytes((Join-Path $stateDir 'archives\version-1.zip'), [System.Security.Cryptography.RandomNumberGenerator]::GetBytes(2048))
$savesDir = Join-Path $env:TEMP ('syncsave-ci-saves-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path (Join-Path $savesDir 'game-one') -Force | Out-Null
[System.IO.File]::WriteAllBytes((Join-Path $savesDir 'game-one\slot1.sav'), [System.Security.Cryptography.RandomNumberGenerator]::GetBytes(8192))
Set-Content -LiteralPath (Join-Path $savesDir 'game-one\card.mcd') -Value 'memory card' -Encoding utf8NoBOM
$stateBefore = Get-Snapshot $stateDir
$savesBefore = Get-Snapshot $savesDir

# The installed Daemon runs on its own state folder: the uninstaller must
# stop it before it can remove syncsave.exe. It is started as the
# application starts it (apps/desktop/src-tauri/src/daemon.rs): with
# CREATE_NO_WINDOW, hence in a console of its own. The Restart Manager used
# by the uninstaller shuts a console process down with CTRL_C_EVENT; a
# Daemon sharing the console of this script would bring that event to the
# script too. Its output is drained so that it never blocks on a full pipe.
$daemonState = Join-Path $env:TEMP ('syncsave-ci-daemon-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $daemonState -Force | Out-Null
$startInfo = [System.Diagnostics.ProcessStartInfo]::new($daemonExe)
foreach ($argument in @('daemon', '--state-dir', $daemonState)) {
    $startInfo.ArgumentList.Add($argument)
}
$startInfo.UseShellExecute = $false
$startInfo.CreateNoWindow = $true
$startInfo.RedirectStandardOutput = $true
$startInfo.RedirectStandardError = $true
$daemon = [System.Diagnostics.Process]::Start($startInfo)
$daemonOut = $daemon.StandardOutput.ReadToEndAsync()
$daemonErr = $daemon.StandardError.ReadToEndAsync()
$deadline = [DateTime]::UtcNow + [TimeSpan]::FromSeconds(30)
while (-not (Test-Path -LiteralPath (Join-Path $daemonState 'localapi.addr'))) {
    if ($daemon.HasExited) {
        $daemon.WaitForExit()
        Write-Host $daemonErr.Result
        Fail "the installed Daemon exited with code $($daemon.ExitCode) before serving"
    }
    if ([DateTime]::UtcNow -gt $deadline) {
        Fail 'the installed Daemon did not serve within 30 s'
    }
    Start-Sleep -Milliseconds 200
}
Step "device simulated; installed Daemon running (process $($daemon.Id))"

# --- 5. Silent uninstall ----------------------------------------------------

# uninstall.exe, as NSIS builds it, copies itself to TEMP, starts the copy
# with _?=<install folder> and returns at once, so that the copy can remove
# it: its exit code is lost and an abort (a hook that cannot stop the
# Daemon, Tauri's check of the application) only shows as files that never
# go. The test makes that copy itself and starts it the same way, so that
# it waits for the uninstall itself and reads its exit code. The copy's
# console output is read too: Tauri writes there why a silent uninstall
# aborts, when the console can be reached.
# The player turned the start off before uninstalling: the marker outlives
# the uninstall (story 4.6, installer-hooks.nsh).
New-ItemProperty -LiteralPath $settingsKey -Name $autostartOff -PropertyType DWord -Value 1 -Force | Out-Null
$uninstallCopyDir = Join-Path $env:TEMP ('syncsave-ci-uninstall-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $uninstallCopyDir -Force | Out-Null
$uninstallCopy = Join-Path $uninstallCopyDir 'uninstall.exe'
Copy-Item -LiteralPath $uninstaller -Destination $uninstallCopy
$uninstallInfo = [System.Diagnostics.ProcessStartInfo]::new($uninstallCopy)
# _?= must come last and stay unquoted, even with spaces: Arguments, not
# ArgumentList, which would quote it.
$uninstallInfo.Arguments = "/S _?=$installDir"
$uninstallInfo.UseShellExecute = $false
$uninstallInfo.RedirectStandardOutput = $true
$uninstallInfo.RedirectStandardError = $true
# A program of another user, which the uninstaller may not close, reads the
# application as an antivirus does, and stops reading it 8 s later: the
# uninstaller waits. It left at once with code 2 before (run 53141891322).
$holdDir = Join-Path $env:TEMP ('syncsave-ci-hold-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $holdDir -Force | Out-Null
$holdScript = Join-Path $holdDir 'hold.ps1'
Set-Content -LiteralPath $holdScript -Encoding utf8NoBOM -Value @"
`$file = [System.IO.File]::Open('$appExe', 'Open', 'Read', 'Read')
Set-Content -LiteralPath '$holdDir\held' -Value `$PID
while (-not (Test-Path -LiteralPath '$holdDir\release')) { Start-Sleep -Milliseconds 100 }
`$file.Dispose()
Start-Sleep -Seconds 600
"@
$task = 'SyncSaveCiHold'
$action = New-ScheduledTaskAction -Execute (Get-Process -Id $PID).Path -Argument "-NoProfile -File `"$holdScript`""
Register-ScheduledTask -TaskName $task -Action $action -User 'SYSTEM' -RunLevel Highest -Force | Out-Null
Start-ScheduledTask -TaskName $task
$deadline = [DateTime]::UtcNow + [TimeSpan]::FromSeconds(60)
while (-not (Test-Path -LiteralPath (Join-Path $holdDir 'held'))) {
    if ([DateTime]::UtcNow -gt $deadline) {
        Fail 'the program that holds the application did not start'
    }
    Start-Sleep -Milliseconds 200
}
Start-Sleep -Milliseconds 300
$holderId = [int] (Get-Content -LiteralPath (Join-Path $holdDir 'held'))
Step "the application is read by process $holderId, of the system"
$uninstallStarted = [DateTime]::UtcNow
$script:uninstallProcess = [System.Diagnostics.Process]::Start($uninstallInfo)
$script:uninstallOut = $script:uninstallProcess.StandardOutput.ReadToEndAsync()
$script:uninstallErr = $script:uninstallProcess.StandardError.ReadToEndAsync()
if (-not $script:uninstallProcess.WaitForExit(8000)) {
    Step 'the uninstaller waits for the file'
}
New-Item -ItemType File -Path (Join-Path $holdDir 'release') | Out-Null
if (-not $script:uninstallProcess.WaitForExit([int] $uninstallTimeout.TotalMilliseconds)) {
    Fail-Uninstall "the uninstaller did not finish within $($uninstallTimeout.TotalSeconds) s"
}
$script:uninstallProcess.WaitForExit()
$uninstallSeconds = [Math]::Round(([DateTime]::UtcNow - $uninstallStarted).TotalSeconds, 1)
if ($script:uninstallProcess.ExitCode -ne 0) {
    Fail-Uninstall "the uninstaller exited with code $($script:uninstallProcess.ExitCode) after $uninstallSeconds s"
}
Step "the uninstaller finished with code 0 in $uninstallSeconds s"

if ($null -eq (Get-Process -Id $holderId -ErrorAction SilentlyContinue)) {
    Fail 'the uninstaller closed a program that is not SyncSave'
}
Stop-ScheduledTask -TaskName $task
Unregister-ScheduledTask -TaskName $task -Confirm:$false

# The copy returns once its last step, the hook that removes the Run value,
# is done: everything is judged at once.
if (Test-Path -LiteralPath $uninstaller) {
    Fail-Uninstall "the uninstaller $uninstaller is still there after the uninstall"
}
if (Test-Path -LiteralPath $entryKey.PSPath) {
    Fail-Uninstall "the uninstall entry $entryName is still there after the uninstall"
}
if ($null -ne (Get-RunValue)) {
    Fail-Uninstall "the Run value $runValue is still there after the uninstall"
}
if ((Get-AutostartOff) -ne 1) {
    Fail-Uninstall "the uninstall removed the marker $autostartOff"
}
Remove-Item -LiteralPath $settingsKey -Recurse -Force -ErrorAction SilentlyContinue

# The hooks waited until the Daemon file was released, so its process is
# gone or going.
if (-not $daemon.WaitForExit(5000)) {
    Write-UninstallDiagnosis
    Stop-Process -Id $daemon.Id -Force -ErrorAction SilentlyContinue
    Fail 'the uninstaller did not stop the running Daemon'
}
$daemon.WaitForExit()
Step "the uninstaller stopped the Daemon (exit code $($daemon.ExitCode))"
foreach ($file in @($appExe, $daemonExe, $uninstaller, "$appExe.old", "$daemonExe.old")) {
    if (Test-Path -LiteralPath $file) {
        Fail-Uninstall "$file is still there after the uninstall"
    }
}
Remove-Item -LiteralPath $uninstallCopyDir -Recurse -Force -ErrorAction SilentlyContinue
Step 'application, Daemon, uninstaller, uninstall entry and Run value removed; running Daemon stopped'

if (-not (Test-Path -LiteralPath $stateFile -PathType Leaf)) {
    Fail 'the uninstall removed the state of the Daemon'
}
if (-not (Test-Path -LiteralPath $savesDir -PathType Container)) {
    Fail 'the uninstall removed the save folder'
}
if ((Get-Snapshot $stateDir) -cne $stateBefore) {
    Fail 'the state folder of the Daemon changed during the uninstall'
}
if ((Get-Snapshot $savesDir) -cne $savesBefore) {
    Fail 'the save folder changed during the uninstall'
}
Step 'state folder of the Daemon and save folder kept byte for byte'

Remove-Item -LiteralPath $daemonState, $savesDir -Recurse -Force -ErrorAction SilentlyContinue
Step 'PASS'
exit 0
