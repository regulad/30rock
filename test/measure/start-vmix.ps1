<#
.SYNOPSIS
Starts vMix on a desktop of its own, out of sight, with a preset.

.DESCRIPTION
vMix's window would cover the screen of whoever uses the computer while a
measurement runs, so this starts it on a Win32 desktop the script makes
(CreateDesktopW, in the interactive window station), which nothing ever
shows: test/sandbox/hidden-desktop.ps1, which the sandbox's test shares. The
measurements drive it through its HTTP API (vmix.psm1), and through its
windows from a helper on the same desktop (ui/invoke-helper.ps1).

Nothing can click a dialog vMix shows there. It returns once vMix's API
names the preset and lists as many inputs as the preset holds. It fails if
vMix exits or the API doesn't answer so within -TimeoutSeconds. However it
fails, or if it's interrupted, it runs stop-vmix.ps1 before returning, so
that no vMix is left running where nobody can see it. It refuses to start
while vMix runs, or while the desktop still exists, which would mean
something from an earlier run is still on it.

vMix still runs as the user, on the user's own settings, and rewrites them
(vmix-files.ps1 lists which). So this copies each of those files beside
itself, with .30rock-backup appended, before vMix starts, and stop-vmix.ps1
puts them back. It refuses to start while a backup is still there, its own
or srtrelay-sync-frontend's, which would mean a run that was never stopped,
so that a backup is never overwritten with a test's state.

Stop vMix with stop-vmix.ps1 when done.

Copied from srtrelay-sync-frontend's (test/measure/start-vmix.ps1 in
regulad/srtrelay-sync-frontend), without its -Setting, on a desktop of its
own name.

.EXAMPLE
./test/measure/start-vmix.ps1 -Preset C:\path\to\measure.vmix
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory)] [string] $Preset,
    [string] $VMix = 'C:\Program Files (x86)\vMix\vMix64.exe',
    # The desktop's name, in the interactive window station, WinSta0.
    [string] $Desktop = '30rock-measure',
    [int] $TimeoutSeconds = 60
)
$ErrorActionPreference = 'Stop'
$Preset = (Resolve-Path -LiteralPath $Preset).ProviderPath
$presetInputs = ([xml] (Get-Content -LiteralPath $Preset -Raw)).SelectNodes('/XML/Input').Count

if (Get-Process -Name vMix64, vMix -ErrorAction SilentlyContinue) {
    throw 'vMix is already running: one vMix at a time holds port 8088.'
}

. (Join-Path $PSScriptRoot '..\sandbox\hidden-desktop.ps1')
if ([HiddenDesktop]::Exists($Desktop)) {
    throw "WinSta0\$Desktop still exists, so something from an earlier run is still on it: run stop-vmix.ps1."
}
. (Join-Path $PSScriptRoot 'vmix-files.ps1')
foreach ($file in Get-VMixUserFile) {
    foreach ($suffix in $VMixBackupSuffix, $VMixOtherBackupSuffix) {
        if (Test-Path -LiteralPath "$file$suffix") {
            throw "$file$suffix exists: the run that made it was never stopped, so put it back first."
        }
    }
}

# From the first backup on, anything short of vMix answering with the preset
# loaded, an interruption included (which skips catch, but not finally),
# stops vMix and puts the files back.
$started = $false
$id = $null
try {
    foreach ($file in Get-VMixUserFile) {
        if (Test-Path -LiteralPath $file) { Copy-Item -LiteralPath $file -Destination "$file$VMixBackupSuffix" }
    }

    $id = [HiddenDesktop]::Start($Desktop, $VMix, "`"$VMix`" `"$Preset`"", (Split-Path -LiteralPath $VMix))
    Write-Verbose "vMix started on WinSta0\$Desktop as process $id"

    $deadline = (Get-Date).AddSeconds($TimeoutSeconds)
    while ($true) {
        if (-not (Get-Process -Id $id -ErrorAction SilentlyContinue)) { throw "vMix (process $id) exited while starting" }
        try {
            [xml]$state = (Invoke-WebRequest -Uri 'http://127.0.0.1:8088/api' -UseBasicParsing -TimeoutSec 2).Content
            if ($state.vmix.preset -eq $Preset -and $state.SelectNodes('/vmix/inputs/input').Count -ge $presetInputs) { break }
        } catch { }
        if ((Get-Date) -gt $deadline) {
            $windows = [HiddenDesktop]::Windows($Desktop) -join '; '
            throw "vMix's API didn't answer with the preset's $presetInputs inputs loaded within $TimeoutSeconds s. Visible windows on its desktop: $windows"
        }
        Start-Sleep -Seconds 1
    }
    $started = $true
} finally {
    if (-not $started) {
        # A warning, so that the failure that brought us here still shows.
        $stop = @{ Desktop = $Desktop }
        if ($id) { $stop.Id = $id }
        try { & (Join-Path $PSScriptRoot 'stop-vmix.ps1') @stop }
        catch { Write-Warning "stop-vmix.ps1 failed too: $_" }
    }
}
Get-Process -Id $id
