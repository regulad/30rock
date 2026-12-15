# t_relay(n), when Valve's relay had tick n, from the /sync answers that
# record-live.ps1 recorded. read-live.ps1 and read-video.ps1 dot-source it with
# the recording's directory:
#
#   . (Join-Path $PSScriptRoot 'relay-clock.ps1') -Dir $Dir
#
# It defines $syncs (each /sync that answered 200, in order), $tps, $points
# (each /sync's arrival - rcvage, as t, with its maxtick, as n, sorted by t),
# ConvertTo-Unix, Format-Utc and Get-TRelay.
param([Parameter(Mandatory)][string]$Dir)

$epoch = [DateTime]::new(1970, 1, 1, 0, 0, 0, [DateTimeKind]::Utc)
function ConvertTo-Unix([string]$iso) { ([DateTime]::Parse($iso, [Globalization.CultureInfo]::InvariantCulture, [Globalization.DateTimeStyles]::RoundtripKind) - $epoch).TotalSeconds }
function Format-Utc([double]$unix) { $epoch.AddSeconds($unix).ToString('yyyy-MM-ddTHH:mm:ss.fffZ') }

# -DateKind String keeps each time as written: as DateTime, it lost its fraction on its way back to a string.
$syncs = Get-Content (Join-Path $Dir 'sync.ndjson') | ForEach-Object { $_ | ConvertFrom-Json -DateKind String } | Where-Object { $_.status -eq 200 }
if (-not $syncs) { throw 'No successful /sync in the recording.' }
$tps = [double]$syncs[0].body.tps
$points = $syncs | ForEach-Object { [pscustomobject]@{ t = (ConvertTo-Unix $_.recv) - [double]$_.body.rcvage; n = [double]$_.body.maxtick } } | Sort-Object t

# t_relay(n) is n / tps plus the median of (t - n / tps) over the points within 60 s of it. A
# least-squares line through them all was 0.5 s off mid-match, pulled by answers up to 3 s late in
# a match's first two minutes; the points stayed a median of 4 ms from the windowed median over 30
# minutes.
$offT = [double[]]@($points | ForEach-Object t)
$offV = [double[]]@($points | ForEach-Object { $_.t - $_.n / $tps })
$globalOffset = ($offV | Sort-Object)[[int](($offV.Count - 1) / 2)]
function Get-TRelay([double]$n) {
    $center = [math]::Min([math]::Max($globalOffset + $n / $tps, $offT[0]), $offT[-1])
    $lo = [Array]::BinarySearch($offT, $center - 60); if ($lo -lt 0) { $lo = -bnot $lo }
    $hi = [Array]::BinarySearch($offT, $center + 60); if ($hi -lt 0) { $hi = (-bnot $hi) - 1 }
    $window = $offV[$lo..$hi] | Sort-Object
    $window[[int](($window.Count - 1) / 2)] + $n / $tps
}
