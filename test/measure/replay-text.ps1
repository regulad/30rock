<#
.SYNOPSIS
Tests how vMix's Replay takes an event's angle text from its API, and how an
event's in and out points relate to the computer's clock.

.DESCRIPTION
What 30rock writes into Replay's events, tried on vMix out of sight
(start-vmix.ps1), in a session of its own:

1. In a temporary folder, it writes an empty preset, and a Replay session
   folder holding a session file that sets only the recording format: vMix's
   own output size and frame interval, from its user.config, at -BitRate.
2. It starts vMix on the preset, adds a Replay input on the session folder
   (ui/add-replay.ps1), and chooses Output 1 to Output 4 as its four cameras
   (ui/configure-replay.ps1), through vMix's windows from a helper on its
   desktop: vMix's API can do neither. Replay's camera list offered only
   vMix's outputs, not its color inputs (vMix 30.0.0.38).
3. It records, and marks -Marks events with ReplayMarkInOut, of 1 to 4
   seconds each. Around each call it reads the computer's clock and
   /ReplayAPI/'s nowTimecode, and compares the event's in and out points,
   from /ReplayEventsAPI/, against them (timing.csv).
4. It calls ReplaySetEventTextCameraByID, and a few others, with each case
   below, and after each one compares every event's angle texts, from
   /ReplayEventsAPI/, with what the case expects (text.csv). A case that
   doesn't do what it expects is reported, with what vMix did.
5. However that goes, it stops vMix and puts back the user's files
   (stop-vmix.ps1), and removes the temporary folder, recordings and all.

Each case's expectation is what vMix 30.0.0.38 did (2026-12-15), so a
difference is a change in vMix, or in this computer's setup:
- An event's ID is a number: 0011, 011 and 11 each name event 11, however
  many digits the session shows (its replay2.xml's idDigits: 3 in a new
  session).
- Event 0, the session's first, can't be named: ReplaySetEventTextCameraByID
  and ReplaySetEventCamerasByID leave it alone, whether given 0, 00 or 0000.
  ReplaySelectFirstEvent, then ReplaySetSelectedEventTextCamera, reaches the
  event first in Replay's list, which a new session sorts by in point
  (replay2.xml's sortEvents): event 0 only where no other starts earlier.
- Setting angles 2 to 4 leaves angle 1 as it was.
- Only the first two commas split Value: 5,2,a,b,c sets a,b,c.
- Spaces, punctuation and letters outside ASCII, sent percent-encoded as
  UTF-8, come back as sent, and /ReplayEventsAPI/'s bytes are UTF-8, as
  30rock reads them (events.xml is those bytes).
- An angle that was never set reads `-`. An empty text sets the empty
  string, which isn't `-`; `-` sets `-`. A Value without a text, an empty
  Value, an angle outside 1 to 4 and an ID no event has change nothing, with
  200. No Value at all is a 500.

What the marks gave (vMix 30.0.0.38, 2026-12-15, timing.csv): an event's
out point is Replay's nowTimecode at the call, 0.03 to 0.11 s after the
nowTimecode read just before or after it, and its in point is the out point
less the seconds asked for, to 0.01 or 0.02 s. Neither is the clock at the
call: nowTimecode trailed it by 0 to 3.2 s, falling behind for 4 to 6 s at
a time, then catching up at once. In and out points have hundredths of a second, and
no date; nowTimecode has thousandths, and the date. Both are local time.

.PARAMETER OutputFolder
Where timing.csv, text.csv, events.xml (/ReplayEventsAPI/ at the end),
replay.xml (/ReplayAPI/ at the end), run.json and ui.log go. Never vMix's
storage folder, which Nextcloud syncs on Parker's machine.

.PARAMETER Marks
How many events to mark: at least 12, since the cases name events up to 11.

.PARAMETER BitRate
Replay's recording bit rate, in Mbps, for each of its four cameras.

.EXAMPLE
./test/measure/replay-text.ps1 -OutputFolder E:\measure\replay-text-1
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory)] [string] $OutputFolder,
    [ValidateRange(12, 100)] [int] $Marks = 12,
    [int] $BitRate = 10
)
$ErrorActionPreference = 'Stop'
$OutputFolder = (New-Item -ItemType Directory -Force -Path $OutputFolder).FullName
Import-Module (Join-Path $PSScriptRoot 'vmix.psm1') -Force
. (Join-Path $PSScriptRoot 'vmix-files.ps1')
. (Join-Path $PSScriptRoot '..\sandbox\hidden-desktop.ps1')
# start-vmix.ps1's desktop.
$desktop = '30rock-measure'

