# DIAGNOSIS, not kept: the published 0.4.0, its uninstaller and the new installer.
param([string] $Old, [string] $New)
$ErrorActionPreference = 'Stop'
$dir = Join-Path $env:LOCALAPPDATA 'syncsave-desktop'
$app = "$dir\syncsave-desktop.exe"; $dae = "$dir\syncsave.exe"
function Say([string] $m) { Write-Host "DIAGNOSIS: $m" }
function Procs { (@(Get-CimInstance Win32_Process | Where-Object { $_.ExecutablePath -in $app, $dae }) | ForEach-Object { "$($_.ProcessId) $($_.CommandLine)" }) -join ' ; ' }
function Hashes { (@($app, $dae) | ForEach-Object { if (Test-Path $_) { (Get-FileHash $_).Hash.Substring(0, 12) } else { 'absent' } }) -join ' ' }
$tmp = Join-Path $env:TEMP ([guid]::NewGuid().ToString('N')); New-Item -ItemType Directory $tmp | Out-Null

# 1. The uninstaller of 0.4.0, and a reader of the system that comes once the
# Daemon begins to stop, after the first check of the application.
foreach ($try in 1..6) {
    Start-Process $Old '/S' -Wait
    $state = Join-Path $tmp "state$try"; New-Item -ItemType Directory $state | Out-Null
    $i = [Diagnostics.ProcessStartInfo]::new($dae, "daemon --state-dir `"$state`"")
    $i.CreateNoWindow = $true; $i.UseShellExecute = $false; $i.RedirectStandardError = $true
    $d = [Diagnostics.Process]::Start($i); $null = $d.StandardError.ReadToEndAsync()
    while (-not (Test-Path "$state\localapi.addr")) { Start-Sleep -Milliseconds 100 }
    $late = $try % 2 -eq 1   # one try in two without any reader
    if ($late) {
        $hold = "$tmp\hold$try.ps1"
        Set-Content $hold @"
Set-Content '$tmp\armed$try' 1
while ([IO.File]::Exists('$state\localapi.addr')) { }
`$f = [IO.File]::Open('$app', 'Open', 'Read', 'Read')
Set-Content '$tmp\held$try' 1
Start-Sleep 15
"@
        $a = New-ScheduledTaskAction -Execute (Get-Process -Id $PID).Path -Argument "-NoProfile -File `"$hold`""
        Register-ScheduledTask -TaskName "diag$try" -Action $a -User SYSTEM -RunLevel Highest -Force | Out-Null
        Start-ScheduledTask "diag$try"
        while (-not (Test-Path "$tmp\armed$try")) { Start-Sleep -Milliseconds 100 }
        Start-Sleep 1
    }
    $copy = "$tmp\un$try.exe"; Copy-Item "$dir\uninstall.exe" $copy
    $u = [Diagnostics.ProcessStartInfo]::new($copy); $u.Arguments = "/S _?=$dir"; $u.UseShellExecute = $false; $u.RedirectStandardOutput = $true
    $at = Get-Date; $p = [Diagnostics.Process]::Start($u); $out = $p.StandardOutput.ReadToEndAsync(); $p.WaitForExit()
    $took = [Math]::Round(((Get-Date) - $at).TotalSeconds, 2)
    Say "0.4.0 uninstaller, late reader ${late}: code $($p.ExitCode) after $took s, reader in time $(Test-Path "$tmp\held$try"), Daemon exited $($d.HasExited), output '$($out.Result.Trim())', left: $((Get-ChildItem $dir -ErrorAction SilentlyContinue).Name -join ', ')"
    if (-not $d.HasExited) { $d.Kill() }
    if ($late) { Start-Sleep 16; Unregister-ScheduledTask "diag$try" -Confirm:$false }
}

# 2. The published 0.4.0 runs, and the new installer comes as its Daemon
# launches it; a program takes the Daemon file once the application is closed.
Remove-ItemProperty 'HKCU:\Software\SyncSave' -Name UpdateFailedVersion, UpdateFailedAt -ErrorAction SilentlyContinue
Start-Process $Old '/S' -Wait
Start-Process $app '--background' -WorkingDirectory $env:USERPROFILE
Start-Sleep 15
$before = Hashes; Say "0.4.0 runs: $before | $(Procs)"
$appId = (Get-Process syncsave-desktop).Id
$job = Start-ThreadJob { param($id, $f) $q = [Diagnostics.Process]::GetProcessById($id); $q.WaitForExit(); $h = [IO.File]::Open($f, 'Open', 'Read', 'Read'); Start-Sleep 60; $h.Dispose() } -ArgumentList $appId, $dae
Start-Sleep 1
$p = Start-Process $New '/S /R /ARGS --background' -PassThru; $null = $p.Handle; $p.WaitForExit()
Start-Sleep 10
Say "new installer, file taken late: code $($p.ExitCode), same files $($before -eq (Hashes)) | $(Procs)"
$p = Start-Process $New '/S /R /ARGS --background' -PassThru; $null = $p.Handle; $at = Get-Date; $p.WaitForExit()
Say "launched again at once: code $($p.ExitCode) after $(((Get-Date) - $at).TotalSeconds) s | $(Procs)"
Receive-Job $job -Wait
$p = Start-Process $New '/S /R' -PassThru; $null = $p.Handle; $p.WaitForExit(); Start-Sleep 10
Say "file free, asked by the player: code $($p.ExitCode), same files $($before -eq (Hashes)) | $(Procs)"
