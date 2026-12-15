# ChronoTV's ST 0604 stamps, read per frame from FFmpeg's showinfo, which
# prints each decoded frame's user_data_unregistered payload as
# `User Data=<24 hex digits>`, in display order. read-video.ps1 dot-sources it.
#
# ChronoTV's own reader, test/read-stamps.ps1, reads the stamps through
# trace_headers, in decoding order, without the frame each belongs to;
# ConvertFrom-StampHex decodes a payload as its ConvertFrom-ChronoTVPayload
# does.

# POSIX time is MISP time less (TAI - UTC) - 8.000082 s, with TAI - UTC = 37 s
# (ChronoTV's AGENTS.md, "The bitstream contract").
$MispMinusPosixUs = 28999918

# A payload's status byte and POSIX time, or $null if it isn't ST 0604's
# layout: 12 bytes, the status byte, then the MISP time's 8 bytes with 0xFF
# after every two.
function ConvertFrom-StampHex([string]$hex) {
    $b = [Convert]::FromHexString($hex)
    if ($b.Length -ne 12 -or $b[3] -ne 0xff -or $b[6] -ne 0xff -or $b[9] -ne 0xff) { return $null }
    [uint64]$misp = 0
    foreach ($i in 1, 2, 4, 5, 7, 8, 10, 11) { $misp = $misp * 256 + $b[$i] }
    [pscustomobject]@{ status = $b[0]; unix = ([double]$misp - $MispMinusPosixUs) / 1e6 }
}

# Decodes $Duration seconds of $Video's first video stream from $Start (seconds
# into the file), and returns each frame's index (n), pts_time from $Start and
# stamp (unix, or $null without one). Filters after showinfo, such as crop,
# select and tile, and an output can be given.
function Get-FrameStamps([string]$Video, [double]$Start, [double]$Duration, [string]$After = 'null', [string[]]$Output = @('-f', 'null', '-')) {
    $inv = [Globalization.CultureInfo]::InvariantCulture
    $frames = [Collections.Generic.List[object]]::new()
    $cur = $null
    $ffArgs = @('-hide_banner', '-ss', $Start.ToString($inv), '-i', $Video, '-t', $Duration.ToString($inv), '-map', '0:v:0', '-vf', "showinfo,$After") + $Output
    & ffmpeg @ffArgs 2>&1 | ForEach-Object {
        $l = "$_"
        if ($l -match 'Parsed_showinfo.*\bn:\s*(\d+)\s+pts:\s*\d+\s+pts_time:([\d.]+)') {
            $cur = [pscustomobject]@{ n = [int]$Matches[1]; pts_time = [double]$Matches[2]; unix = $null; status = $null }
            $frames.Add($cur)
        } elseif ($cur -and $l -match 'User Data=([0-9a-f]{24})\s*$') {
            $s = ConvertFrom-StampHex $Matches[1]
            if ($s) { $cur.unix = $s.unix; $cur.status = $s.status }
        }
    }
    if ($LASTEXITCODE) { throw "FFmpeg failed on $Video ($LASTEXITCODE)." }
    $frames
}
