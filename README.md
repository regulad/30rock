# `30rock`

Annotates the clips of vMix's Replay with the events of the Deadlock match
they show, read from Valve's spectator broadcast and lined up with when each
frame was rendered.

## Measuring

The delays that 30rock's design rests on are measured with the PowerShell 7
scripts in [`test/measure`](test/measure): `record-live.ps1` records a live
match's broadcast, `read-live.ps1` reads its timings, and `read-video.ps1`
finds when an event showed in a player's video, stamped by
[ChronoTV](https://github.com/regulad/ChronoTV). Each script's help
(`Get-Help <script> -Full`) says what it records or computes.

## LLM usage

<!--AI_USAGE_DISCLOSED-->
Anthropic's Claude Code using the model Claude Opus 5.5 was used to accelerate
the iteration of this project.

## License

Free software, under the GNU Affero General Public License, version 3 or (at
your option) any later version ([`LICENSE.md`](LICENSE.md)).
