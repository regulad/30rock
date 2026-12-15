<#
.SYNOPSIS
Reads what record-live.ps1 recorded, and prints and saves its timings.

.DESCRIPTION
- The relay's timeline: t_relay(n), when the relay had tick n, as
  relay-clock.ps1 computes it; with a least-squares slope through the pairs
  (/sync's arrival - rcvage, maxtick), and how far every 10th pair lies from
  t_relay.
- Each fragment's ticks, from /sync's tick and fragment and
  keyframe_interval x tps ticks a fragment, and when each fragment fetched
  at the live edge first answered 200.
- The live query's delay over the raw broadcast: for each live-edge
  fragment, when the pawns query first gave a row of it, less when the
  relay first served it.
- The game clock: the tick at which it read 0, from
  CCitadelGameRulesProxy's match clock while the game is in progress, and when the relay had that
  tick and tick 0, against /v1/matches/active's start_time.
- Each hero's kill and each boss's: its tick, the game clock then, when
  the relay had the tick, and the heroes and players involved, from the
  pawns' hero IDs and the controllers' names where the recording has them.
  A kill's row that a restarted query gave again is counted once.

It writes summary.json beside the recording.

.PARAMETER Dir
The directory record-live.ps1 wrote.
#>
param([Parameter(Mandatory)][string]$Dir)
$ErrorActionPreference = 'Stop'

function Get-Stats([double[]]$xs) {
    if (-not $xs -or $xs.Count -eq 0) { return $null }
    $s = $xs | Sort-Object
    [pscustomobject]@{ n = $s.Count; min = [math]::Round($s[0], 3); median = [math]::Round($s[[int][math]::Floor(($s.Count - 1) / 2)], 3); max = [math]::Round($s[-1], 3) }
}

# The relay.
. (Join-Path $PSScriptRoot 'relay-clock.ps1') -Dir $Dir
$first = $syncs[0].body
$perFragment = [long]$first.keyframe_interval * [long]$first.tps
$fragmentStart = @{}
foreach ($s in $syncs) {
    $start = [long]$s.body.tick - ([long]$s.body.fragment - [long]$first.fragment) * $perFragment
    $fragmentStart["$start"] = $true
}
$tick0 = [long]$first.tick - [long]$first.fragment * $perFragment
function Get-FragmentOf([long]$tick) { [long][math]::Floor(($tick - $tick0) / $perFragment) }

# The relay's rate, by a least-squares slope through every pair, which should be tps.
$tMean = ($points | Measure-Object t -Average).Average
$nMean = ($points | Measure-Object n -Average).Average
$sxx = 0.0; $sxy = 0.0
foreach ($p in $points) { $sxx += ($p.t - $tMean) * ($p.t - $tMean); $sxy += ($p.t - $tMean) * ($p.n - $nMean) }
$slope = $sxy / $sxx
$residuals = for ($i = 0; $i -lt $points.Count; $i += 10) { [math]::Abs($points[$i].t - (Get-TRelay $points[$i].n)) }

# The raw broadcast's fragments.
$fragments = Import-Csv (Join-Path $Dir 'fragments.tsv') -Delimiter "`t"
$edge = @{}
foreach ($f in $fragments) { if ([int]$f.misses -gt 0) { $edge[[long]$f.fragment] = ConvertTo-Unix $f.recv } }
$edgeSorted = $edge.Keys | Sort-Object
$gaps = for ($i = 1; $i -lt $edgeSorted.Count; $i++) { if ($edgeSorted[$i] -eq $edgeSorted[$i - 1] + 1) { $edge[$edgeSorted[$i]] - $edge[$edgeSorted[$i - 1]] } }
# When the relay first served a fragment, against when it had the fragment's last tick by the fit.
$servedAfterLastTick = foreach ($k in $edgeSorted) { $edge[$k] - (Get-TRelay ($tick0 + ($k + 1) * $perFragment - 1)) }

# The live query.
$queryFirst = @{}
$queryLast = @{}
$pawnsFile = Join-Path $Dir 'query-pawns.tsv'
foreach ($line in [IO.File]::ReadLines($pawnsFile)) {
    $parts = $line.Split("`t", 3)
    if ($parts[1] -ne 'message') { continue }
    $m = [regex]::Match($parts[2], '"tick":(\d+)')
    if (-not $m.Success) { continue }
    $k = Get-FragmentOf ([long]$m.Groups[1].Value)
    $t = ConvertTo-Unix $parts[0]
    if (-not $queryFirst.ContainsKey($k)) { $queryFirst[$k] = $t }
    $queryLast[$k] = $t
}
$overRaw = foreach ($k in $edgeSorted) { if ($queryFirst.ContainsKey($k)) { $queryFirst[$k] - $edge[$k] } }
$overRawLast = foreach ($k in $edgeSorted) { if ($queryLast.ContainsKey($k)) { $queryLast[$k] - $edge[$k] } }
$queryFirstFragment = ($queryFirst.Keys | Measure-Object -Minimum).Minimum

# The game clock.
$rules = foreach ($line in [IO.File]::ReadLines((Join-Path $Dir 'query-rules.tsv'))) {
    $parts = $line.Split("`t", 3)
    if ($parts[1] -eq 'message') { $parts[2] | ConvertFrom-Json }
}
# An enum comes as its bytes in hex, little-endian: `0700000000000000` is 7.
function ConvertFrom-EnumHex([string]$hex) {
    if ($hex -notmatch '^[0-9a-fA-F]+$') { return [long]$hex }
    $bytes = [Convert]::FromHexString($hex.PadRight(16, '0').Substring(0, 16))
    [BitConverter]::ToInt64($bytes, 0)
}
$zeroTicks = foreach ($r in $rules) {
    if ((ConvertFrom-EnumHex $r.m_pGameRules__m_eGameState) -eq 7 -and -not $r.m_pGameRules__m_bGamePaused -and $null -ne $r.m_pGameRules__m_nMatchClockUpdateTick -and $null -ne $r.m_pGameRules__m_flMatchClockAtLastUpdate) {
        [double]$r.m_pGameRules__m_nMatchClockUpdateTick - [double]$r.m_pGameRules__m_flMatchClockAtLastUpdate * $tps
    }
}
$zeroTick = if ($zeroTicks) { (Get-Stats $zeroTicks).median } else { $null }
$gameStart = ($rules | Where-Object { $null -ne $_.m_pGameRules__m_flGameStartTime -and $_.m_pGameRules__m_flGameStartTime -gt 0 } | Select-Object -Last 1).m_pGameRules__m_flGameStartTime
$active = Get-Content (Join-Path $Dir 'active.ndjson') | ForEach-Object { $_ | ConvertFrom-Json } | Where-Object { $_.match } | Select-Object -First 1
$startTime = if ($active) { [double]$active.match.start_time } else { $null }

# The game clock at a tick, from the latest value of each field at or before it: held while paused
# or in state 6, else running from the tick it was last set at.
$clockFields = 'm_pGameRules__m_bGamePaused', 'm_pGameRules__m_eGameState', 'm_pGameRules__m_flMatchClockAtLastUpdate', 'm_pGameRules__m_nMatchClockUpdateTick'
$clockStates = [Collections.Generic.List[object]]::new()
$latest = @{}
foreach ($r in ($rules | Sort-Object { [long]$_.tick })) {
    foreach ($f in $clockFields) { if ($null -ne $r.$f) { $latest[$f] = $r.$f } }
    if ($latest.Count -eq $clockFields.Count) { $clockStates.Add([pscustomobject]@{ tick = [long]$r.tick; paused = [bool]$latest[$clockFields[0]]; state = ConvertFrom-EnumHex $latest[$clockFields[1]]; at = [double]$latest[$clockFields[2]]; atTick = [double]$latest[$clockFields[3]] }) }
}
function Get-GameTime([long]$tick) {
    $s = $null
    foreach ($c in $clockStates) { if ($c.tick -le $tick) { $s = $c } else { break } }
    if (-not $s) { return $null }
    if ($s.paused -or $s.state -eq 6) { $s.at } else { $s.at + [math]::Max($tick - $s.atTick, 0) / $tps }
}
function Format-GameTime($seconds) {
    if ($null -eq $seconds) { return $null }
    $sign = if ($seconds -lt 0) { '-' } else { '' }
    $a = [math]::Abs($seconds)
    '{0}{1}:{2:00.00}' -f $sign, [math]::Floor($a / 60), ($a % 60)
}

# A query's rows, each once, with when its first copy arrived.
function Read-QueryRows([string]$name) {
    $file = Join-Path $Dir "query-$name.tsv"
    if (-not (Test-Path $file)) { return @() }
    $seen = @{}
    foreach ($line in [IO.File]::ReadLines($file)) {
        $p = $line.Split("`t", 3)
        if ($p[1] -ne 'message' -or $seen.ContainsKey($p[2])) { continue }
        $seen[$p[2]] = $true
        $row = $p[2] | ConvertFrom-Json
        $row | Add-Member arrival (ConvertTo-Unix $p[0])
        $row
    }
}
# Who's who: a hero's pawn, by its entity index, to its controller's name, team and hero, through the
# controller's m_hHeroPawn, a handle whose low 14 bits are the entity's index (7061580 named pawn 76).
$playerOfPawn = @{}
$playersFile = Join-Path $Dir 'query-players.tsv'
if (Test-Path $playersFile) {
    # A controller updates about every tick, so each is parsed only until it has its hero's pawn.
    $named = @{}
    foreach ($line in [IO.File]::ReadLines($playersFile)) {
        $p = $line.Split("`t", 3)
        if ($p[1] -ne 'message') { continue }
        $m = [regex]::Match($p[2], '"entity_index":(\d+)')
        if (-not $m.Success -or $named.ContainsKey($m.Groups[1].Value)) { continue }
        $row = $p[2] | ConvertFrom-Json
        if ($row.m_hHeroPawn -and $row.m_iszPlayerName) {
            $playerOfPawn[[long]$row.m_hHeroPawn -band 0x3FFF] = "$($row.m_iszPlayerName) (team $($row.m_iTeamNum), hero $($row.m_PlayerDataGlobal__m_nHeroID))"
            $named[$m.Groups[1].Value] = $true
        }
    }
}
function Get-Who([long]$entity) {
    if ($playerOfPawn.ContainsKey($entity)) { $playerOfPawn[$entity] } else { "entity $entity" }
}
function Get-EventTiming($row) {
    $t = Get-TRelay ([long]$row.tick)
    [ordered]@{ tick = [long]$row.tick; game_time = Format-GameTime (Get-GameTime ([long]$row.tick)); t_relay = Format-Utc $t; row_after_t_relay_s = [math]::Round($row.arrival - $t, 3) }
}
$killList = @(foreach ($k in (Read-QueryRows 'kills' | Sort-Object { [long]$_.tick })) {
    $e = Get-EventTiming $k
    $e.victim = Get-Who $k.entindex_victim
    $e.scorer = Get-Who $k.entindex_scorer
    [pscustomobject]$e
})
$bossList = @(foreach ($b in (Read-QueryRows 'bosses' | Sort-Object { [long]$_.tick })) {
    $e = Get-EventTiming $b
    $e.entity_killed_class = $b.entity_killed_class
    $e.objective_team = $b.objective_team
    $e.gametime = $b.gametime
    [pscustomobject]$e
})

$summary = [ordered]@{
    match_id                          = (Get-Content (Join-Path $Dir 'run.json') | ConvertFrom-Json).match_id
    tps                               = $tps
    ticks_per_fragment                = $perFragment
    sync_points                       = $points.Count
    relay_slope_ticks_per_s           = [math]::Round($slope, 3)
    relay_residual_s                  = Get-Stats $residuals
    rtdelay_s                         = Get-Stats ($syncs | ForEach-Object { [double]$_.body.rtdelay })
    live_edge_fragments               = $edgeSorted.Count
    live_edge_interval_s              = Get-Stats $gaps
    served_after_last_tick_s          = Get-Stats $servedAfterLastTick
    query_first_fragment              = $queryFirstFragment
    query_first_fragment_behind_edge  = if ($edgeSorted) { $edgeSorted[0] - $queryFirstFragment } else { $null }
    query_first_row_over_raw_s        = Get-Stats $overRaw
    query_last_row_over_raw_s         = Get-Stats $overRawLast
    game_clock_zero_tick              = $zeroTick
    m_flGameStartTime                 = $gameStart
    start_time                        = if ($startTime) { Format-Utc $startTime } else { $null }
    relay_had_tick_0                  = Format-Utc (Get-TRelay 0)
    relay_had_tick_0_after_start_s    = if ($startTime) { [math]::Round((Get-TRelay 0) - $startTime, 3) } else { $null }
    relay_had_clock_zero              = if ($null -ne $zeroTick) { Format-Utc (Get-TRelay $zeroTick) } else { $null }
    relay_had_clock_zero_after_start_s = if ($startTime -and $null -ne $zeroTick) { [math]::Round((Get-TRelay $zeroTick) - $startTime, 3) } else { $null }
    kills                             = $killList
    bosses                            = $bossList
}
$summary | ConvertTo-Json -Depth 4 | Set-Content (Join-Path $Dir 'summary.json')
$summary | ConvertTo-Json -Depth 4
