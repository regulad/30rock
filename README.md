# <img src="cmd/30rock/icons/app.svg" alt="" height="32"> `30rock`

Annotates the clips of vMix's Replay with the events of the Deadlock match
they show, read from Valve's spectator broadcast and lined up with when each
frame was rendered.

![vMix's Replay, whose events 30rock annotated with the principal player's kills, assists and objectives, the player, and the game clock](screenshots/replay-annotated.jpg)

Works with vMix, on the machine that runs it, beside
[srtrelay-sync-frontend](https://github.com/regulad/srtrelay-sync-frontend),
which says when the frames going into vMix were rendered.

Of the [Deadlock API](https://deadlock-api.com), 30rock uses only the free
routes, so it needs no paid service or membership.

## Installing

30rock runs on Windows 11, on an x86-64 processor with AVX2 (x86-64-v3), as
srtrelay-sync-frontend does, which has to be installed on the same
computer. Some Intel Celeron and Pentium models that run Windows 11 lack
AVX2, and the installer refuses them.

Run `30rock-<version>-x64.msi`, from a
[release](https://github.com/regulad/30rock/releases) or from Building. It
installs 30rock for every account on the computer, adds it to the Start
menu, and opens it when it's done. Each release carries winget's manifests
for its package, `Regulad.30rock`, which depends on srtrelay-sync-frontend's.

Unless you clear `Open 30rock when vMix starts` and
`Close it when vMix closes`, Windows opens 30rock whenever vMix starts, and
closes it when vMix closes. Each is a scheduled task, which runs as Windows
logs vMix starting or exiting, so the installer turns on Windows' auditing
of programs starting and exiting, as srtrelay-sync-frontend's does. If you
install vMix afterward, repair 30rock from Settings' installed apps to set
them up.

A version is its release date: 2026.12.14, and 2026.12.14_1 for a later
release on the same day. Installing a newer version replaces the one
installed, and a running copy quits first. Removing it removes the tasks,
and leaves your settings and logs, and the auditing unless you tick
`Disable auditing (not recommended)`, which stops srtrelay-sync-frontend's
vMix tasks too.

## Using it

30rock opens its window as it starts, and runs in the tray once you close
it: click its icon to open the window again.

![30rock's window, following no match yet, with vMix answering](screenshots/window-idle.png)

1. Enter the ID of the Deadlock match that vMix's replays show, and press
   Start/Restart, which saves it and starts following the match. 30rock
   follows a match only once you press it, even with one saved.
2. The window says how following the match goes, and whether vMix is
   answering, with its version: each line is green where all is well, and
   amber where it isn't.
3. Stop stops following the match.

To annotate your events, 30rock needs:

- srtrelay-sync-frontend running on the same computer, which says how long
  before vMix gets each frame it was rendered;
- a Deadlock custom game, filmed through the observers it adds;
- vMix's [Web Controller](https://www.vmix.com/help30/WebController.html)
  on, on port 8088, as vMix ships it;
- a Replay session;
- access to the internet, for the Deadlock API (`api.deadlock-api.com`) and
  Valve's relay, which serves the match's broadcast.

30rock reads and writes Replay's events only through vMix's Web
Controller, so leave it on, at port 8088, on the Web Controller tab of
vMix's Settings.
30rock doesn't log in: if you give the Web Controller a password, tick
`Allow software on this computer access without login` there too. Where
30rock's window says the Web Controller isn't answering on port 8088, look
there first. The installer leaves vMix's settings alone, since vMix keeps
them for each Windows account.

30rock works only with a custom game's spectating: the observers that a
custom game adds see the match live, as its players do, and 30rock lines
their video up with the match on that basis. It doesn't work with any other
spectating of a match, such as a public match watched in the game.

Closing the window leaves it running in the tray, whose menu quits it.
`30rock.exe --start` starts it without its window unless it's running, and
`30rock.exe --quit` quits the running copy.

## Annotations

30rock fills in the events you mark in Replay, and makes none of its own.
It leaves an event's in and out points alone. In the text of its first
angle, it writes what the match did between the event's in and out points,
as three sections separated by semicolons, such as
`2k1a1o;A_<name>;12:31-12:45`:

- **First:** the principal player's kills and assists, and the objectives
  their team took, as `2k1a1o`.
- **Second:** the principal player, with their team: `A_<name>` for Amber
  (the Hidden King), or `S_<name>` for Sapphire (the Archmother).
- **Third:** where the event falls on the game clock, from its in point to
  its out point, as `12:31-12:45`, and `-0:12` before the clock starts.

30rock picks the principal player from what happened between the in and out
points:

1. It focuses on the team that took more objectives. Where neither did, it
   focuses on the team that got more kills, and where both got as many, or
   none, on both teams.
2. Of the players in focus, those who got a kill or an assist count,
   whatever damage they dealt, and even where nobody got a kill. Where none
   of them did, all of them count.
3. The principal player is whichever of those dealt the most damage to
   heroes. A tie goes to the most kills, then the most assists, then the
   name.

The objectives only decide the team in focus, and the count in the first
section is the team's, whoever killed them. Where nobody in focus got a kill
or an assist or dealt damage, the first two sections read `-`.

30rock annotates an event about half a minute after its out point, once
the match's broadcast has reached it: Valve's broadcast trails the match by
30 seconds. It keeps the annotation current, so moving the event's in or
out point rewrites it, and so does changing the text of angle 1. If vMix
doesn't take the text after three tries, 30rock leaves it, and its window
says so.

Until then, angle 1 reads `PENDING`, from when 30rock first reads the event,
within 2 seconds of your marking it: don't tag it yourself, since 30rock
would write over the tag. Where 30rock finds it can't annotate an event
after all, since the event falls before what it read of the broadcast, or
past the broadcast's end, it writes `-` back, as vMix shows an angle never
set. Stop, and quitting 30rock, write `-` back to the events still
`PENDING` too, while Start/Restart takes them up again.

It lines an event up with the match by when its frames were rendered: when
srtrelay-sync-frontend handed them to vMix, less its clock slide, and a
fixed 150 milliseconds before vMix recorded them, for vMix's buffering of
its SRT inputs.

vMix doesn't address a session's first event by ID, so 30rock leaves it
unannotated.

30rock annotates only the events you mark while it follows the match. It
leaves alone the events Replay already had when it started following, but
those that read `PENDING`: an event's in and out points have no date, so an
event of an earlier day's at the same time of day would otherwise take this
match's texts. What it reads of the broadcast starts about a minute before
it starts following, and Valve's relay keeps the broadcast's start for only
a few minutes, so start following before the match does. Start/Restart
follows the match from that point on, and leaves the events already
annotated as they are.

That's a trade-off: 30rock doesn't pair what the observers' own clients
report with their video, or with the times coming down the wire, so it
can't tell whom a camera shows. An annotation describes the match in the
event's span, not what its camera follows. That's mostly to your benefit,
since an observer is often on an objective rather than on a team, or on
the part of the map in contention: such a clip names a player of the team
that took the objective, not whomever the observer happened to be near.

## Building

With the Go that `go.mod` names:

```powershell
go generate ./...
go build -ldflags "-H windowsgui" ./cmd/30rock
```

The installer also takes Rust, CMake, Visual Studio's C++ build tools,
LLVM, and [cargo-about](https://github.com/EmbarkStudios/cargo-about) 0.9.3.
It builds 30rock as above, and writes `target\msi\30rock-<version>-x64.msi`:

```powershell
git submodule update --init
cargo run --locked -p _30rock-msi
```

`pwsh test/sandbox/run.ps1` tests it in Windows Sandbox, out of sight:
installed through its pages, repaired, and removed, with a stand-in for vMix
whose start and exit open and close 30rock. Its help
(`Get-Help test/sandbox/run.ps1 -Full`) says how.
`pwsh test/sandbox/screenshots.ps1` takes the installer's pages and 30rock's
window, in `screenshots/`, the same way.

## Measuring

The delays that 30rock's design rests on are measured with the PowerShell 7
scripts in [`test/measure`](test/measure): `record-live.ps1` records a live
match's broadcast, `read-live.ps1` reads its timings, and `read-video.ps1`
finds when an event showed in a player's video, stamped by
[ChronoTV](https://github.com/regulad/ChronoTV). `replay-text.ps1` tests,
on vMix out of sight, how Replay takes the texts that 30rock writes. Each
script's help (`Get-Help <script> -Full`) says what it records or computes.

## Privacy

30rock's releases, and their installer, send crash reports, errors, and
usage statistics to Sentry, with roughly where each came from (its city,
region, and country) and nothing else that identifies you; a build from
source sends none.
[PRIVACY.md](./PRIVACY.md) says what's sent, and how to turn it off with
`DO_NOT_TRACK`.

To follow a match, 30rock gives the Deadlock API the match's ID, and asks
Valve's relay for the broadcast's clock, and each sees your IP address.
PRIVACY.md says what each gets.

## LLM usage

<!--AI_USAGE_DISCLOSED-->
Anthropic's Claude Code using the model Claude Opus 5.5 was used to accelerate
the iteration of this project.

## License

Free software, under the GNU Affero General Public License, version 3 or (at
your option) any later version ([`LICENSE.md`](LICENSE.md)).

The icon is Font Awesome Free 7.3.1's
[`person-skating`](https://fontawesome.com/icons/person-skating), copyright 2026
Fonticons, Inc., under
[CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). 30rock draws it in
colors of its own, and frames the copy at the top of this page to the whole
of its path.
