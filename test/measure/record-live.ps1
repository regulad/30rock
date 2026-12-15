<#
.SYNOPSIS
Records a live Deadlock broadcast's timing, from Valve's relay and from
deadlock-api.com's live query side by side, on this computer's clock.

.DESCRIPTION
For -Seconds, each in a thread of its own, every line stamped with when it
arrived (UTC, from DateTime.UtcNow):

- sync.ndjson: Valve's /sync, every 500 ms.
- fragments.tsv: each delta fragment from /sync's fragment onward, when it
  first answered 200, and how many 404s it answered before that. A fragment
  that answered a 404 first was fetched at the live edge.
- query-<name>.tsv: each server-sent event of a live query, as
  `<arrival>`, `<event>`, `<data>`. The queries are given the broadcast's
  URL, so they don't spectate. Each starts once /sync answers 200, and
  starts again after its stream fails or closes before the broadcast's
  `end`, from 8 fragments behind the live edge, so rows can repeat. The
  players query reads 600 rows every 5 minutes, as `$samples` and
  `$sampleEvery` say.
- active.ndjson: the match's own fields from /v1/matches/active, every 5 s,
  with the response's Date, Age and cache headers. No player's fields.
- spectate.json: with -Spectate, live/url's answer and when it came.
- run.json: the run's parameters, written before it starts.

The results go to -OutDir, or a new temporary directory, whose path it
prints first. read-live.ps1 reads them.

.PARAMETER BroadcastUrl
The match's broadcast URL, from /v1/matches/live/urls. Give this or
-Spectate.

.PARAMETER MatchId
The match's ID, to pick its entry out of /v1/matches/active, and to
spectate with -Spectate.

.PARAMETER Spectate
Get the broadcast's URL from /v1/matches/{MatchId}/live/url, which
spectates the match: without a key, one of 6 an hour per IP. For a match
that /v1/matches/live/urls doesn't list, such as a private lobby's.

.PARAMETER Seconds
How long to record.

.PARAMETER OutDir
Where to write the results; a new temporary directory if omitted.
#>
param(
    [string]$BroadcastUrl,
    [Parameter(Mandatory)][long]$MatchId,
    [switch]$Spectate,
    [int]$Seconds = 300,
    [string]$OutDir
)
$ErrorActionPreference = 'Stop'
if ([bool]$BroadcastUrl -eq [bool]$Spectate) { throw 'Give -BroadcastUrl or -Spectate, not both or neither.' }

if (-not $OutDir) { $OutDir = [IO.Directory]::CreateTempSubdirectory('30rock-live-').FullName }
New-Item -ItemType Directory -Force $OutDir | Out-Null
"OutDir: $OutDir"
$api = 'https://api.deadlock-api.com'

if ($Spectate) {
    $sent = [DateTime]::UtcNow
    try {
        $answer = Invoke-RestMethod "$api/v1/matches/$MatchId/live/url" -UserAgent '30rock-measure/0' -TimeoutSec 60
    } catch {
        @{ sent = $sent.ToString('o'); recv = [DateTime]::UtcNow.ToString('o'); error = $_.Exception.Message } | ConvertTo-Json | Set-Content (Join-Path $OutDir 'spectate.json')
        throw
    }
    @{ sent = $sent.ToString('o'); recv = [DateTime]::UtcNow.ToString('o'); body = $answer } | ConvertTo-Json -Depth 4 | Set-Content (Join-Path $OutDir 'spectate.json')
    $BroadcastUrl = $answer.broadcast_url
    "Broadcast: $BroadcastUrl"
}
$base = $BroadcastUrl.TrimEnd('/')
$deadline = [DateTime]::UtcNow.AddSeconds($Seconds)
@{ match_id = $MatchId; broadcast_url = $base; spectate = [bool]$Spectate; seconds = $Seconds; deadline = $deadline.ToString('o') } | ConvertTo-Json | Set-Content (Join-Path $OutDir 'run.json')

