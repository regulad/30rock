# <img src="cmd/30rock/icons/app.svg" alt="" height="32"> `30rock`

Annotates the clips of vMix's Replay with the events of the Deadlock match
they show, read from Valve's spectator broadcast and lined up with when each
frame was rendered.

Works with vMix, on the machine that runs it, beside
[srtrelay-sync-frontend](https://github.com/regulad/srtrelay-sync-frontend),
which says when the frames going into vMix were rendered.

Of the [Deadlock API](https://deadlock-api.com), 30rock uses only the free
routes, so it needs no paid service or membership.

## Using it

30rock runs in the tray, on Windows 11 with an x86-64 processor with AVX2
(x86-64-v3), as srtrelay-sync-frontend does: click its icon to open its
window.

1. Enter the ID of the Deadlock match that vMix's replays show, and press
   Start/Restart, which saves it. With a match saved, 30rock starts in the
   tray, and opens its window only when you click its icon.
2. The window says whether vMix is answering, with its version, from its
   [Web Controller](https://www.vmix.com/help29/WebController.html) on port
   8088, which has to be on.

This version reads neither the match's broadcast nor vMix's Replay, and
annotates no clips.

Closing the window leaves it running in the tray, whose menu quits it.
`30rock.exe --start` starts it without its window unless it's running, and
`30rock.exe --quit` quits the running copy.

## Building

With the Go that `go.mod` names:

```powershell
go generate ./...
go build -ldflags "-H windowsgui" ./cmd/30rock
```

## Measuring

The delays that 30rock's design rests on are measured with the PowerShell 7
scripts in [`test/measure`](test/measure): `record-live.ps1` records a live
match's broadcast, `read-live.ps1` reads its timings, and `read-video.ps1`
finds when an event showed in a player's video, stamped by
[ChronoTV](https://github.com/regulad/ChronoTV). Each script's help
(`Get-Help <script> -Full`) says what it records or computes.

## Privacy

30rock's releases send crash reports, errors, and usage statistics to
Sentry, with roughly where each came from (its city, region, and country)
and nothing else that identifies you; a build from source sends none.
[PRIVACY.md](./PRIVACY.md) says what's sent, and how to turn it off with
`DO_NOT_TRACK`.

## LLM usage

<!--AI_USAGE_DISCLOSED-->
Anthropic's Claude Code using the model Claude Opus 5.5 was used to accelerate
the iteration of this project.

## License

Free software, under the GNU Affero General Public License, version 3 or (at
your option) any later version ([`LICENSE.md`](LICENSE.md)).

The icon is Font Awesome Free 7.3.1's
[`clapperboard`](https://fontawesome.com/icons/clapperboard), copyright 2026
Fonticons, Inc., under
[CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). 30rock draws it in
colors of its own, and frames the copy at the top of this page to the whole
of its path.