# vMix's output format, from its settings: FrameRate is a frame's length in
# 100 ns units, and OutputSize its width x height.
$config = Get-VMixUserFile | Where-Object { $_ -like '*\user.config' } | ForEach-Object { Get-Item -LiteralPath $_ } | Sort-Object LastWriteTime | Select-Object -Last 1
if (-not $config) { throw "no vMix user.config: start vMix once, and set its output format" }
[xml] $settings = Get-Content -LiteralPath $config.FullName -Raw
function Get-Setting([string] $name) { $settings.SelectSingleNode("//setting[@name='$name']/value").InnerText }
$interval = [int64] (Get-Setting 'FrameRate')
$width, $height = (Get-Setting 'OutputSize') -split 'x' | ForEach-Object { [int] $_ }

$invariant = [Globalization.CultureInfo]::InvariantCulture
# The events of Replay's first list, as /ReplayEventsAPI/ gives them: each
# one's ID, in and out points, and angle texts.
function Get-ReplayEvent {
    [xml] $events = Get-VMixReplayPage ReplayEventsAPI
    foreach ($entry in $events.SelectNodes("/events/list[@number='1']/event")) {
        [pscustomobject]@{
            Id = [int] $entry.id; In = $entry.inPoint; Out = $entry.outPoint
            Text = @($entry.SelectNodes('description') | ForEach-Object InnerText)
        }
    }
}
# /ReplayAPI/'s nowTimecode, as a local time.
function Get-ReplayNow {
    [xml] $replay = Get-VMixReplayPage ReplayAPI
    [datetime]::ParseExact($replay.replay.nowTimecode, 'yyyy-MM-ddTHH:mm:ss.fff', $invariant)
}
# An in or out point, which has no date, as the local time nearest -Near.
function ConvertFrom-ReplayPoint([string] $point, [datetime] $near) {
    $time = $near.Date + [timespan]::ParseExact($point, 'hh\:mm\:ss\.ff', $invariant)
    if (($time - $near).TotalHours -gt 12) { $time = $time.AddDays(-1) }
    elseif (($near - $time).TotalHours -gt 12) { $time = $time.AddDays(1) }
    $time
}