# Each query's rows carry `tick`; deadlock-api.com's /v1/matches/demo/schema names the tables and columns.
# Its SQL (DataFusion's) folds unquoted names to lowercase, so a column with capitals is quoted.
$queries = [ordered]@{
    pawns      = 'SELECT tick, entity_index FROM CCitadelPlayerPawn'
    # The pawn's own m_nHeroID is null; the controller's m_hHeroPawn is a handle to its hero's pawn.
    players    = 'SELECT tick, entity_index, "m_iszPlayerName", "m_iTeamNum", "m_PlayerDataGlobal__m_nHeroID", "m_hHeroPawn" FROM CCitadelPlayerController'
    # The game rules are the proxy's: the schema's CCitadelGameRules table gave no rows in 5 minutes of a live match.
    rules      = 'SELECT tick, "m_pGameRules__m_bGamePaused", "m_pGameRules__m_eGameState", "m_pGameRules__m_flMatchClockAtLastUpdate", "m_pGameRules__m_nMatchClockUpdateTick", "m_pGameRules__m_flGameStartTime", "m_pGameRules__m_nTotalPausedTicks" FROM CCitadelGameRulesProxy'
    kills      = 'SELECT tick, entindex_victim, entindex_scorer, entindex_attacker FROM HeroKilledEvent'
    bosses     = 'SELECT tick, entity_killed_class, entity_killer, objective_team, gametime FROM BossKilledEvent'
    objectives = 'SELECT tick, objective_mask_team0, objective_mask_team1 FROM ObjectiveMaskEvent'
}
# A controller has a row about every tick, and a WHERE clause gave a live query no rows at all, so
# the players query reads its first rows, enough for a few ticks of every controller, every 5
# minutes. A query closed by the client seems to keep counting toward the server's limit: after
# one a minute for 28 minutes, never more than 7 open, the oldest were ended with a 409 that said
# "at most 32 run at once."
$samples = @{ players = 600 }
$sampleEvery = 300

$newClient = {
    $handler = [Net.Http.HttpClientHandler]::new()
    $handler.AutomaticDecompression = [Net.DecompressionMethods]::All
    $client = [Net.Http.HttpClient]::new($handler)
    $client.DefaultRequestHeaders.UserAgent.ParseAdd('30rock-measure/0')
    $client
}

$syncJob = {
    param($base, $file, $deadline, $newClient)
    $http = & ([scriptblock]::Create($newClient)); $http.Timeout = [TimeSpan]::FromSeconds(10)
    $w = [IO.StreamWriter]::new($file); $w.AutoFlush = $true
    try {
        while ([DateTime]::UtcNow -lt $deadline) {
            $sent = [DateTime]::UtcNow
            try {
                $r = $http.GetAsync("$base/sync").GetAwaiter().GetResult()
                $text = $r.Content.ReadAsStringAsync().GetAwaiter().GetResult()
                $recv = [DateTime]::UtcNow
                $body = if ($r.IsSuccessStatusCode) { $text | ConvertFrom-Json } else { $text.Substring(0, [Math]::Min(200, $text.Length)) }
                $w.WriteLine((@{ sent = $sent.ToString('o'); recv = $recv.ToString('o'); status = [int]$r.StatusCode; body = $body } | ConvertTo-Json -Compress -Depth 4))
                $r.Dispose()
            } catch {
                $w.WriteLine((@{ sent = $sent.ToString('o'); error = $_.Exception.Message } | ConvertTo-Json -Compress))
            }
            Start-Sleep -Milliseconds 500
        }
    } finally { $w.Dispose(); $http.Dispose() }
}

