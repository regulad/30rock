# run.ps1's test, as the sandbox's signed-in user (Windows PowerShell 5.1),
# whose programs all run elevated. Copied from srtrelay-sync-frontend's
# (test/sandbox/install.ps1 in regulad/srtrelay-sync-frontend), without its
# Clock page. Installs the MSI through its pages, as someone installing it by
# hand does, beside a stand-in for vMix, and opens 30rock from its Done page;
# then repairs it, and removes it, while 30rock runs, which has to quit first.
# Between them, the stand-in's start has to open 30rock, and its exit close
# it, through the tasks the MSI registers, and silent repairs untick one and
# keep it unticked. The removal disables the auditing. With -From, an older
# MSI, installs that one first, with 30rock running, so that the pages upgrade
# it, and checks that the older one then refuses to install over it.
param(
    # The MSI's file name, in C:\msi.
    [Parameter(Mandatory)] [string] $Msi,
    # An older MSI's file name, in C:\from.
    [string] $From
)

. C:\kit\guest.ps1
Start-Transcript -Path "$out\install.txt" | Out-Null

$package = "C:\msi\$Msi"
# The MSI's version, from its name (installer/src/main.rs).
$version = $Msi -replace '^30rock-(.+)-x64\.msi$', '$1'
$uninstall = 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*'

# The products installed under 30rock's name, with their versions.
function Get-Installed {
    @(Get-ItemProperty $uninstall | Where-Object DisplayName -EQ '30rock')
}

# Fails unless $Process has exited.
function Assert-Quit([Diagnostics.Process] $Process, [string] $When, [string] $Log) {
    Get-QuitLines $Log
    if (-not $Process.HasExited) { throw "30rock still runs after $When" }
}

# Fails unless one copy of the installed 30rock runs, and returns it.
function Assert-Running([string] $How) {
    $frontend = Wait-Frontend
    if ($frontend.Path -ne $Exe) { throw "$How started $($frontend.Path), not $Exe" }
    # To the transcript, not into what this returns.
    "$How started 30rock ($($frontend.Id))" | Out-Host
    $frontend
}

