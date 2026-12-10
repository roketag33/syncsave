<#
.SYNOPSIS
CI test of the Windows installer (story 4.1, E04-REQ-23, E04-REQ-26,
E04-REQ-27). Meant for a throwaway runner: it installs, then uninstalls.

.DESCRIPTION
1. The installer asks for no elevation (its manifest says asInvoker).
2. A silent install (/S) writes its uninstall entry under HKCU, in a folder
   under LOCALAPPDATA (never Program Files, never the state folder of the
   Daemon), with the application, syncsave.exe and uninstall.exe.
3. The Run value SyncSave of HKCU names the installed application.
4. A synchronised device is simulated: a state.json in the default state
   folder of the Daemon (LOCALAPPDATA\SyncSave) and a save folder under
   TEMP. The installed Daemon is started on a separate state folder, as
   the application starts it (CREATE_NO_WINDOW), so that the uninstaller
   must stop it to remove its file.
5. A silent uninstall removes the application, the Daemon, the uninstall
   entry and the Run value, stops the running Daemon, and keeps the state
   folder, its state.json and the save folder byte for byte (INV-3).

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
$timeout = [TimeSpan]::FromSeconds(120)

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

# Waits until & $condition is true or the timeout passes.
function Wait-Until([scriptblock] $condition, [string] $what) {
    $deadline = [DateTime]::UtcNow + $timeout
    while (-not (& $condition)) {
        if ([DateTime]::UtcNow -gt $deadline) {
            Fail "timed out waiting for $what"
        }
        Start-Sleep -Milliseconds 500
    }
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
$expectedRun = '"' + $appExe + '"'
if ($null -eq $run) {
    Fail "no Run value $runValue under HKCU"
}
if (-not [string]::Equals($run, $expectedRun, [System.StringComparison]::OrdinalIgnoreCase)) {
    Fail "the Run value is $run, expected $expectedRun"
}
Step "Run value $runValue = $run"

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

# The NSIS uninstaller copies itself to TEMP and returns at once: wait for
# what it removes last (the uninstaller, the uninstall entry, then the Run
# value, removed by the hook after everything else).
Start-Process -FilePath $uninstaller -ArgumentList '/S' -Wait | Out-Null
Wait-Until { -not (Test-Path -LiteralPath $uninstaller) } 'the uninstaller to remove itself'
Wait-Until { -not (Test-Path -LiteralPath $entryKey.PSPath) } 'the uninstall entry to go'
Wait-Until { $null -eq (Get-RunValue) } 'the Run value to go'
Start-Sleep -Seconds 2

$daemon.Refresh()
if (-not $daemon.HasExited) {
    Stop-Process -Id $daemon.Id -Force -ErrorAction SilentlyContinue
    Fail 'the uninstaller did not stop the running Daemon'
}
$daemon.WaitForExit()
Step "the uninstaller stopped the Daemon (exit code $($daemon.ExitCode))"
foreach ($file in @($appExe, $daemonExe, $uninstaller)) {
    if (Test-Path -LiteralPath $file) {
        Fail "$file is still there after the uninstall"
    }
}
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