$fragmentJob = {
    param($base, $file, $deadline, $newClient)
    # The relay's 404 says `Content-Encoding: gzip` over a body that isn't, which .NET's automatic
    # decompression throws on, so this client decompresses nothing and reads only the headers.
    $handler = [Net.Http.HttpClientHandler]::new()
    $handler.AutomaticDecompression = [Net.DecompressionMethods]::None
    $http = [Net.Http.HttpClient]::new($handler); $http.Timeout = [TimeSpan]::FromSeconds(10)
    $w = [IO.StreamWriter]::new($file); $w.AutoFlush = $true
    try {
        $w.WriteLine("fragment`tsent`trecv`tmisses")
        $k = $null
        while ($null -eq $k -and [DateTime]::UtcNow -lt $deadline) {
            try { $k = [long]($http.GetStringAsync("$base/sync").GetAwaiter().GetResult() | ConvertFrom-Json).fragment }
            catch { Start-Sleep -Seconds 2 }
        }
        $misses = 0
        while ([DateTime]::UtcNow -lt $deadline) {
            $sent = [DateTime]::UtcNow
            try { $r = $http.GetAsync("$base/$k/delta", [Net.Http.HttpCompletionOption]::ResponseHeadersRead).GetAwaiter().GetResult() }
            catch { Start-Sleep -Milliseconds 250; continue }
            if ($r.IsSuccessStatusCode) {
                $w.WriteLine("$k`t$($sent.ToString('o'))`t$([DateTime]::UtcNow.ToString('o'))`t$misses")
                $k++; $misses = 0
            } else {
                $misses++
                Start-Sleep -Milliseconds 250
            }
            $r.Dispose()
        }
    } finally { $w.Dispose(); $http.Dispose() }
}

$queryJob = {
    param($api, $base, $sql, $file, $deadline, $newClient, $sample, $sampleEvery)
    $http = & ([scriptblock]::Create($newClient)); $http.Timeout = [Threading.Timeout]::InfiniteTimeSpan
    $w = [IO.StreamWriter]::new($file); $w.AutoFlush = $true
    $cts = [Threading.CancellationTokenSource]::new()
    $cts.CancelAfter([TimeSpan]::FromTicks([Math]::Max([long]0, ($deadline - [DateTime]::UtcNow).Ticks)))
    function Write-Event([string]$kind, [string]$data) { $w.WriteLine("$([DateTime]::UtcNow.ToString('o'))`t$kind`t$data") }
    try {
        # A broadcast answers /sync with another status until it's ready, 40 to 50 s after it's first spectated.
        $ready = $false
        while (-not $ready -and -not $cts.IsCancellationRequested) {
            try {
                $r = $http.GetAsync("$base/sync", [Net.Http.HttpCompletionOption]::ResponseHeadersRead, $cts.Token).GetAwaiter().GetResult()
                $ready = $r.IsSuccessStatusCode; $r.Dispose()
            } catch {}
            if (-not $ready) { Start-Sleep -Seconds 2 }
        }
        $uri = "$api/v1/matches/demo/live/query?query=$([Uri]::EscapeDataString($sql))&broadcast_url=$([Uri]::EscapeDataString($base))"
        $ended = $false
        while (-not $ended -and -not $cts.IsCancellationRequested) {
            $opened = [DateTime]::UtcNow
            try {
                $req = [Net.Http.HttpRequestMessage]::new([Net.Http.HttpMethod]::Get, $uri)
                $req.Headers.Accept.ParseAdd('text/event-stream')
                $r = $http.SendAsync($req, [Net.Http.HttpCompletionOption]::ResponseHeadersRead, $cts.Token).GetAwaiter().GetResult()
                Write-Event 'http' ([int]$r.StatusCode)
                if ($r.IsSuccessStatusCode) {
                    $reader = [IO.StreamReader]::new($r.Content.ReadAsStream())
                    $kind = 'message'
                    $rows = 0
                    while ($true) {
                        $line = $reader.ReadLineAsync($cts.Token).AsTask().GetAwaiter().GetResult()
                        if ($null -eq $line) { Write-Event 'closed' ''; break }
                        if ($line.StartsWith('event:')) { $kind = $line.Substring(6).Trim(); if ($kind -eq 'end') { $ended = $true } }
                        elseif ($line.StartsWith('data:')) {
                            Write-Event $kind $line.Substring(5).TrimStart()
                            if ($kind -eq 'message' -and $sample -and ++$rows -ge $sample) { break }
                        }
                        elseif ($line.Length -eq 0) { $kind = 'message' }
                    }
                    if ($sample -and $rows -ge $sample) {
                        $r.Dispose(); Write-Event 'sampled' $rows
                        Start-Sleep -Seconds $sampleEvery
                        continue
                    }
                } else {
                    Write-Event 'body' $r.Content.ReadAsStringAsync().GetAwaiter().GetResult()
                }
                $r.Dispose()
            } catch [OperationCanceledException] {
                break
            } catch {
                if (-not $cts.IsCancellationRequested) { Write-Event 'failure' $_.Exception.Message }
            }
            # The server can close a stream before the broadcast ends: two that had given no row closed
            # together 45 s in. A new one starts 8 fragments behind the live edge, so starting it at
            # once loses no row. One that failed sooner waits 30 s, which keeps every query's retries
            # under an IP's 20 starts a minute.
            if (-not $ended -and -not $cts.IsCancellationRequested) {
                Write-Event 'retry' ''
                Start-Sleep -Seconds $(if (([DateTime]::UtcNow - $opened).TotalSeconds -ge 30) { 2 } else { 30 })
            }
        }
    } catch [OperationCanceledException] {
    } finally { $w.Dispose(); $http.Dispose(); $cts.Dispose() }
}

