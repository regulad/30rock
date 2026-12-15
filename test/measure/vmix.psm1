<#
vMix's HTTP API, for the measurements: vMix as it ships answers on port 8088
with no setup (vMix 30.0.0.38). Also its Replay's own pages, and the run's
folder.

Copied from srtrelay-sync-frontend's (test/measure/vmix.psm1 in
regulad/srtrelay-sync-frontend): its state, functions, inputs and the run's
folder, without its presets, tiler and capture, and with Invoke-VMixRequest
and the Replay pages added.

Import-Module ./test/measure/vmix.psm1
#>

$script:Root = 'http://127.0.0.1:8088'

function Get-VMixState {
    # vMix's state: its version, edition, inputs and what's live, as XML.
    [xml](Invoke-WebRequest -Uri "$script:Root/api" -UseBasicParsing -TimeoutSec 10).Content
}

function Invoke-VMixRequest {
    # Calls one of vMix's API functions, as /api/?Function=<Name>&<Parameter>=<value>,
    # each value percent-encoded as UTF-8, and returns the response, whatever
    # its status.
    param(
        [Parameter(Mandatory)] [string] $Name,
        [System.Collections.IDictionary] $Parameters = @{}
    )
    $query = @("Function=$([uri]::EscapeDataString($Name))")
    foreach ($key in $Parameters.Keys) {
        $query += "$([uri]::EscapeDataString($key))=$([uri]::EscapeDataString([string]$Parameters[$key]))"
    }
    Invoke-WebRequest -Uri "$script:Root/api/?$($query -join '&')" -UseBasicParsing -TimeoutSec 10 -SkipHttpErrorCheck
}

function Invoke-VMixFunction {
    # Calls one of vMix's API functions, and throws unless vMix answers 200.
    param(
        [Parameter(Mandatory)] [string] $Name,
        [System.Collections.IDictionary] $Parameters = @{}
    )
    $response = Invoke-VMixRequest -Name $Name -Parameters $Parameters
    if ($response.StatusCode -ne 200) {
        throw "vMix refused $Name ($($response.StatusCode)): $($response.Content)"
    }
}

function Get-VMixInput {
    # vMix's inputs, as its state lists them, optionally only those whose title matches.
    param([string] $Title = '*')
    (Get-VMixState).vmix.inputs.input | Where-Object { $_.title -like $Title }
}

function Get-VMixReplayPage {
    # The body of one of Replay's own pages, such as ReplayEventsAPI or
    # ReplayAPI, as text.
    param([Parameter(Mandatory)] [string] $Page)
    (Invoke-WebRequest -Uri "$script:Root/$Page/" -UseBasicParsing -TimeoutSec 10).Content
}

function Get-VMixReplayPageBytes {
    # The body of one of Replay's own pages as its bytes, undecoded, with its
    # Content-Type, as a client that decodes nothing itself reads it, such as
    # 30rock's, which takes them as UTF-8.
    param([Parameter(Mandatory)] [string] $Page)
    $http = [Net.Http.HttpClient]::new()
    $http.Timeout = [TimeSpan]::FromSeconds(10)
    try {
        $response = $http.GetAsync("$script:Root/$Page/").GetAwaiter().GetResult()
        [void] $response.EnsureSuccessStatusCode()
        [pscustomobject]@{
            ContentType = [string] $response.Content.Headers.ContentType
            Bytes       = $response.Content.ReadAsByteArrayAsync().GetAwaiter().GetResult()
        }
    } finally { $http.Dispose() }
}

function Remove-VMixWorkFolder {
    # Removes a run's temporary folder once vMix has stopped. vMix may hold
    # its files for a moment after it exits: removed at once, quietly, 13
    # runs' folders were left, one of them with 1.25 GB of Replay recordings
    # (2026-12-09). So this retries for -Seconds, then warns.
    param([Parameter(Mandatory)] [string] $Path, [int] $Seconds = 30)
    $deadline = (Get-Date).AddSeconds($Seconds)
    while (Test-Path -LiteralPath $Path) {
        try { Remove-Item -LiteralPath $Path -Recurse -Force -ErrorAction Stop }
        catch {
            if ((Get-Date) -gt $deadline) { Write-Warning "couldn't remove $Path`: $_"; return }
            Start-Sleep -Seconds 1
        }
    }
}

Export-ModuleMember -Function Get-VMixState, Invoke-VMixRequest, Invoke-VMixFunction, Get-VMixInput, Get-VMixReplayPage, Get-VMixReplayPageBytes, Remove-VMixWorkFolder