$work = [IO.Directory]::CreateTempSubdirectory('30rock-replay-text-').FullName
$log = Join-Path $OutputFolder 'ui.log'
$run = [ordered]@{ Started = (Get-Date).ToString('o'); Marks = $Marks; Format = "${width}x$height, $interval x 100 ns"; BitRate = $BitRate }
$timing = @(); $text = @()
try {
    $preset = Join-Path $work 'replay-text.vmix'
    Set-Content -LiteralPath $preset -Value @('<XML>', '  <Version>9</Version>', '</XML>')
    $session = (New-Item -ItemType Directory -Path (Join-Path $work 'session')).FullName
    # The elements and the version are those vMix 30.0.0.38 wrote in a
    # session's replay2.xml.
    Set-Content -LiteralPath (Join-Path $session 'replay2.xml') -NoNewline -Value (
        "<replay><version>3</version><video><width>$width</width><height>$height</height><interval>$interval</interval>" +
        "<bitRate>$BitRate</bitRate><fieldOrder>0</fieldOrder><fileFormat>0</fileFormat></video></replay>")

    $vmix = $null
    try {
        $vmix = & (Join-Path $PSScriptRoot 'start-vmix.ps1') -Preset $preset -Desktop $desktop
        $state = Get-VMixState
        $run.VMix = "$($state.vmix.version) $($state.vmix.edition)"
        $helper = Join-Path $PSScriptRoot 'ui\invoke-helper.ps1'
        & $helper -Script (Join-Path $PSScriptRoot 'ui\add-replay.ps1') -Log $log -Desktop $desktop -Arguments @{ SessionFolder = $session }
        if (-not (Get-VMixInput | Where-Object type -eq 'Replay')) { throw 'vMix has no Replay input after Add Input' }
        & $helper -Script (Join-Path $PSScriptRoot 'ui\configure-replay.ps1') -Log $log -Desktop $desktop -Arguments @{ Cameras = 'Output 1|Output 2|Output 3|Output 4' }

        # Replay may take a moment to take its cameras after OK.
        $deadline = (Get-Date).AddSeconds(10)
        while ($true) {
            try { Invoke-VMixFunction ReplayStartRecording; break }
            catch { if ((Get-Date) -gt $deadline) { throw }; Start-Sleep -Seconds 1 }
        }
        $run.RecordingStarted = (Get-Date).ToString('o')
        # Longer than the longest event, so that each starts after the
        # recording does.
        Start-Sleep -Seconds 6

        # Marking: the in and out points against the clock.
        $calls = foreach ($i in 0..($Marks - 1)) {
            $seconds = 1 + $i % 4
            $nowBefore = Get-ReplayNow
            $clockBefore = Get-Date
            Invoke-VMixFunction ReplayMarkInOut @{ Value = $seconds }
            $clockAfter = Get-Date
            $nowAfter = Get-ReplayNow
            [pscustomobject]@{ Id = $i; Seconds = $seconds; NowBefore = $nowBefore; ClockBefore = $clockBefore; ClockAfter = $clockAfter; NowAfter = $nowAfter }
            Start-Sleep -Milliseconds 700
        }
        $events = @(Get-ReplayEvent)
        if ($events.Count -ne $Marks) { throw "Replay has $($events.Count) events after $Marks marks" }
        $timing = foreach ($call in $calls) {
            $entry = $events | Where-Object Id -eq $call.Id
            if (-not $entry) { throw "no event $($call.Id) among $($events.Id -join ',')" }
            $clock = $call.ClockBefore + ($call.ClockAfter - $call.ClockBefore) / 2
            $in = ConvertFrom-ReplayPoint $entry.In $clock
            $out = ConvertFrom-ReplayPoint $entry.Out $clock
            [pscustomobject]@{
                Id = $call.Id; Seconds = $call.Seconds; In = $entry.In; Out = $entry.Out
                Call = '{0:HH:mm:ss.fff}-{1:HH:mm:ss.fff}' -f $call.ClockBefore, $call.ClockAfter
                NowBefore = $call.NowBefore.ToString('HH:mm:ss.fff'); NowAfter = $call.NowAfter.ToString('HH:mm:ss.fff')
                OutLessCall = [Math]::Round(($out - $clock).TotalSeconds, 3)
                OutLessNowBefore = [Math]::Round(($out - $call.NowBefore).TotalSeconds, 3)
                OutLessNowAfter = [Math]::Round(($out - $call.NowAfter).TotalSeconds, 3)
                LengthLessSeconds = [Math]::Round(($out - $in).TotalSeconds - $call.Seconds, 3)
                CallTook = [Math]::Round(($call.ClockAfter - $call.ClockBefore).TotalSeconds, 3)
            }
        }

        # The angle texts: each case's call, then every event's texts against
        # what the case expects.
        $model = @{}
        foreach ($entry in $events) { $model[$entry.Id] = [string[]] $entry.Text }
        # The event first in Replay's list, sorted by in point.
        $clock = Get-Date
        $first = ($timing | Sort-Object { ConvertFrom-ReplayPoint $_.In $clock } | Select-Object -First 1).Id
        $other = 'Mr. Example! A_x-y_z Zo' + [char] 0xEB + ' ' + [char] 0x65E5 + [char] 0x672C
        $cases = @(
            @{ Value = '0011,2,four-digit'; Id = 11; Angle = 2; Text = 'four-digit'; Note = 'four digits, as Replay may show an ID' }
            @{ Value = '011,3,three-digit'; Id = 11; Angle = 3; Text = 'three-digit'; Note = 'three digits, as a new session shows an ID' }
            @{ Value = '11,4,short'; Id = 11; Angle = 4; Text = 'short'; Note = 'no leading zeros' }
            @{ Value = '10,1,angle one'; Id = 10; Angle = 1; Text = 'angle one'; Note = 'angle 1, the operator''s' }
            @{ Value = '10,2,two'; Id = 10; Angle = 2; Text = 'two'; Note = 'angle 1 stays as it was' }
            @{ Value = '10,3,three'; Id = 10; Angle = 3; Text = 'three'; Note = 'angle 1 stays as it was' }
            @{ Value = '10,4,four'; Id = 10; Angle = 4; Text = 'four'; Note = 'angle 1 stays as it was' }
            @{ Value = '5,2,a,b,c'; Id = 5; Angle = 2; Text = 'a,b,c'; Note = 'only the first two commas split Value' }
            @{ Value = "6,2,$other"; Id = 6; Angle = 2; Text = $other; Note = 'spaces, punctuation and letters outside ASCII' }
            @{ Value = '7,2,3k1a2o'; Id = 7; Angle = 2; Text = '3k1a2o'; Note = '30rock''s angle 2' }
            @{ Value = '7,3,A_Mr. Example!'; Id = 7; Angle = 3; Text = 'A_Mr. Example!'; Note = '30rock''s angle 3' }
            @{ Value = '7,4,12:31-12:45'; Id = 7; Angle = 4; Text = '12:31-12:45'; Note = '30rock''s angle 4' }
            @{ Value = '7,2,'; Id = 7; Angle = 2; Text = ''; Note = 'an empty text sets the empty string' }
            @{ Value = '7,3,-'; Id = 7; Angle = 3; Text = '-'; Note = '- sets -, as an angle never set reads' }
            @{ Value = '7,4'; Note = 'no text: nothing changes' }
            @{ Value = ''; Note = 'an empty Value: nothing changes' }
            @{ Value = $null; Status = 500; Note = 'no Value: a 500, and nothing changes' }
            @{ Value = '0,2,zero'; Note = 'event 0 can''t be named' }
            @{ Value = '0000,2,zero'; Note = 'event 0 can''t be named, in four digits either' }
            @{ Value = '9999,2,missing'; Note = 'an ID no event has: nothing changes' }
            @{ Value = '7,5,five'; Note = 'an angle past the session''s four: nothing changes' }
            @{ Value = '7,0,zero'; Note = 'angle 0: nothing changes' }
            @{ Function = 'ReplaySetEventCamerasByID'; Value = '0,1,2'; Note = 'event 0 can''t be named by this function either'; Angles = $true }
            @{ Function = 'ReplaySelectFirstEvent'; Then = 'ReplaySetSelectedEventTextCamera'; Value = '2,first'; Id = $first; Angle = 2; Text = 'first'; Note = "the event with the earliest in point, $first, through its selection" }
        )
        $text = foreach ($case in $cases) {
            $function = if ($case.Function) { $case.Function } else { 'ReplaySetEventTextCameraByID' }
            if ($case.Then) {
                Invoke-VMixFunction $function
                $function = $case.Then
            }
            $parameters = if ($null -eq $case.Value) { @{} } else { @{ Value = $case.Value } }
            $anglesBefore = if ($case.Angles) { (Get-VMixReplayPage ReplayEventsAPI) } else { $null }
            $response = Invoke-VMixRequest $function $parameters
            Start-Sleep -Milliseconds 300
            if ($null -ne $case.Id) { $model[$case.Id][$case.Angle - 1] = $case.Text }
            $now = @(Get-ReplayEvent)
            $differences = @(foreach ($entry in $now) {
                $expected = $model[$entry.Id]
                for ($a = 0; $a -lt [Math]::Max($expected.Count, $entry.Text.Count); $a++) {
                    if ($expected[$a] -cne $entry.Text[$a]) { "event $($entry.Id) angle $($a + 1) reads '$($entry.Text[$a])', not '$($expected[$a])'" }
                }
            })
            if ($case.Angles -and (Get-VMixReplayPage ReplayEventsAPI) -ne $anglesBefore) { $differences += 'an event''s angles changed' }
            $status = if ($case.Status) { $case.Status } else { 200 }
            if ($response.StatusCode -ne $status) { $differences += "vMix answered $($response.StatusCode), not $status" }
            # The texts as vMix has them, so that the next case starts from them.
            foreach ($entry in $now) { $model[$entry.Id] = [string[]] $entry.Text }
            [pscustomobject]@{
                Function = $function; Value = $(if ($null -eq $case.Value) { '(none)' } else { $case.Value }); Note = $case.Note
                Status = "$($response.StatusCode) $($response.Content)"; AsExpected = -not $differences.Count; Differences = $differences -join '; '
            }
        }
        # The events' page as its bytes, which 30rock's client takes as UTF-8: the page declares
        # no encoding of its own.
        $page = Get-VMixReplayPageBytes ReplayEventsAPI
        $run.EventsContentType = $page.ContentType
        [IO.File]::WriteAllBytes((Join-Path $OutputFolder 'events.xml'), $page.Bytes)
        $decoded = try { [Text.UTF8Encoding]::new($false, $true).GetString($page.Bytes) } catch { $null }
        $differences = @(
            if ($null -eq $decoded) { 'the page''s bytes aren''t UTF-8' }
            elseif (-not $decoded.Contains($other)) { 'the page''s bytes, read as UTF-8, don''t hold event 6''s angle 2' }
            if ($decoded -match '^<\?xml[^>]*encoding="(?<encoding>[^"]+)"' -and $Matches.encoding -ne 'utf-8') { "the page declares $($Matches.encoding)" }
        )
        $text = @($text) + [pscustomobject]@{
            Function = '(the events page)'; Value = '(its bytes)'; Note = 'UTF-8, as 30rock reads it'
            Status = $page.ContentType; AsExpected = -not $differences.Count; Differences = $differences -join '; '
        }
        Invoke-VMixFunction ReplayStopRecording
        (Get-VMixReplayPage ReplayAPI) | Set-Content -LiteralPath (Join-Path $OutputFolder 'replay.xml') -Encoding utf8
    } finally {
        # start-vmix.ps1 stops what it started when it fails, so only a vMix
        # that started, or anything left on its desktop, is stopped here.
        $stop = @{ Desktop = $desktop }
        if ($vmix) { $stop.Id = $vmix.Id }
        if ($vmix -or [HiddenDesktop]::Exists($desktop)) { & (Join-Path $PSScriptRoot 'stop-vmix.ps1') @stop }
    }
} finally {
    Remove-VMixWorkFolder -Path $work
    $run | ConvertTo-Json | Set-Content -LiteralPath (Join-Path $OutputFolder 'run.json')
}