$activeJob = {
    param($api, $matchId, $file, $deadline, $newClient)
    $http = & ([scriptblock]::Create($newClient)); $http.Timeout = [TimeSpan]::FromSeconds(30)
    $w = [IO.StreamWriter]::new($file); $w.AutoFlush = $true
    $fields = 'match_id', 'start_time', 'duration_s', 'match_score', 'net_worth_team_0', 'net_worth_team_1', 'objectives_mask_team0', 'objectives_mask_team1', 'spectators'
    try {
        while ([DateTime]::UtcNow -lt $deadline) {
            $sent = [DateTime]::UtcNow
            try {
                $r = $http.GetAsync("$api/v1/matches/active").GetAwaiter().GetResult()
                $text = $r.Content.ReadAsStringAsync().GetAwaiter().GetResult()
                $recv = [DateTime]::UtcNow
                $match = ($text | ConvertFrom-Json) | Where-Object { $_.match_id -eq $matchId } | Select-Object -First 1
                $headers = @{}
                foreach ($h in 'Date', 'Age', 'Cache-Control', 'CF-Cache-Status', 'Last-Modified') {
                    $v = $null
                    if ($r.Headers.TryGetValues($h, [ref]$v) -or $r.Content.Headers.TryGetValues($h, [ref]$v)) { $headers[$h] = ($v -join ', ') }
                }
                $w.WriteLine((@{ sent = $sent.ToString('o'); recv = $recv.ToString('o'); status = [int]$r.StatusCode; headers = $headers; match = if ($match) { $match | Select-Object $fields } else { $null } } | ConvertTo-Json -Compress -Depth 4))
                $r.Dispose()
            } catch {
                $w.WriteLine((@{ sent = $sent.ToString('o'); error = $_.Exception.Message } | ConvertTo-Json -Compress))
            }
            Start-Sleep -Seconds 5
        }
    } finally { $w.Dispose(); $http.Dispose() }
}

$client = $newClient.ToString()
$jobs = @(
    Start-ThreadJob -ThrottleLimit 16 -Name sync -ScriptBlock $syncJob -ArgumentList $base, (Join-Path $OutDir 'sync.ndjson'), $deadline, $client
    Start-ThreadJob -ThrottleLimit 16 -Name fragments -ScriptBlock $fragmentJob -ArgumentList $base, (Join-Path $OutDir 'fragments.tsv'), $deadline, $client
    Start-ThreadJob -ThrottleLimit 16 -Name active -ScriptBlock $activeJob -ArgumentList $api, $MatchId, (Join-Path $OutDir 'active.ndjson'), $deadline, $client
    foreach ($name in $queries.Keys) {
        Start-ThreadJob -ThrottleLimit 16 -Name "query-$name" -ScriptBlock $queryJob -ArgumentList $api, $base, $queries[$name], (Join-Path $OutDir "query-$name.tsv"), $deadline, $client, $samples[$name], $sampleEvery
    }
)
try {
    Wait-Job -Job $jobs -Timeout ($Seconds + 30) | Out-Null
} finally {
    foreach ($job in $jobs) {
        if ($job.State -eq 'Running') { Stop-Job -Job $job }
        Receive-Job -Job $job -ErrorAction Continue
        Remove-Job -Job $job -Force
    }
}
"Done: $OutDir"
