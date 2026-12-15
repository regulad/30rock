<#
.SYNOPSIS
Tiles a player's video around when a tick showed on their screen, to read D:
how far Valve's relay trails what the players saw.

.DESCRIPTION
Takes t_relay(Tick), when the relay had the tick, from what record-live.ps1
recorded (relay-clock.ps1 computes it), and decodes the player's video from
-Before seconds before t_relay - D to -After seconds after it. It writes
every -Every-th frame's crop of the HUD into one image, -Out, in rows of
-Columns, left to right, and prints each tile's frame stamp and t_relay less
the stamp. The tile where the event first shows gives D.

The video is one that ChronoTV stamped with ST 0604 timestamps, read with
video-stamps.ps1. Of several, the latest to start before the window is used.

The kill feed adds each entry at its bottom and drops the oldest from its
top, so a change at the top is an entry expiring, not a kill.

.PARAMETER Dir
The directory record-live.ps1 wrote.

.PARAMETER Tick
The event's tick, such as a kill's from read-live.ps1's summary.json. For
the HUD's clock, a tick where the game clock reads a whole second:
game_clock_zero_tick, plus tps for each second after it while the game isn't
paused.

.PARAMETER Video
The player's recordings, stamped by ChronoTV.

.PARAMETER Out
The image to write, such as a PNG.

.PARAMETER D
The guess of D to center the window on, in seconds.

.PARAMETER Region
KillFeed, the HUD's kill feed at the top left, or Clock, its game clock at
the top center, as crops of a 1920 x 1080 frame.

.PARAMETER Crop
FFmpeg's crop, as w:h:x:y, in place of -Region's.

.PARAMETER Before
Seconds of video before t_relay - D.

.PARAMETER After
Seconds of video after t_relay - D.

.PARAMETER Every
Tile every Every-th decoded frame: 6 at 59.94 fps is about 10 a second.

.PARAMETER Columns
Tiles in each row.
#>
param(
    [Parameter(Mandatory)][string]$Dir,
    [Parameter(Mandatory)][long]$Tick,
    [Parameter(Mandatory)][string[]]$Video,
    [Parameter(Mandatory)][string]$Out,
    [double]$D = 30,
    [ValidateSet('KillFeed', 'Clock')][string]$Region = 'KillFeed',
    [string]$Crop,
    [double]$Before = 2,
    [double]$After = 2,
    [int]$Every = 6,
    [int]$Columns = 4
)
$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'relay-clock.ps1') -Dir $Dir
. (Join-Path $PSScriptRoot 'video-stamps.ps1')
if (-not $Crop) { $Crop = @{ KillFeed = '360:200:0:190'; Clock = '120:40:900:0' }[$Region] }

$tRelay = Get-TRelay $Tick
$from = $tRelay - $D - $Before
# Each video's start, from its first stamped frame.
$videos = foreach ($v in $Video) {
    $first = Get-FrameStamps $v 0 0.1 | Where-Object { $null -ne $_.unix } | Select-Object -First 1
    if (-not $first) { throw "$v has no ChronoTV stamp in its first frames." }
    [pscustomobject]@{ path = $v; start = $first.unix - $first.pts_time }
}
$chosen = $videos | Sort-Object start | Where-Object { $_.start -le $from } | Select-Object -Last 1
if (-not $chosen) { throw "No video starts before $(Format-Utc $from)." }

$num, $den = (& ffprobe -v error -select_streams v:0 -show_entries stream=avg_frame_rate -of csv=p=0 $chosen.path).Trim().Split('/')
$count = [math]::Ceiling(($Before + $After) * [double]$num / [double]$den / $Every) + 1
$rows = [math]::Ceiling($count / $Columns)
$offset = $from - $chosen.start
$frames = Get-FrameStamps $chosen.path $offset ($Before + $After) "select='not(mod(n\,$Every))',crop=$Crop,tile=${Columns}x${rows}:padding=4:color=white" @('-frames:v', '1', '-update', '1', '-y', $Out)

"tick ${Tick}: t_relay $(Format-Utc $tRelay); from $(Format-Utc $from), $([math]::Round($offset, 3)) s into $(Split-Path $chosen.path -Leaf)"
'tile  frame  stamp                     t_relay - stamp (s)'
$k = 0
foreach ($f in $frames) {
    if ($f.n % $Every) { continue }
    if ($null -eq $f.unix) { $stamp = 'none'; $late = '' } else { $stamp = Format-Utc $f.unix; $late = ($tRelay - $f.unix).ToString('F3', [Globalization.CultureInfo]::InvariantCulture) }
    '{0,4}  {1,5}  {2,-24}  {3}' -f $k, $f.n, $stamp, $late
    $k++
}