$timing | Export-Csv -LiteralPath (Join-Path $OutputFolder 'timing.csv') -NoTypeInformation -Encoding utf8
$text | Export-Csv -LiteralPath (Join-Path $OutputFolder 'text.csv') -NoTypeInformation -Encoding utf8

Write-Host "vMix $($run.VMix)"
Write-Host 'In and out points, against the clock (seconds; out less the call''s midpoint, less nowTimecode before and after it):'
$timing | Format-Table Id, Seconds, In, Out, Call, NowBefore, NowAfter, OutLessCall, OutLessNowBefore, OutLessNowAfter, LengthLessSeconds -AutoSize | Out-String -Width 220 | Write-Host
foreach ($column in 'OutLessCall', 'OutLessNowBefore', 'OutLessNowAfter', 'LengthLessSeconds') {
    $values = @($timing | ForEach-Object $column | Sort-Object)
    Write-Host ('{0}: {1} to {2}, median {3}' -f $column, $values[0], $values[-1], $values[[int][Math]::Floor($values.Count / 2)])
}
Write-Host 'Angle texts:'
$text | Format-Table Function, Value, AsExpected, Status, Note -AutoSize | Out-String -Width 220 | Write-Host
$failed = @($text | Where-Object { -not $_.AsExpected })
foreach ($case in $failed) { Write-Warning "$($case.Function) '$($case.Value)': $($case.Differences)" }
Write-Host "$($text.Count - $failed.Count) of $($text.Count) cases as expected."
