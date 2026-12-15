# Agent notes for 30rock

`30rock` is a daemon on the replay operator's vMix machine that annotates
the clips of vMix's Replay with what happened in the Deadlock match they
show. It learns when the frames going into vMix were rendered from
srtrelay-sync-frontend's named pipe (`regulad/srtrelay-sync-frontend`,
whose AGENTS.md says what the pipe writes, under "What else it feeds"),
learns the match's events from Valve's spectator broadcast (Deadlock's
match state, below), and puts both on one wall clock. It is the second
problem of Parker's entry to the DLNS hackathon, which his post
`content/blog/dl30rock.mdx`, on `regulad/landing`'s `drafting` branch,
describes. A clone's folder can have another name, such as `vMix30rock`,
so `.wakatime-project` files WakaTime's time under the project's name.

## Name

<!-- LTeX: rules-=SERIAL_COMMA_ON -->
- **The product is `30rock`, never `30rock for vMix`,** as Parker decided.
  vMix's brand guidelines (<https://www.vmix.com/brand-guidelines>, read
  2026-12-14) say: "The vMix trademark should not be used in product
  titles, domain names, app names, group and page names on any social media
  platforms (such as Facebook) without prior written approval from
  StudioCoast Pty Ltd directly." StudioCoast isn't asked. OBS's policy
  allows `CoolPlugin for OBS` (ChronoTV's AGENTS.md); vMix's makes no such
  exception.
  <!-- LTeX: rules#=SERIAL_COMMA_ON -->
- **vMix appears only in descriptions,** which the guidelines permit so
  long as nothing implies "that vMix supports, endorses, or is in any way
  affiliated with the product": "Works with vMix" beside the name, as in
  the guidelines' own example, or "compatible with vMix." Never
  "official," "partner" or "recommended by vMix," and never vMix's logo,
  in whole or in part, in `30rock`'s icon or branding.
- **The name is written `vMix` in prose,** with a lowercase v and an
  uppercase M, as the guidelines require.
- **The repository is `regulad/30rock`,** as Parker decided: a repository
  or package named for vMix would be an app name under the same rule.
- **It isn't a plugin,** since vMix has no SDK for one
  (srtrelay-sync-frontend's AGENTS.md, "Scope"). The post calls it a
  daemon.
- **The name stands beside the US mark `30 ROCK`** (Reg. No. 3,882,956, in
  Class 41, entertainment), as Parker decided, since `30rock` is software.

## Deadlock's match state

What follows is from Parker's notes of 2026-12-06, whose measurements the
project's history holds, and from deadlock-api.com's OpenAPI spec 0.1.0
(`https://api.deadlock-api.com/openapi.json`, read 2026-12-14).
deadlock-api.com is a community project, not Valve's, so its endpoints are
checked again before code relies on them.

- **Everything comes from Valve's spectator broadcast,** since Valve gives
  Deadlock no real-time API and no game state integration. The replay
  operator's machine doesn't run Deadlock, so deadlock-api.com's spectating
  is what gets the daemon a match's broadcast.
- **DLNS plays Deadlock's custom games, with their default settings,** as
  Parker said, so a private bot lobby's broadcast stands in for a DLNS
  match's.
- **The broadcast, raw:** `GET /v1/matches/{match_id}/live/url` spectates
  the match and returns `broadcast_url`, and sometimes `lobby_id`. Valve's
  relay, not deadlock-api.com, serves the broadcast from that URL (below),
  to a parser that reads it. deadlock-api.com names two: Haste
  (`blukai/haste`, Rust) and Demofile-Net (`saul/demofile-net`, C#).
  - Only a call that spectates a match counts toward the limit, and a
    match spectated in the past hour comes from its cache. Without a key,
    it's 6 an hour per IP; with one, 10 in 10 minutes and 50 an hour per
    key. Every client shares a global limit as well: 60 in 10 minutes and
    300 an hour without keys, and 20 in 10 minutes and 100 an hour with
    them. A production takes a key, so that the limit every keyless client
    shares can't stop it. Neither the spec nor deadlock-api.com's site says
    how a key that isn't a patron's is issued.
  - A key goes in the `X-API-KEY` header or the `api_key` query parameter
    (the spec's security schemes), and gives its requests a larger share
    of the database's queue too.
  - `live/url` spectated a private bot lobby's match.
  <!-- LTeX: rules-=EN_A_VS_AN -->
- **The broadcast, parsed:** `GET /v1/matches/demo/live/query` parses the
  broadcast on deadlock-api.com's servers and streams the rows of a SQL
  `query` as server-sent events while the match plays: a `message` event
  for each row, as a JSON object, `status` events while the relay spins up,
  an `end` event as the broadcast ends, and an `error` event for a failure.
  - It takes `match_id`, which spectates under `live/url`'s limits, or
    `broadcast_url`, which doesn't. So 30rock spectates a match once: it
    calls `live/url` for the `broadcast_url`, and gives every query that,
    never `match_id`, so that its several queries, and each query it opens
    again after a stream closes, spend no spectate. One spectate a match
    fits in the 6 an hour that an IP gets without a key.
  - Its tables are the broadcast's entities and events, which
    `GET /v1/matches/demo/schema` lists: 934 entity tables and 67 event
    tables in the schema of match 153861898. Every row has a `tick`.
    `HeroKilledEvent`, `BossKilledEvent` (with `entity_killed_class` and
    `gametime`), `CCitadelGameRules` (with the game clock's fields, below)
    and `CCitadelPlayerController` (with `m_iszPlayerName`, `m_iTeamNum`
    and `m_hHeroPawn`) are among them.
  - A query that only projects streams its rows as they're decoded. One
    with a `WHERE` clause gave a live match no rows, only a `: ping`
    comment, in 25 to 100 s, though the spec says filtering streams too, so
    a client filters the rows itself. A `GROUP BY` or `ORDER BY` over the
    match gives its rows only once the broadcast ends, and a query whose
    rows go unread, or a join or aggregation that holds them, is stopped
    once it buffers 128 MiB.
  - An entity's row comes at each tick the entity changes, about every
    tick for a player's controller or pawn, and carries each column's
    current value, leaving a null column out.
  - A stream can close before the broadcast's `end`: two that had given no
    rows closed together 45 s in. A query opened again starts 8 fragments
    behind the live edge (below), so it loses no row if opened at once,
    and gives some rows again.
  - Opening a query past a client's limit ends its oldest with an `error`
    (409). The spec says the limit is 16; the error said "at most 32 run at
    once," after a client had opened 34 queries in 28 minutes, never more
    than 7 at a time, so a query the client closes seems to count for a
    while. An IP starts 20 queries a minute, and all clients together 100.
  <!-- LTeX: rules#=EN_A_VS_AN -->
  - Given `broadcast_url`, a query starts at `/sync`'s `fragment`, 8
    fragments behind the live edge, and catches up. At the edge, it gave a
    fragment's first row 0.7 to 3.7 s after Valve's relay first served the
    fragment, with a median of 1.0 to 1.4 s in each run (a public 64-tick
    match, 2026-12-14, `test/measure`). In a 30-minute custom game, a
    kill's row came 0.8 to 2.4 s (median 1.3) after the relay first served
    its fragment, and 1.3 to 4.7 s (median 3.2) after the relay had its
    tick, by `t_relay` (below). A heavy query trails further: one of every
    pawn at every tick gave a fragment's first row 3.6 s (median) after the
    relay served it.
  - Its SQL folds unquoted names to lowercase, so a column with capitals is
    quoted. The game rules are `CCitadelGameRulesProxy`'s columns, such as
    `m_pGameRules__m_eGameState`: the schema's `CCitadelGameRules` table
    gave no rows in 5 minutes of a live match. An enum comes as its bytes in
    hex, little-endian, so `0700000000000000` is 7. The game clock's fields
    (the parser's, below) come as `m_pGameRules__m_bGamePaused` and the
    like, each row with its `tick`, and with `ti` as `1 / tps` they gave
    the game time that the HUD showed.
  - A hero's kill names pawns, by entity index. `CCitadelPlayerPawn`'s
    `m_nHeroID` is null, so a pawn's player is the controller whose
    `m_hHeroPawn` names it. A handle's low 14 bits are its entity's index:
    `m_hHeroPawn` 7061580 named pawn 76.
  - `BossKilledEvent`'s `gametime` is the server's time, the tick over
    `tps`, not the game clock.
- **After a match:** `POST /v1/matches/demo/query` runs up to 16 SQL
  queries over a finished match's demo as a job, taking about 13 s and up
  to a minute, whose results are Parquet or NDJSON files.
- **Finding a match:** `GET /v1/matches/live/urls` lists the broadcast URLs
  available, and `GET /v1/matches/active` the top 200 live matches of the
  game's Watch tab, filtered by `account_id` or `account_ids`, each at 100
  requests a second per IP. Cloudflare caches `/active`
  (`max-age=120, stale-while-revalidate=120`), so its data can be minutes
  old. `POST /v1/matches/custom/create` makes a custom
  match from a bot account, which posts the match's ID to a callback URL
  as the match starts.
- **30rock uses only free routes,** as Parker decided, and `README.md` says
  so. Every route above is free, with a key or without one, which only
  raises its limits. What costs money, and what 30rock never uses:
  - the patron routes, which put a player's own Steam accounts first in
    line to have their matches fetched, and take a key tied to a Patreon
    membership ($1.50 a month);
  - `live.deadlock-api.com`, a service of its own ($0.50 a match), whose
    free endpoint serves only a demonstration match.
- **Valve's relay** serves paths under `broadcast_url`: `/sync`;
  `/{signup_fragment}/start` and `/{fragment}/full`, once each, to join;
  then `/{fragment}/delta` for each fragment in turn. A 404 is a fragment
  not yet published.
  - `/sync` answers "Broadcast not ready," with a status other than 200,
    for 40 to 50 s after the first `live/url` call. Then it gives JSON:
    `tick`, `endtick`, `maxtick`, `rtdelay`, `rcvage`, `fragment`,
    `signup_fragment`, `tps`, `keyframe_interval`, `map` and `protocol`.
  - Each response's body is gzip (`1f 8b`), which an HTTP client inflates
    only where it's told to: `fetch()` does, and curl without
    `--compressed` doesn't.
  - A 404 response says `Content-Encoding: gzip` over a 50-byte body that isn't
    gzip, so a client that inflates every response, as .NET's automatic
    decompression does, fails on it rather than seeing the 404.
  - A fragment is `keyframe_interval` x `tps` ticks (3 s). `sync.fragment`
    trails the newest data, `maxtick`, by about `rtdelay` (22 to 24 s), as
    far behind as the relay recommends a client stays. Reaching the live
    edge means fetching deltas onward from `sync.fragment` until one 404s.
  - A fragment expires within minutes: the first 7 of a match were gone 4
    to 5 minutes in. So a match is spectated as it starts, and recorded
    throughout.
  - `tps` differs between matches (32 in a private lobby, 64 in a public
    match), so it's read from each match's `/sync`.
- **The parser:** `@deademx/deadlock` with `@deademx/engine` (both 5.1.0)
  parses the broadcast as `DemoSource.HTTP_BROADCAST`: the inflated bodies
  concatenated in order (start, full, then each delta), with no framing of
  their own. A parser kept alive can take each delta as it comes; parsing
  from the start at every fragment took 6.7 s from a tick to its event.
  - The legacy package `deadem`, installed beside them, brought a
    mismatched engine, and parsing then found no events, only a warning of
    "unhandled bytes."
  - A hero's kill is `CITADEL_USER_MESSAGE_HERO_KILLED`, with
    `entindexVictim`, `entindexScorer` (the killer, before
    `entindexAttacker`) and `entindexAssisters`. `demo.getEntity(idx)`
    gives a hero's `CCitadelPlayerPawn`, whose `m_hOwnerEntity` is its
    controller, with `m_iszPlayerName` and `m_iTeamNum`. A killer that
    isn't a hero is its entity's class, such as `CNPC_TrooperBoss` for a
    guardian. A dead hero's controller's `m_hPawn` is an observer's pawn,
    so a hero is matched by its hero ID or its pawn's index instead.
  - A boss's or an objective's kill is `CITADEL_USER_MESSAGE_BOSS_KILLED`,
    with `entityKilled` (a handle) and `objectiveTeam`.
  - The game clock is `CCitadelGameRulesProxy`'s `m_pGameRules`:
    `m_bGamePaused`, `m_eGameState`, `m_flMatchClockAtLastUpdate` (`at`)
    and `m_nMatchClockUpdateTick` (`atTick`). With `ti`, the server's tick
    interval (`demo.server.tickInterval`), and `tick`, the latest
    `SVC_PACKET_ENTITIES` message's `serverTick`, the game's time is `at`
    while paused or in state 6, and otherwise
    `at + max(tick - atTick, 0) * ti`. State 7 is a match in progress.
- **Three clocks:** the server's tick `n`, which never goes back; the game
  clock, which the game rules hold while the game is paused, and which
  began about 48 s after the first tick in a bot lobby, so it's computed
  from the game rules, never from a fixed offset; and the wall clock, UTC.
  - `t_relay(n)`, when the relay had tick `n`, is `n / tps` plus the
    median offset of the pairs `(time of /sync's response - rcvage,
    maxtick)` within a minute of it. In a 30-minute custom game, the pairs
    stayed a median of 4 ms from it, but answers up to 3 s late came in the
    match's first two minutes, which pull a least-squares line off. The
    host's clock is disciplined by NTP, or every `t_relay` carries its
    error.
  - `t_real(n) = t_relay(n) - D`, `D` being how far the relay trails what
    the players' screens show. `D` was 29.6 to 30.1 s, Source's `tv_delay`
    of 30 s, in a 32-tick custom game with its default settings: from
    when 4 events over 30 minutes (3 kills and a death) appeared in the
    player's own kill feed, in video that ChronoTV stamped (2026-12-14). The
    HUD's game clock agreed to its whole second, so a clip's HUD shows the
    broadcast's game time.

## The front end's code

- **The Go module is at the repository's root** (`go.mod`), on
  srtrelay-sync-frontend's stack, with its Go and its versions of the
  modules both take, as Parker decided. Much of the code is
  srtrelay-sync-frontend's, copied, as Parker decided: the tray, the
  window's workarounds, one copy running, the diagnostics, the icons, and
  the resources. A fix to either copy belongs in the other too.
  - `cmd/30rock` is the tray application: its window and tray icon
    (`app.go`), its status (`status.go`), the icons it loads from its
    resources (`icons.go`), its version (`version.go`), and its start
    (`main.go`). `icons/` draws the icons, as a program of its own.
  - `internal/vmix` asks vMix's API for its version and edition.
  - `internal/settings` keeps `settings.toml`, which holds the match's ID,
    in `%LOCALAPPDATA%\30rock`, where the log is too (`log.txt`, and the
    last run's `log.old.txt`), and what Go writes as 30rock crashes
    (`crash.txt`, and the last run's `crash.old.txt`).
  - `internal/files` writes a file whole, through a file beside it.
  - `internal/diagnostics` reports to Sentry (Diagnostics, below).
- **The window is minimal,** as Parker decided: a field for the match's ID,
  a Start/Restart button that saves it, and vMix's connection status. It
  shows the status every 500 ms from what a goroutine asking vMix's API
  every 5 s last got, so the window's thread never waits on vMix. With a
  match saved, 30rock starts in the tray; without one, it
  opens its window. The field is a `LineEdit` read as a `uint64`, since a
  `NumberEdit` holds a `float64`.
- **Build it** with `go generate ./...`, then
  `go build -ldflags "-H windowsgui" ./cmd/30rock`, with `GOAMD64=v3`, as
  CI does (`.github/workflows/check.yml`). `go generate` draws the icons
  (below), then builds them, the manifest walk needs (Common Controls 6,
  per-monitor DPI awareness) and the version resource, from
  `winres/winres.json`, with `go-winres`, a tool of `go.mod`, into
  `rsrc_windows_amd64.syso`, which git ignores. Such a build sends nothing
  (Diagnostics, below).
- **A version is its release's date,** `YYYY.M.D`, and `YYYY.M.D_N` for a
  later release on the same day, as srtrelay-sync-frontend's is:
  `winres.json`'s `ProductVersion`, which `version()` reads and
  `winres_test.go` holds the other three versions to.
- **The icon is Font Awesome Free's `clapperboard`,** as Parker chose it,
  used as srtrelay-sync-frontend uses its own, under CC BY 4.0:
  `README.md` gives the attribution, and the window's footer links it.
  `icons/clapperboard.svg` is Font Awesome's file byte for byte, at the
  commit `icons/main.go` names, which the whitespace hooks leave alone
  (`.pre-commit-config.yaml`). `icons/` draws it in a color for the program
  and one for each of the states in `status.go` (`health`):
  - An ICO file each, of every size Windows may show an icon at, into
    `winres/`, which git ignores. The program loads them from its resources
    by their IDs in `winres.json`, and Windows picks the size for each place
    and scale.
  - `icons/app.svg`, which `README.md` shows, framed to where the path is
    inked, since the clapperboard leaves the top and bottom eighths of its
    `viewBox` empty: the one file `go generate` writes that git keeps, since
    GitHub shows only what's committed. CI fails where it isn't what
    `go generate` writes.
- **One copy runs on the computer,** as srtrelay-sync-frontend's does: a
  copy that finds the named event `Local\30rock.show` already made signals
  it and exits, which opens the running copy's window, or exits without
  signaling, with `--start`. Then the mutex `Global\30rock`: a copy that
  finds it held, by a copy in another user's session, says so and exits, or
  exits silently with `--start`. `--quit` signals `Local\30rock.quit`.
- **Pitfalls,** which srtrelay-sync-frontend's AGENTS.md measures under
  "The frontend's code," and which `app.go` works around as its `app.go`
  does:
  - A `MainWindow` of `tailscale/walk` shows its empty toolbar over the
    window, and Tab doesn't move between its controls
    (`tailscale/walk#134`). `app.go` hides the toolbar with `ShowWindow`,
    runs `IsDialogMessage` from a pre-translate handler, then the window's
    `OnPostDispatch`, which that skips, and stacks each container's
    controls in the order walk made them, which Tab follows.
  - A walk form disposed after `Application.Exit` panics, so the window,
    which hides rather than close, is left for Windows to destroy as the
    process exits.
  - A walk `Label` of several lines is clipped, so the instructions and
    vMix's status are each a `TextLabel`, which is never narrower than its
    widest line unless its `MinSize` sets a width.

## Diagnostics

- **30rock reports to Sentry as srtrelay-sync-frontend does,** as Parker
  decided: its crashes, its errors, its usage and this computer, which
  `PRIVACY.md` describes for the operator, through `sentry-go`, in
  `internal/diagnostics`, to the Sentry project that `regulad/homelab`'s
  `tofu/sentry` makes for it.
  - Only a release sends anything. `project` holds the DSN, and a release's
    build builds it in with
    `-X github.com/regulad/30rock/internal/diagnostics.dsns=1`, and sets
    `diagnostics.environment` to `production` the same way. While `project`
    is empty, no build sends anything. `DO_NOT_TRACK` turns it off.
  - Events name the release `30rock@<version>`, with `+<commit>` for any
    build but a release's, from the version resource and the commit Go's
    build records.
- **Nothing it sends identifies the operator.** The user is `anonymous`,
  and `scrub` clears `server_name`, which `sentry-go` fills with the
  computer's name. 30rock's own log records go with their messages, an error
  as an event and anything at Info or Warn as a breadcrumb, and with only
  their attributes that are numbers, durations or booleans (`Handler`). So a
  message 30rock logs is constant text, what varies goes in its attributes,
  and the match's ID is never one. 30rock has no clock check of its own:
  srtrelay-sync-frontend, on the same computer, reports the clock.
- **Its usage statistic is a transaction,** as a workaround for
  <https://github.com/getsentry/sentry-go/issues/360>: `run` (`app.run`),
  each run, which `runApp` ends once the window is made rather than as
  30rock quits, so that a run is counted however it ends. It says whether
  the run before crashed, whether a match is set (never which), and whether
  30rock showed its window.
<!-- LTeX: rules-=UPPERCASE_SENTENCE_START -->
- **The end of Windows' session ends the run:** Windows sends
  `WM_ENDSESSION` to 30rock's window as the session ends, and Restart
  Manager as it closes 30rock. While handling it, `endSession` sends what
  diagnostics hold, and then quits. walk handles neither that nor
  `WM_QUERYENDSESSION`, so `app.go` subclasses the window's procedure.
<!-- LTeX: rules#=UPPERCASE_SENTENCE_START -->
- **A crash is reported at the next start.** Go writes what it prints as
  30rock crashes to `crash.txt` (`debug.SetCrashOutput`), which each start
  moves to `crash.old.txt`, and reports where it isn't blank: the crashing
  goroutine's stack, read with `maruel/panicparse`.
- **A panic stops only its task:** every goroutine 30rock starts defers
  `diagnostics.Recover`, which logs and reports the panic. A panic on
  walk's thread, the window's, still crashes 30rock.

## Measuring

- **`test/measure/record-live.ps1` records a live broadcast's timing,**
  from Valve's relay and deadlock-api.com's live query side by side, and
  `read-live.ps1` reads what it recorded. Each script's help says what it
  records or computes. A match listed by `/v1/matches/live/urls` needs no
  spectate, so a recording costs none of the spectate limits. One that
  isn't listed, such as a private lobby's, takes `-Spectate`, which
  spectates it once.
- **`relay-clock.ps1` computes `t_relay`** from a recording, for
  `read-live.ps1` and `read-video.ps1`, which dot-source it: use it rather
  than fitting the relay's clock again.
- **A player's video gives the real time,** for `D`. FFmpeg's `showinfo`
  prints each decoded frame's ST 0604 payload from ChronoTV, in display
  order, so the stamp of the frame where an event first shows is read
  directly. `read-video.ps1` tiles the HUD's kill feed or game clock
  around `t_relay(n) - D` for a guess of `D`, with each tile's stamp. The
  kill feed adds each entry at the bottom and drops the oldest from the
  top, so the top entry's changing marks an expiry, not a kill.
- **`video-stamps.ps1` decodes a stamp as ChronoTV's
  `test/read-stamps.ps1` does,** whose `trace_headers` reading gives the
  stamps in decoding order, without their frames.

## Layout

- **The root holds only what a tool reads from there:**
  `.pre-commit-config.yaml` and `git-conventional-commits.yaml`
  (pre-commit and its conventional-commits hook), `.gitattributes` and
  `.gitignore` (git), `.wakatime-project` (WakaTime), `go.mod` and `go.sum`
  (Go), and `README.md`, `PRIVACY.md`, `LICENSE.md` and this file. A
  `go build` with `-o 30rock.exe` writes `30rock.exe` there, which git
  ignores.
- **`cmd/30rock/` and `internal/`** are the front end's code (above).
- **`.github/`** holds `settings.yml`, which the Probot Settings app
  applies over `regulad/.github`'s, `dependabot.yml`, and
  `workflows/check.yml`.
- **`.vscode/ltex.dictionary.en-US.txt`** is the project's words, for LTeX+
  and Codebook; `.gitignore` keeps the rest of `.vscode/` out.
- **`test/measure/`** holds the measuring scripts (above).
