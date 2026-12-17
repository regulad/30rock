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
    A 429 means the server as a whole is at its limit of live queries (the
    spec, read again 2026-12-15).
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
  - `CCitadelPlayerController` carries each player's running totals in
    `m_PlayerDataGlobal__m_iHeroDamage`, the damage they dealt to heroes,
    `m_PlayerDataGlobal__m_iPlayerKills` and
    `m_PlayerDataGlobal__m_iPlayerAssists` (the schema of match 154701651,
    read 2026-12-15), so what a player did over a span is their totals at
    its end less those at its start. A query of the controllers gives about
    a row a tick for each one, the spectators' included: 153,230 rows in
    150 s of a public 64-tick match (154926665), whose last row trailed the
    relay's clock by 3.2 s.
  - `BossKilledEvent`'s `objective_team` is the team that lost the
    objective: in match 154493121, every objective that a hero of team 2
    killed said 3, and every one that a hero of team 3 killed said 2. A
    neutral boss (`entity_killed_class` 8, twice in that match) said 4, and
    goes to the team of its killer, `entity_killer`, a handle to the
    killer's pawn.
  - `CCitadelTeam`'s `m_szTeamname` names team 2 `Amber` and team 3
    `Sapphire`, team 1 `Spectator`, team 4 `NEUTRAL` and team 0
    `Unassigned`: `SELECT tick, entity_index, "m_iTeamNum", "m_szTeamname",
    "m_iScore" FROM CCitadelTeam`, over public match 154918978. A
    spectator's controller has `m_iTeamNum` 1, and a `m_hHeroPawn` whose low
    14 bits are all set, which names no entity.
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

## Annotating Replay

