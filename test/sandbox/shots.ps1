# screenshots.ps1's screenshots, as the sandbox's signed-in user (Windows
# PowerShell 5.1). Copied from srtrelay-sync-frontend's (test/sandbox/shots.ps1
# in regulad/srtrelay-sync-frontend), without its Clock page, and with 30rock's
# window as Done opens it. Installs the MSI through its pages, as someone
# installing it by hand does, beside install.ps1's stand-in for vMix and one
# for vMix's API; saves 30rock's window, idle, once its vMix line says vMix is
# answering, and quits it; then opens setup again, for the page that repairs or
# removes it, and repairs it. Saves the vMix and Done pages, 30rock's window,
# and the Repair or remove page as PNGs in C:\out, with the MSI's logs.
param(
    # The MSI's file name, in C:\msi.
    [Parameter(Mandatory)] [string] $Msi
)

. C:\kit\guest.ps1
Start-Transcript -Path "$out\shots.txt" | Out-Null

$package = "C:\msi\$Msi"
# 30rock's status lines, idle beside the stand-ins (matchLine and vmixLine in
# cmd/30rock/status.go).
$idle = 'Not following a match'
$answering = "vMix $FakeVMixVersion ($FakeVMixEdition) is answering"

# 30rock's window, once $Process shows it with both lines as they should read
# idle.
function Wait-Idle([Diagnostics.Process] $Process, [int] $Seconds = 30) {
    $sw = [Diagnostics.Stopwatch]::StartNew()
    do {
        foreach ($w in [Win]::TopLevel()) {
            if ([Win]::Pid($w) -ne $Process.Id -or -not [Win]::IsWindowVisible($w) -or $null -eq (Find-Control $w 'Start/Restart')) { continue }
            if ($null -ne (Find-Control $w $idle) -and $null -ne (Find-Control $w $answering)) {
                # Drawn whole.
                Start-Sleep -Seconds 1
                return $w
            }
            $window = $w
        }
        if ($Process.HasExited) { throw "30rock exited ($($Process.ExitCode))" }
        Start-Sleep -Milliseconds 500
    } while ($sw.Elapsed.TotalSeconds -lt $Seconds)
    if (-not $window) { throw "30rock showed no window in $Seconds s" }
    $lines = [Win]::Children($window) | ForEach-Object { Get-ControlText $_ } | Where-Object { $_ }
    throw "30rock's window never read '$idle' and '$answering': $($lines -join ' | ')"
}

$api = $null
try {
    $env:DO_NOT_TRACK = '1'
    # A dialog starts with keyboard cues where the last input was the
    # keyboard's: ChronoTV's pages did until the pointer had moved.
    [Win]::SetCursorPos(0, 0) | Out-Null
    Install-FakeVMix
    $api = Start-FakeVMixApi

    # vMix is installed, so its two checkboxes are ticked, as is Done's Open.
    $setup = Start-Setup $package 'msi-install.log'
    foreach ($title in 'License', 'Privacy') { Push-Button (Wait-Page $setup $title) 'Next' }
    $vmix = Wait-Page $setup 'vMix'
    foreach ($label in 'Open 30rock when vMix starts', 'Close it when vMix closes') { Assert-Box $vmix $label $true }
    if ($null -eq (Find-Control $vmix "vMix is installed: $VMixExe")) { throw "the vMix page doesn't say where vMix is" }
    Save-Window $vmix 'installer-vmix'
    Push-Button $vmix 'Install'
    $done = Wait-Page $setup 'Done' 600
    if ($null -eq (Find-Control $done '30rock is installed.*')) { throw "the Done page doesn't say it's installed" }
    Assert-Box $done 'Open 30rock' $true
    Save-Window $done 'installer-done'
    Complete-Setup $setup $done
    'installed'

    # Done opens 30rock, which shows its window and follows no match until
    # Start/Restart. The keyboard's focus goes to Start/Restart, as
    # srtrelay-sync-frontend's screenshots have it, where the match's field
    # would hide its example while it has it. Walk gives a window its last
    # focus back as it's activated, so the window is activated first.
    $frontend = Wait-Frontend
    if ($frontend.Path -ne $Exe) { throw "Done started $($frontend.Path), not $Exe" }
    $window = Wait-Idle $frontend
    if (-not [Win]::Activate($window)) { "30rock's window isn't in the foreground, so it may be drawn inactive" }
    if (-not [Win]::Focus((Find-Control $window 'Start/Restart'))) { "couldn't share 30rock's input, so its focus stays where it was" }
    Start-Sleep -Milliseconds 500
    Save-Window $window 'window-idle'
    $quit = Start-Process $Exe -PassThru -ArgumentList '--quit'
    if (-not (Wait-Exit $quit 15)) { throw '--quit kept running' }
    if (-not (Wait-Exit $frontend 30)) { throw "30rock still runs after --quit" }
    'quit 30rock'

    # Opened again: vMix's two checkboxes are ticked, as the install left them.
    $setup = Start-Setup $package 'msi-maintenance.log'
    $page = Wait-Page $setup 'Repair or remove'
    foreach ($label in 'Open with vMix', 'Close with vMix') { Assert-Box $page $label $true }
    Assert-Box $page 'Disable auditing (not recommended)' $false
    Save-Window $page 'installer-maintenance'
    Push-Button $page 'Repair'
    $done = Wait-Page $setup 'Done' 600
    if ($null -eq (Find-Control $done '30rock is repaired.')) { throw "the Done page doesn't say it's repaired" }
    Complete-Setup $setup $done
    'repaired'
    'screenshots finished'
} catch {
    "FAILED: $_"
    try { Save-Screen 'screen-failed' } catch {}
} finally {
    if ($api) { Stop-Job $api; Remove-Job -Force $api }
    Stop-Transcript | Out-Null
    New-Item -ItemType File -Force "$out\shots.done" | Out-Null
}
