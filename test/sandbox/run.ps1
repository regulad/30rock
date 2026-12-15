<#
.SYNOPSIS
Tests the MSI in a fresh Windows Sandbox: installed through its pages,
repaired, removed and upgraded, with 30rock running.

.DESCRIPTION
In the sandbox:

1. setup.ps1, as SYSTEM, turns Smart App Control off and sets DO_NOT_TRACK,
   so that an MSI built with a DSN reports nothing.
2. install.ps1, as the sandbox's user, makes a stand-in for vMix (ping, as
   vMix64.exe, with vMix's uninstall entry), installs the MSI through its
   pages, whose Done page opens 30rock, and checks the tasks that open and
   close it with vMix. Then, with 30rock running each time, it repairs the
   MSI and removes it, and 30rock has to quit first, for a run that needs no
   restart. Between them, the stand-in's start has to open 30rock and its
   exit close it, and silent repairs untick a task and keep it unticked; the
   removal disables the auditing the tasks took. With -From, an older MSI, it
   installs that one first, with 30rock running, so that the pages upgrade
   it, and checks that the older one then refuses to install over it.

It runs out of sight: it starts itself again on a desktop that nothing
shows, where Windows Sandbox's window opens too (host.ps1), and stops what
it started there however it ends. If it's ended before it can, stop.ps1
does. It refuses to start while Windows Sandbox runs.

It exits 1 unless every step passes, and leaves what the sandbox kept (the
scripts' transcripts, the MSI's logs, a screenshot where a step failed) in a
temporary folder, whose path it prints.

It needs Windows Sandbox, with its `wsb` command (Windows 11 24H2 or later),
and the MSI, from `cargo run -p _30rock-msi`, unless -Msi names another.

.EXAMPLE
pwsh test/sandbox/run.ps1

.EXAMPLE
pwsh test/sandbox/run.ps1 -From E:\older\30rock-2026.12.12-x64.msi
#>
param(
    # The MSI. The newest in target\msi otherwise.
    [string] $Msi,
    # An older MSI, to upgrade from.
    [string] $From
)

. (Join-Path $PSScriptRoot 'host.ps1')
Enter-HiddenDesktop $PSCommandPath $PSBoundParameters

$Msi = Resolve-Msi $Msi
if ($From) { $From = (Resolve-Path $From).Path }

$work = [IO.Directory]::CreateTempSubdirectory('30rock-sandbox-').FullName
"MSI: $Msi"
if ($From) { "upgrading from: $From" }
"kept in: $work"

$passed = $false
$id = Start-KitSandbox $work $Msi $From
try {
    if (-not (Invoke-Guest $id $work System 'setup' '' 5)) { throw 'Setup failed.' }
    # What runs as the sandbox's user needs a desktop session.
    Connect-Sandbox $id
    $arguments = "-Msi $(Split-Path $Msi -Leaf)$($From ? " -From $(Split-Path $From -Leaf)" : '')"
    $passed = Invoke-Guest $id $work ExistingLogin 'install' $arguments 30
} finally {
    Stop-Sandbox $id
}
''
"kept in: $work"
if (-not $passed) { 'FAIL'; exit 1 }
'PASS'