try {
    $env:DO_NOT_TRACK = '1'
    [Win]::SetCursorPos(0, 0) | Out-Null

    $older = $null
    if ($From) {
        if ((Invoke-Msi '/i', "`"C:\from\$From`"" 'msi-older.log') -ne 0) { throw "the older MSI didn't install" }
        Start-Process $Exe
        $older = Wait-Frontend
        "older: $((Get-Item $Exe).VersionInfo.ProductVersion), running ($($older.Id))"
    }

    Install-FakeVMix
    if ((Get-Auditing 'Process Creation') -ne 'No Auditing') { throw "Process Creation is audited before setup" }

    # Through the pages, with vMix's two checkboxes and Done's Open ticked, as
    # they are by default.
    $setup = Start-Setup $package 'msi-install.log'
    foreach ($title in 'License', 'Privacy') { Push-Button (Wait-Page $setup $title) 'Next' }
    $vmix = Wait-Page $setup 'vMix'
    foreach ($label in 'Open 30rock when vMix starts', 'Close it when vMix closes') { Assert-Box $vmix $label $true }
    if ($null -eq (Find-Control $vmix "vMix is installed: $VMixExe")) { throw "the vMix page doesn't say where vMix is" }
    Push-Button $vmix 'Install'
    $done = Wait-Page $setup 'Done' 600
    if ($null -eq (Find-Control $done '30rock is installed.*')) { throw "the Done page doesn't say it's installed" }
    Assert-Box $done 'Open 30rock' $true
    Complete-Setup $setup $done
    'installed through the pages'
    if ($older) { Assert-Quit $older 'the upgrade' 'msi-install.log' }
    $frontend = Assert-Running 'Done'

    # A function returns one item bare, whose Count Windows PowerShell 5.1
    # leaves empty.
    $installed = @(Get-Installed)
    $installed | ForEach-Object { "installed: $($_.DisplayName) $($_.DisplayVersion)" }
    if ($installed.Count -ne 1) { throw "$($installed.Count) products are installed under 30rock's name" }
    $product = (Get-Item $Exe).VersionInfo.ProductVersion
    if ($product -ne $version) { throw "the installed 30rock is $product, not $version" }
    foreach ($file in 'LICENSE.md', 'PRIVACY.md', 'THIRD-PARTY-NOTICES.txt') {
        if (-not (Test-Path "$Folder\$file")) { throw "$file isn't installed" }
    }
    $target = (New-Object -ComObject WScript.Shell).CreateShortcut($Shortcut).TargetPath
    if ($target -ne $Exe) { throw "the Start menu's shortcut opens $target" }
    Get-VMixLines 'msi-install.log'
    $both = 'Close with vMix', 'Open with vMix'
    Assert-VMixTasks 'the install' $both

    # A repair replaces every file, 30rock's too, so it has to quit
    # first. Where it doesn't, the file is replaced at the next restart, and
    # msiexec exits with 3010. Silent, it keeps vMix's checkboxes as they
    # were (CheckVMix in the execute sequence).
    if ((Invoke-Msi '/fa', "`"$package`"" 'msi-repair.log') -ne 0) { throw "the repair didn't finish" }
    Assert-Quit $frontend 'the repair' 'msi-repair.log'
    Get-VMixLines 'msi-repair.log'
    Assert-VMixTasks 'the repair' $both

    # vMix's start opens 30rock, through its task, and its exit closes
    # it. A start beside a running copy does nothing.
    $fakeVMix = Start-FakeVMix
    $frontend = Assert-Running "vMix's start"
    $again = Start-Process $Exe -PassThru -ArgumentList '--start'
    if (-not (Wait-Exit $again 15)) { throw '--start beside a running copy kept running' }
    if ((Get-Frontend).Count -ne 1) { throw "--start beside a running copy left $((Get-Frontend).Count) copies" }
    '--start beside a running copy did nothing'
    Stop-Process -Id $fakeVMix.Id
    if (-not (Wait-Exit $frontend 60)) { throw "30rock still runs after vMix's exit" }
    "vMix's exit closed 30rock"
    $task = Get-ScheduledTask -TaskPath $TaskFolder -TaskName 'Open with vMix'
    "the open task runs for $($task.Principal.GroupId), $($task.Settings.MultipleInstances)"

    # Unticked silently, the open task goes, and a silent repair after it
    # keeps it unticked. /f ignores properties on the command line
    # (Microsoft Learn, "Command-Line Options"), so this repair is /i with
    # REINSTALL.
    if ((Invoke-Msi '/i', "`"$package`"", 'REINSTALL=ALL', 'REINSTALLMODE=omus', 'OPENWITHVMIX=""' 'msi-repair-untick.log') -ne 0) { throw "the repair that unticks didn't finish" }
    Get-VMixLines 'msi-repair-untick.log'
    Assert-VMixTasks 'the repair that unticks' 'Close with vMix'
    if ((Invoke-Msi '/fa', "`"$package`"" 'msi-repair-again.log') -ne 0) { throw "the repair after it didn't finish" }
    Get-VMixLines 'msi-repair-again.log'
    Assert-VMixTasks 'the repair after it' 'Close with vMix'

    Start-Process $Shortcut
    $frontend = Assert-Running 'the Start menu'

    # Removed, while it runs: everything goes but its settings and logs, and
    # with Disable auditing ticked, the auditing goes too.
    $data = "$env:LOCALAPPDATA\30rock"
    if (-not (Test-Path "$data\log.txt")) { throw "30rock wrote no log in $data" }
    if ((Invoke-Msi '/x', "`"$package`"", 'DISABLEAUDITING=1' 'msi-remove.log') -ne 0) { throw "the removal didn't finish" }
    Assert-Quit $frontend 'the removal' 'msi-remove.log'
    Get-VMixLines 'msi-remove.log'
    foreach ($left in $Folder, $Shortcut, $Record) { if (Test-Path $left) { throw "$left is left after the removal" } }
    if (@(Get-Installed).Count -ne 0) { throw 'the removal left 30rock listed as installed' }
    if (-not (Test-Path "$data\log.txt")) { throw "the removal took $data" }
    if ((Get-VMixTasks).Count -ne 0) { throw "the removal left the tasks $((Get-VMixTasks) -join ', ')" }
    $scheduler = New-Object -ComObject Schedule.Service
    $scheduler.Connect()
    $folderLeft = try { $null = $scheduler.GetFolder($TaskFolder.TrimEnd('\')); $true } catch { $false }
    if ($folderLeft) { throw "the removal left Task Scheduler's folder $TaskFolder" }
    foreach ($name in $Subcategories.Keys) {
        if ((Get-Auditing $name) -ne 'No Auditing') { throw "$name is still audited after the removal disabled it" }
    }
    'removed, but for its settings and logs, with the auditing disabled'

    if ($From) {
        if ((Invoke-Msi '/i', "`"$package`"" 'msi-reinstall.log') -ne 0) { throw "the MSI didn't install again" }
        # 1603, where the launch condition refuses (installer/src/main.rs).
        $code = Invoke-Msi '/i', "`"C:\from\$From`"" 'msi-downgrade.log'
        if ($code -ne 1603) { throw "the older MSI ended with $code over the newer, not 1603" }
        if (-not (Select-String -Path "$out\msi-downgrade.log" -Pattern 'A newer version of 30rock is already installed' -Quiet)) {
            throw "the older MSI didn't say a newer version is installed"
        }
        "the older MSI refused to install over the newer"
        if ((Get-Item $Exe).VersionInfo.ProductVersion -ne $version) { throw 'the refused downgrade changed the installed 30rock' }
    }
    'install finished'
} catch {
    "FAILED: $_"
    Save-Screen 'screen-failed'
} finally {
    Stop-Transcript | Out-Null
    New-Item -ItemType File -Force "$out\install.done" | Out-Null
}