- **30rock fills in the operator's own events,** as Parker decided, rather
  than making events of its own: it writes what the match did between an
  event's in and out points into the text of the event's angle 1, as Parker
  decided, and leaves its marks and Replay's position alone. The text is
  three sections separated by semicolons, in the order Parker laid them out
  (`internal/match`'s `Texts`):
  1. `XkYaZo`: `X` kills and `Y` assists by the principal player, and `Z`
     objectives that the principal player's team took, between the in and
     out points.
  2. The principal player, as `A_<name>` for Amber (the Hidden King) or
     `S_<name>` for Sapphire (the Archmother).
  3. Where the event falls on the game clock: the clock at the in point and
     at the out point, each cut to its whole second, as `12:31-12:45`, and
     `-0:12` before the clock starts.

  So angle 1 reads, for example, `2k1a1o;A_<name>;12:31-12:45`.
- **The principal player** is chosen over the span between the in and out
  points, as Parker decided (`principal`, in `internal/match`):
  1. The team in focus is the one that took more objectives, or else the
     one whose players got more kills, or else both, where they got as many
     or none.
  2. Of its players, those who got a kill or an assist count where any did,
     whatever damage they dealt, and even where nobody got a kill, and all
     of them otherwise.
  3. The principal player is whichever of those dealt the most damage to
     heroes, the most `m_iHeroDamage` (Deadlock's match state, above). A
     tie goes to the most kills, then the most assists, then the name.

  The objectives only decide the team. `Z` is how many the principal
  player's team took, whoever killed them, a trooper included. Where nobody
  in focus got a kill or an assist or dealt damage, the first two sections
  are `-`, as an angle vMix never set reads, and the third still reads the
  clock: `-;-;12:31-12:45`.
  30rock doesn't know whom an observer's feed shows, since it doesn't
  pair the observers' own data with their video. So a clip of an objective
  names a player of the team that took it, rather than whomever an observer
  happened to follow. `README.md` says so for the operator, as Parker asked.
  The heuristic has room for improvement, as Parker said: one that takes
  state from the observer, such as whom its camera follows, could name the
  player a clip shows.
- **An event's moment in the match** comes through three clocks:
  - The event's in and out points are positions on Replay's recording
    timeline, which is this computer's time of day when Replay recorded
    those frames (vMix's Replay API page, below), a clock that
    srtrelay-sync-frontend keeps accurate. They have no date, so 30rock
    dates the out point by Replay's `nowTimecode` (below), on or before it,
    and the in point on or before the out point, which carries an event over
    midnight (`vmix.At`).
  - srtrelay-sync-frontend's pipe gives, with this computer's time, the
    clock slide: how long before then the frames it's handing vMix were
    rendered. `internal/pipe` keeps each change of the slide, so a point
    takes the slide in effect when Replay recorded it. vMix shows the frames
    later still, by its input's SRT latency and decoding (its AGENTS.md,
    "What else it feeds").
  - The observers that a custom match adds see the match live, as its
    players do, as Parker said. So a frame of an observer's feed rendered at
    `t` shows the tick `n` whose `t_real(n)` is `t` (Three clocks, above),
    with `D` taken as 30 s (`match.TVDelay`). So 30rock works only with a
    custom match's observers, never with a match spectated any other way,
    as Parker said, and `README.md` tells the operator.
- **vMix's own latency is taken as a fixed 150 ms,** as Parker decided, for
  its SRT input's buffering (`vmixLatency`, in `internal/annotate`): Replay
  records a frame that long after srtrelay-sync-frontend hands it over, so
  a point's frames were rendered at the point, less 150 ms, plus the slide
  in effect then.
- **A pitfall: 30rock doesn't measure vMix's latency,** so where its input's
  SRT latency and decoding take longer than 150 ms, a span it reads starts
  and ends that much later in the match than the frames show.
- **An event is annotated once the broadcast's rows cover its out point,**
  about half a minute after it: `D`, the live query's lag behind the relay
  (3.2 s for the controllers' rows, above), and the slide. A pass every 2 s
  (`internal/annotate`) reads Replay's events, computes each covered
  event's text again from the rows, and writes angle 1 only where Replay
  shows other text there. So the text follows a change of an event's
  points, and an operator's change to angle 1 is written over. The
  rows cover a span from the latest of the controllers' and the rules' first
  ticks to the controllers' last, since the rules' rows come only as the
  clock changes (`match.Covered`).
- **Until then, angle 1 reads `PENDING`** (`Pending`, in
  `internal/annotate`), as Parker decided, so that the operator doesn't tag
  an event that 30rock would write over. The pass writes it to each event
  whose rows may still come: one it can't yet place on the relay's clock,
  for want of a slide or of `/sync`'s answer, and one past the rows' last
  tick before the broadcast ends. The rows never cover an event whose in
  point comes before their first tick (`match.IsEarly`), or whose out point
  comes after their last once every query has read the broadcast to its
  end, so such an event that reads `PENDING` gets `-` back, as an angle
  vMix never set reads. Stop, and quitting, write `-` back to every event
  still `PENDING` (`Release`), while Restart leaves them to the next
  annotator, which takes them up.
- **30rock leaves alone the events Replay had at its first read of them**
  (`existing`, in `internal/annotate`), but those that read `PENDING`, which
  an earlier annotator marked: an event's in and out points have no date,
  so in a session kept across days, an event of an earlier day's at the
  same time of day would take this match's texts. They're known by
  their ID and points, so a session opened later, whose events are new,
  is annotated. A query's rows start about a minute before following
  starts (`D` and the 8 fragments it starts behind), so few events marked
  before that are lost.
- **vMix's Replay API**
  (<https://www.vmix.com/help30/ReplayAPI.html>, read 2026-12-15):
  `http://127.0.0.1:8088/ReplayEventsAPI/` lists the session's events, in
  20 lists. Each event has its `inPoint` and `outPoint`, as a time of day
  to the hundredth of a second (`17:03:03.00`), with no date; its `id`,
  shortened (`2` for `0002`), though many functions take it with its
  zeros; and a `description` and a `selectedAngles` for each camera the
  session uses, so the list holds an angle's text only where the session
  has that many cameras. An angle that was never set reads `-`. vMix
  30.0.0.38 serves it as `text/xml; charset=utf-8`, with no XML declaration,
  in UTF-8, which Go's `encoding/xml` reads as it is, letters outside ASCII
  included (`replay-text.ps1`).
  - `http://127.0.0.1:8088/ReplayAPI/` gives `nowTimecode`, "the last
    available frame," as a date and time of day with no zone
    (`2026-12-02T00:48:12.478`). In vMix 30.0.0.38, an event's out point
    was `nowTimecode` as it was marked, and its in point that less the
    seconds asked for, to 0.02 s; and `nowTimecode` trailed this computer's
    clock by 0.02 to 3.23 s, in bursts, with a median of 0.78 to 1.18 s.
- **`ReplaySetEventTextCameraByID` sets an angle's text,** "the text of the
  specified angle (1-4)," whose value is `ID,Camera,Text`, as in
  `001,3,angle3text` (vMix's Shortcut Function Reference,
  <https://www.vmix.com/help30/ShortcutFunctionReference.html>, read
  2026-12-15). No function sets an event's other metadata. In vMix
  30.0.0.38 (`vmix.SetEventText`):
  - The function reads the ID as a number, so 30rock sends it in decimal,
    as the list gives it: the zeros an ID has on screen differ between
    sessions, 3 digits in a new one and 4 in another.
  - Only the first two commas split the value, so `5,2,a,b,c` sets `a,b,c`,
    and a text keeps its commas. A text percent-encoded as UTF-8, as Go's
    `net/url` encodes it, came back intact outside ASCII too.
  - It answers 200, `Function completed successfully.`, even where it
    changed nothing, so only the events read back tell whether a text took.
    30rock writes an angle's text at most 3 times (`maxTries`) and then
    leaves the angle, and the window says so. It answers 500 without a
    `Value`, so 30rock always sends one: an empty text sets an empty text,
    and `-` sets `-`.
  - Given angle 1, it took its text.
- **A pitfall: Replay's first event can't be named.** Given ID 0, vMix
  30.0.0.38's `ReplaySetEventTextCameraByID` answers 200 and changes
  nothing. 30rock leaves event 0 unannotated, as Parker decided, rather than
  select it to write it, which would move the operator's selection. It logs
  that once a run, and `README.md` tells the operator.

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
  - `internal/vmix` asks vMix's API for its version and edition, and reads
    and writes Replay's events (`replay.go`).
  - `internal/deadlock` asks deadlock-api.com for the broadcast's URL, runs
    its live queries over the broadcast, and asks Valve's relay's `/sync`.
    It reads the server-sent events with `tmaxmax/go-sse`'s `sse.Read`, and
    `Follow` opens a query's stream again as it closes.
  - `internal/match` holds what the rows say: the relay's clock (a port of
    `test/measure/relay-clock.ps1`), the game clock, the players' totals,
    the objectives, and an event's principal player and texts.
  - `internal/pipe` reads srtrelay-sync-frontend's pipe, through
    `Microsoft/go-winio`, the module srtrelay-sync-frontend serves it with,
    and keeps the slide's changes.
  - `internal/annotate` follows a match and annotates Replay's events
    (Annotating Replay, above).
  - `internal/settings` keeps `settings.toml`, which holds the match's ID,
    in `%LOCALAPPDATA%\30rock`, where the log is too (`log.txt`, and the
    last run's `log.old.txt`), and what Go writes as 30rock crashes
    (`crash.txt`, and the last run's `crash.old.txt`).
  - `internal/files` writes a file whole, through a file beside it.
  - `internal/diagnostics` reports to Sentry (Diagnostics, below).
- **The window is minimal,** as Parker decided: a field for the match's ID,
  Start/Restart, which saves it and follows the match from the start, and
  Stop, over two lines, which say nothing of each other: how following the
  match goes, and vMix's connection status (`status.go`). Each line is green
  where it's well and amber where it's in trouble (`health`): vMix's always
  has a color, and the match's has one from Start/Restart on. It shows both
  every 500 ms from what a goroutine asking vMix's API every 5 s, and the
  annotator, last got, so the window's thread never waits on either.
- **30rock follows no match until Start/Restart,** as Parker decided, even
  with one saved, since the operator hails it as they need it, as
  srtrelay-sync-frontend's. It opens its window as it starts, or starts in
  the tray with `--start`. 30rock keeps each match's broadcast URL while it
  runs, so that following a match again spectates it no more. The field is
  a `LineEdit` read as a `uint64`, since a `NumberEdit` holds a `float64`.
- **Two tests are opt-in,** since they read what CI lacks: with
  `_30ROCK_RECORDING` naming a recording of `record-live.ps1`'s,
  `internal/match` holds its relay clock to `relay-clock.ps1`'s and its game
  clock to `read-live.ps1`'s; and with `_30ROCK_LIVE_BROADCAST` naming a
  live match's broadcast URL, `internal/annotate` follows it for
  `_30ROCK_LIVE_SECONDS` (150 by default), without vMix.
- **Build it** with `go generate ./...`, then
  `go build -ldflags "-H windowsgui" ./cmd/30rock`, with `GOAMD64=v3`, as
  CI does (`.github/workflows/check.yml`). `go generate` draws the icons
  (below), then builds them, the manifest walk needs (Common Controls 6,
  per-monitor DPI awareness) and the version resource, from
  `winres/winres.json`, with `go-winres`, a tool of `go.mod`, into
  `rsrc_windows_amd64.syso`, which git ignores. Such a build sends nothing
  (Diagnostics, below). The installer's builder builds it as a release does
  (The installer, below).
- **A version is its release's date,** `YYYY.M.D`, and `YYYY.M.D_N` for a
  later release on the same day, as srtrelay-sync-frontend's is:
  `winres.json`'s `ProductVersion`, which `version()` reads and
  `winres_test.go` holds the other three versions to.
- **The icon is Font Awesome Free's `person-skating`,** as Parker chose it,
  for the rink at Rockefeller Plaza, and since it's more distinctive than
  the clapperboard it replaced. It's used as srtrelay-sync-frontend uses its
  own, under CC BY 4.0: `README.md` gives the attribution, and the window's
  footer links it.
  `icons/person-skating.svg` is Font Awesome's file byte for byte, at the
  commit `icons/main.go` names, which the whitespace hooks leave alone
  (`.pre-commit-config.yaml`). `icons/` draws it in a color for the program
  and one for each of the states in `status.go` (`health`):
  - An ICO file each, of every size Windows may show an icon at, into
    `winres/`, which git ignores. The program loads them from its resources
    by their IDs in `winres.json`, and Windows picks the size for each place
    and scale.
  - `icons/app.svg`, which `README.md` shows, framed to where the path is
    inked, since an icon may not fill its `viewBox` to the edges: the one
    file `go generate` writes that git keeps, since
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
    the two status lines are each a `TextLabel`, which is never narrower
    than its widest line unless its `MinSize` sets a width.
  - A `TextLabel`'s text color takes only under a window with a
    background: walk answers its static control's `WM_CTLCOLORSTATIC` only
    where the label or one of its parents has a brush, and otherwise leaves
    it to `DefWindowProc`, which draws the text black. So the `MainWindow`'s
    `Background` is the system's button face, which it showed without one.

## Diagnostics

The installer's own diagnostics are under The installer, below.

- **30rock reports to Sentry as srtrelay-sync-frontend does,** as Parker
  decided: its crashes, its errors, its usage and this computer, which
  `PRIVACY.md` describes for the operator, through `sentry-go`, in
  `internal/diagnostics`, to the Sentry project `30rock` that
  `regulad/homelab`'s `tofu/sentry` makes for it.
  - Only a release sends anything, as srtrelay-sync-frontend's does. The DSN
    is in the source (`project`), and the installer's builder builds it in
    for a tag's build on GitHub, and for a trial, with
    `_30ROCK_DIAGNOSTICS=1` in its environment (`dsns`). The builder sets
    `diagnostics.dsns` with `-X`, and `diagnostics.environment` to
    `production` for a tag's build (`frontend_ldflags`). `DO_NOT_TRACK`
    turns it off.
  - Events name the release `30rock@<version>`, as the custom actions' do, with
    `+<commit>` for any build but a tag's on GitHub, from the version
    resource and the commit Go's build records.
  - The builder builds with `-trimpath`, so a frame names its file by the
    module path, `github.com/regulad/30rock/`, through which Sentry's code
    mappings link it to the repository.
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
- **Following a match is a transaction too:** `follow` (`match.follow`),
  from each start of following to its stop, at Start/Restart, at Stop or as
  30rock quits. It holds only counts and flags (`stopFollowing`). They say
  whether the broadcast's URL was known at the start and had at the end,
  and how often spectating failed; how often the relay answered, and its
  `tps`; each query's streams and rows, and whether the broadcast ended;
  whether the pipe gave a slide; and how many events were annotated, how
  many annotations Replay took, never `PENDING`, and how many writes
  failed. Its status is `failed_precondition` where it never
  had the URL, and `internal_error` where a panic stopped any of its work.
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

## The installer

- **The installer is srtrelay-sync-frontend's, copied,** as Parker decided:
  its builder (`installer/`), its custom actions (`crates/_30rock-msi-ca`),
  their diagnostics (`crates/_30rock-diagnostics`), its sandbox test
  (`test/sandbox/`) and its workflows. Each crate's docs, and each script's
  header, say what it took from srtrelay-sync-frontend's and what changed. A
  fix to either copy belongs in the other too. srtrelay-sync-frontend's
  AGENTS.md says, under "Scope" and "The installer," why each part is made as
  it is, and what it was measured to do.
- **Its crates and packages are named `_30rock`,** as Parker decided, since
  Cargo refuses a name that starts with a digit: `_30rock-msi`,
  `_30rock-msi-ca` and `_30rock-diagnostics`. The program, the MSI
  (`30rock-<version>-x64.msi`), `C:\Program Files\30rock`, the Start menu's
  shortcut and Sentry's release (`30rock@<version>`) keep `30rock`, and the
  environment variables the builder reads and gives start with `_30ROCK_`. A
  Windows Installer identifier can't start with a digit either, so the
  version's property is `ThirtyRockVersion` and the program's File key
  `_30rock.exe`; and C reserves names that start with `_` at file scope, so
  the diagnostics' C functions start with `thirtyrock_diagnostics_`.
- **`cargo run --locked -p _30rock-msi` builds the MSI:** 30rock as CI does,
  with `-trimpath`, then the custom actions, and writes
  `target\msi\30rock-<version>-x64.msi`. It needs the submodule
  `third_party/sentry-native` (not its own submodules), CMake, LLVM for
  `bindgen`, and cargo-about 0.9.3 on `PATH`, as CI fetches it
  (`.github/workflows/check.yml`), which builds and tests the MSI, unsigned.
  `main.rs` holds the tables, `ui.rs` the pages, `license.rs` the License
  and Privacy pages' text, and `notices.rs` `THIRD-PARTY-NOTICES.txt`. Its
  upgrade code and its components' GUIDs are 30rock's own, never
  srtrelay-sync-frontend's.
- **It installs per machine,** into `C:\Program Files\30rock`: 30rock,
  `LICENSE.md`, `PRIVACY.md` and `THIRD-PARTY-NOTICES.txt`, with a shortcut
  in the Start menu. Its pages are License, Privacy, vMix, then Install, and
  Done opens 30rock after an installation or an upgrade where its checkbox
  is ticked. It has no Clock page and no clock actions, as Parker decided:
  srtrelay-sync-frontend, on the same computer, keeps its clock. A newer
  version replaces an older one, and an older one refuses to install over a
  newer. It refuses an Arm PC and a processor without AVX2
  (`CheckProcessor`), and leaves `%LOCALAPPDATA%\30rock` alone.
- **It leaves vMix's settings alone,** as Parker decided. vMix's Web
  Controller, which serves the API 30rock reads and writes, "is turned on by
  default" (<https://www.vmix.com/help30/WebController.html>, read
  2026-12-15), and answered on port 8088 with no setup in vMix 30.0.0.38
  (`vmix.psm1`). vMix keeps its settings in .NET's per-user settings, a
  `user.config` for each Windows account, each vMix version and each folder
  vMix is installed in
  (`%LOCALAPPDATA%\StudioCoast_Pty_Ltd\vMix64.exe_Url_*\<version>\`), which
  holds the Web Controller's settings only once its Settings window has
  saved them, and which vMix rewrites whole as it does. So `README.md` tells
  the operator to leave the Web Controller on, and, with a password, to
  tick `Allow software on this computer access without login`, since 30rock
  doesn't log in.
- **A running copy quits first,** as srtrelay-sync-frontend's does:
  `QuitFrontend`, an immediate action just before `InstallValidate`, sets
  `Local\30rock.quit`, as `--quit` does, and waits up to 15 s for the copies
  in the installing user's session (`frontend.rs`). A copy in another user's
  session is left alone. `winres_test.go` holds the event's name and the
  flags the tasks run, and the builder's tests the file's name, to the
  custom actions'.
- **vMix opens and closes 30rock as it does srtrelay-sync-frontend,** as
  Parker decided, through scheduled tasks (`vmix.rs`, registered by
  `scheduler.rs`), where the vMix page's two choices are ticked. The
  installer turns on `Audit Process Creation` (event 4688) and
  `Audit Process Termination` (event 4689), and registers a task in the
  folder `\30rock` that the event of `vMix64.exe` starting triggers, which
  runs `30rock.exe --start`, and one that its exit triggers, which runs
  `30rock.exe --quit`. The triggers name `vMix64.exe` by its full path, which
  `CheckVMix` reads from vMix's uninstall entry. `ApplyVMix` records the
  choices in `HKLM\SOFTWARE\30rock`, which `CheckVMix` reads back at a repair
  or upgrade, and `RemoveVMix` deletes the tasks on removal, not an
  upgrade's.
- **The tasks wait for vMix, not srtrelay-sync-frontend,** as Parker
  decided: srtrelay-sync-frontend's short-lived copies (`--start` from its
  vMix task, `--quit`, and a second copy that opens the running one's
  window) start and exit the same program, so a task on its exit would
  quit 30rock whenever one of them exits.
- **Remove's "Disable auditing (not recommended)" turns that auditing off,**
  as srtrelay-sync-frontend's does, as Parker decided (`DisableAuditing`,
  `DISABLEAUDITING=1`): both subcategories, on removal, not an upgrade's.
  srtrelay-sync-frontend's vMix tasks rely on the same auditing, so ticking
  it as 30rock is removed stops them too, until srtrelay-sync-frontend's
  installer turns it on again, at its repair or upgrade.
- **winget's manifests are the builder's `winget` subcommand's,** as
  ChronoTV's and beamdump's are, through `fe-msi-kit`'s `winget`:
  `cargo run --locked -p _30rock-msi -- winget --msi MSI --url URL` writes
  them for a signed package into `target\msi\winget\<version>`. The package
  is `Regulad.30rock`, published by `Regulad`, and depends on
  `Regulad.srtrelay-sync-frontend`, with no least version, as Parker
  decided, since 30rock needs srtrelay-sync-frontend on the same computer.
  Its `PrivacyUrl` is `PRIVACY.md` as of the release's tag. `build.yml`
  writes them for a tag and attaches them to its GitHub release; nothing
  submits them to winget.
- **Diagnostics:** the custom actions report to a Sentry project of their
  own, `30rock-installer`, where their DSN is built in, as 30rock's is
  (Diagnostics): for a tag's build on GitHub, and for a trial
  (`_30ROCK_DSNS`, which the builder gives `rustc`). Any other build sends
  nothing, and `DO_NOT_TRACK` turns it off (`PRIVACY.md`). Events name the
  release `30rock@<version>`, with `+<commit>` and the environment
  `development` for any build but a tag's on GitHub, whose environment is
  `production`.
- **The notices** are cargo-about's for the custom actions' crates
  (`about.toml`), the C that sentry-native compiles in, go-licenses' for
  30rock's Go modules (a tool of `go.mod`), Go's own license, and Font
  Awesome's for the icon. The builder fails on any module go-licenses can't
  name a license for; go-licenses 2.0.1 names every one of 30rock's.
- **MSBuild's file tracker can't write a log past `MAX_PATH`** (error
  FTK1011), as srtrelay-sync-frontend found: under the custom actions'
  release build's `--target` folder, in GitHub's checkout, the logs of
  CMake's compiler checks for sentry-native passed it, so the diagnostics'
  `build.rs` turns tracking off, which only an incremental build uses.
- **`test/sandbox/run.ps1` tests the MSI** in a fresh Windows Sandbox, out
  of sight, as srtrelay-sync-frontend's does: through its pages and Done's
  checkbox, then a repair and a removal, with "Disable auditing" ticked,
  while 30rock runs. Its stand-in for vMix is a copy of `PING.EXE` named
  `vMix64.exe`, with vMix's uninstall entry, whose start and exit have to
  open and close 30rock through the tasks. 30rock has no pipe, so the test
  knows a copy runs by its quit event. With `-From`, an older MSI, it
  upgrades that one, and checks that the older refuses to install over the
  newer. Its help says how. The MSI it installs has to be named as the
  builder names it, since it reads the version from the name. It shares
  `host.ps1` on the host with `screenshots.ps1` (Screenshots, below) and
  `stop.ps1`, which stops what an interrupted run of either left, and
  `guest.ps1` in the sandbox with `shots.ps1`; `hidden-desktop.ps1` makes
  the desktop they run on.
- **`.github/workflows/build.yml` builds, signs and releases it,** as
  srtrelay-sync-frontend's does:
  - Building and signing are separate jobs, and only the signing jobs reach
    Azure Artifact Signing. They sign 30rock and the custom actions' DLL
    before the builder packages them (`--no-build`), then the MSI, and check
    every signature, the MSI's files' included.
  - A tag signs from the `release` environment, and a run started by hand
    from `testing`, with a test certificate that Windows doesn't trust.
    `regulad/homelab` manages both, their secrets, and the refs each admits,
    so `.github/settings.yml` declares no environment.
  - A tag is a release's date, without a `v`, and annotated: its message is
    the release's notes. Its run fails unless the tag is 30rock's version,
    and publishes a GitHub release with the MSI and winget's manifests. It
    also uploads the custom actions' DLL and PDB to Sentry, and makes the
    release there, in both projects, with its commits and a `deploy`
    (Sentry's term) to `production`.
  - The jobs that compile read `check.yml`'s caches, under one key
    (`shared-key`), and save none.

## Screenshots

- **`screenshots/` holds what `test/sandbox/screenshots.ps1` takes,** beside
  `replay-annotated.jpg`, which Parker made from a test in a custom game, as
  a JPEG under the 500 KB that `check-added-large-files` allows. `README.md`
  shows `replay-annotated.jpg` and `window-idle.png`, and pages elsewhere,
  such as a post on regulad.net, use the rest. A change to what they show
  takes them again. The script's help says what it does, step by step.
- **No script takes vMix's,** as Parker decided: `replay-annotated.jpg` is
  the one picture of vMix, so nothing here takes vMix's output as
  srtrelay-sync-frontend's `test/screenshots` does.
- **They come from a fresh Windows Sandbox,** as srtrelay-sync-frontend's
  installer pages do, out of sight as `run.ps1` runs: `installer-vmix.png`,
  `installer-done.png`, `window-idle.png` and `installer-maintenance.png`.
  `shots.ps1` installs the MSI through its pages beside `install.ps1`'s
  stand-in for vMix, saves 30rock's window as Done opens it, idle, on a
  profile with no match saved, then opens setup again for Repair. Each is
  copied from the sandbox's own screen, which the sandbox draws even while
  nothing shows its window, brought to the front and without keyboard cues
  (`Save-Window` in `guest.ps1`, ChronoTV's). Everything in the sandbox runs
  elevated, so Install shows no UAC shield.
- **The window's vMix line is green from a stand-in for vMix's API,** as
  Parker decided: a job that answers `/api` at `127.0.0.1:8088` with the
  version and edition `internal/vmix`'s test reads, 30.0.0.38 (4K)
  (`Start-FakeVMixApi` in `guest.ps1`). The keyboard's focus goes to
  Start/Restart, as in srtrelay-sync-frontend's `window-running.png`, since
  the match's field hides its example ID while it has the focus: walk sets
  its cue banner with `EM_SETCUEBANNER`'s `wParam` false.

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
- **`replay-text.ps1` tests how vMix's Replay takes what 30rock writes,**
  on vMix out of sight, in a session of its own whose cameras are vMix's
  Output 1 to 4: each case of `ReplaySetEventTextCameraByID` it tries, read
  back from `/ReplayEventsAPI/`, and the events' in and out points against
  this computer's clock. It reports any case that differs from what vMix
  30.0.0.38 did, which its help lists.
- **vMix's scripts are srtrelay-sync-frontend's, copied:** `start-vmix.ps1`,
  `stop-vmix.ps1`, `vmix-files.ps1`, `vmix.psm1` and `ui/`, each header
  saying what changed. Their desktop is `30rock-measure`, whose code is
  `test/sandbox/hidden-desktop.ps1`, and their backups of the files vMix
  rewrites in the user's profile are named `.30rock-backup`. They refuse to
  start while a backup of either project's is left, which means a run that
  was never stopped. A fix to either copy belongs in the other too.

## Layout

- **The root holds only what a tool reads from there:**
  `.pre-commit-config.yaml` and `git-conventional-commits.yaml`
  (pre-commit and its conventional-commits hook), `.gitattributes`,
  `.gitignore` and `.gitmodules` (git), `.wakatime-project` (WakaTime),
  `go.mod` and `go.sum` (Go), `Cargo.toml` and `Cargo.lock` (Cargo's
  workspace), `.cargo/config.toml` (Cargo's configuration), `rustfmt.toml`
  (rustfmt), `about.toml` (cargo-about's configuration, which the builder
  gives it), and `README.md`, `PRIVACY.md`, `LICENSE.md` and this file. A
  `go build` with `-o 30rock.exe` writes `30rock.exe` there, and Cargo
  writes `target/`, where the builder writes the MSI too, both of which git
  ignores.
- **`cmd/30rock/` and `internal/`** are the front end's code (above).
- **`installer/`** is the MSI's builder, and **`crates/`** its custom
  actions and their diagnostics (The installer, above).
- **`third_party/sentry-native`** is a submodule, which the diagnostics
  link, and which the hooks leave alone (`.pre-commit-config.yaml`).
- **`.github/`** holds `settings.yml`, which the Probot Settings app
  applies over `regulad/.github`'s, `dependabot.yml`, `workflows/check.yml`
  and `workflows/build.yml`.
- **`.vscode/ltex.dictionary.en-US.txt`** is the project's words, for LTeX+
  and Codebook; `.gitignore` keeps the rest of `.vscode/` out.
- **`test/measure/`** holds the measuring scripts (above), and
  **`test/sandbox/`** the installer's test (The installer, above) and the
  script that takes the screenshots.
- **`screenshots/`** holds `README.md`'s images and the others that pages
  elsewhere use (Screenshots, above).
