# LapDog

<p align="center">
  <img src="web/src/assets/lapdog-icon.png" alt="LapDog logo" width="160">
</p>

<p align="center">
  <a href="https://github.com/blezek/lapdog/actions/workflows/ci.yml"><img src="https://github.com/blezek/lapdog/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI status"></a>
  <a href="https://github.com/blezek/lapdog/releases/latest"><img src="https://img.shields.io/github/v/release/blezek/lapdog?display_name=tag" alt="Latest release"></a>
  <a href="https://github.com/blezek/lapdog/releases"><img src="https://img.shields.io/github/downloads/blezek/lapdog/total" alt="Release downloads"></a>
  <a href="go.mod"><img src="https://img.shields.io/badge/Go-1.26.5-00ADD8?logo=go&amp;logoColor=white" alt="Go 1.26.5"></a>
  <img src="https://img.shields.io/badge/platform-Windows-0078D4?logo=windows" alt="Windows">
</p>

LapDog records how much time you actually spend in iRacing and what you spend
it on. It runs in the Windows system tray, reads iRacing telemetry once a
second, and keeps the result in a local database. Open the local web interface
to review driving time, laps, race results, incidents, position changes, and
rating history.

LapDog distinguishes public practice, race practice, qualifying, racing, time
trials, offline testing, hosted sessions, leagues, AI sessions, and Career Mode
practice, qualifying, races, and spectator visits. Replay playback never adds
driving time. See the [LapDog help guide](HELP.md) for common tasks and troubleshooting.

## Install

Download the latest `lapdog-<version>-setup.exe` from
[GitHub Releases](https://github.com/blezek/lapdog/releases/latest) and run it.
The installer is per-user and does not require administrator access. It can add
Start menu and desktop shortcuts and, by default, starts LapDog when you sign in
to Windows.

The installer stops a running copy of LapDog before an upgrade. If it cannot
stop the process, quit LapDog from its tray menu and choose **Retry**.

The release also includes `lapdog-<version>-portable.zip`. Extract it and run
`lapdog.exe` if you prefer not to install the application. The portable archive
also contains `lapdogctl.exe`, a console diagnostics tool.

Windows may show a SmartScreen warning because current releases are unsigned.
`SHA256SUMS` is published beside every release so downloads can be checked for
integrity.

## Start recording

1. Start LapDog before or after starting iRacing.
2. Look for the helmeted-dog icon in the Windows notification area.
3. Choose **Open LapDog** from the tray menu, or visit
   [http://127.0.0.1:47047](http://127.0.0.1:47047).
4. Join a session. The tray and the **Live** screen show when telemetry is being
   read and whether time is accumulating.

LapDog records automatically. There is no start/stop button for individual
sessions. Use **Pause recording** in the tray menu when you intentionally do not
want telemetry saved.

Three time counters describe each session:

- **Connected** — iRacing was publishing a session.
- **In car** — your driver was in the car rather than in the garage or menus.
- **Driving** — the car was actually moving under live control; pit-box time
  and replay playback are excluded.

**Settings → Elapsed time display** can show these and other elapsed-time totals
as clock time, labeling displayed day counts with `d`. For example, 65
seconds reads `01:05`, one hour reads `01:00:00`, and one day reads
`1d 00:00:00`. Seconds can be hidden; the remaining minutes round to the nearest
minute. The current display remains the default. Lap times, clock timestamps,
and exported values keep their existing formats.

Sessions shorter than the configured minimum are discarded. The default is 30
seconds and can be changed in **Settings**.

## The interface

Historical screens share one filter. Changing the date, session type, context,
track, car, or AI inclusion on one screen carries that selection to the other
historical screens. More than one car or track can be selected. Use the
**View** menu to save the current filter, reload a saved view, rename it, or
delete it.

Choose **Career Mode** in the context filter to see career sessions.
**Exclude AI** hides both standalone AI and Career Mode sessions. To recover
Career Mode classifications from older captures, run
`lapdogctl reclassify <lapdog.db> <captures-dir>` with LapDog closed.

### Live

The Live page shows whether LapDog is reading iRacing and which counters are
accumulating. If the browser loses the local service, a banner shows the last
successful contact and offers **Retry now** while it retries automatically.
Recorded totals stay visible and stale live readings clear.

### Dashboard

The overview combines driving time, utilisation, laps, incidents, passes, car
and track pairings, rating history, consistency, and race performance.
**Incident points / hour** defaults to races. Choose **All session types** to
include the other matching sessions. The recent human race charts show first
observed position and finish, plus practice, qualifying, and race incident
totals where those sessions were recorded. Use **Table** to see exact values.

![LapDog dashboard using generated replay data](docs/images/dashboard.png)

![Recent race positions and incident points by event using generated replay data](docs/images/dashboard-incidents.png)

### Top 10

The Top 10 screen ranks cars and tracks separately by completed laps, clean
laps, and distance driven. Each ranking is split by session category and can
be switched from its chart to an exact table. The shared historical filter
applies to all six rankings, and distance is shown in kilometres or miles
according to the unit selected in **Settings**.

### Races

Races are separated from the broader session list. Headline cards summarize
race time, wins, podiums, average finish, and positions gained. The sortable
table shows duration, laps, incident points, first observed position, and
finish. The sortable **Mode** column identifies Live (blue), AI (orange), and
Career Mode (violet). The **Sessions** column links to the race and any
recorded practice or qualifying session from the same event.

![LapDog race results using generated replay data](docs/images/races.png)

### Sessions

Select a session to review its time counters, result, and recorded laps. The
lap chart pairs lap times with incident points and marks the best lap, the
median across timed laps, and a rolling clean-lap median. Review fuel use by
lap, position changes for races, and recent comparable sessions for the same
car, track layout, and session type. Mode colors match the Races table.

![LapDog session review using generated replay data](docs/images/sessions.png)

### Laps

The lap table compares every recorded lap across sessions. Sort by date,
category, track, car, lap time, delta to the session best, fuel, incidents, or
position. **Clean laps only** hides pit and incident laps, and the shared filter
can narrow the comparison before sorting.

![LapDog lap table using generated replay data](docs/images/laps.png)

### Every screen

| Screen | What it shows |
|---|---|
| **Live** | Current connection, in-car and driving state; lap timing, speed, gear, fuel, incidents, and the time accumulated in the active session. When telemetry is absent or stale, it explains why it is not recording. |
| **Dashboard** | Totals and trends for the selected filter, including time distribution, car/track combinations, ratings, consistency, incidents, and race performance. |
| **Cars** | Time, laps, clean-lap consistency, incident rate, race results, pace trends, and track comparisons for one or more cars. |
| **Tracks** | The same analysis organized by track, with car comparisons and pace history for the selected circuit. |
| **Sessions** | A filterable session explorer. Review lap pace, incidents, fuel use, race positions, and comparable sessions. |
| **Races** | Race summaries, a sortable results table, and links to recorded event sessions. |
| **Laps** | A sortable, paged table of completed laps with lap time, delta, fuel, incidents, and position. |
| **Top 10** | Filtered car and track rankings for completed laps, clean laps, and distance driven, split by session category. |
| **Export** | CSV or JSON downloads of the currently filtered sessions, laps, or position changes. Empty values remain empty rather than being changed to zero. |
| **Settings** | Recording frequency, minimum session length, capture retention, units, elapsed-time display, theme, startup behavior, update checks, diagnostics, data paths, and collector status. |

## Tray menu

The tray icon includes a small status badge and the menu states the same status
in words:

- **Connected** — LapDog is reading iRacing.
- **Not connected** — no active simulator connection.
- **Paused** — telemetry is available, but recording is intentionally paused.

The menu opens the interface, pauses or resumes recording, opens the data
folder, shows available updates, and quits LapDog. During a session its tooltip
also shows the session, track, driving time, and completed laps.

## Settings and stored data

Settings save immediately unless the interface says a restart is required.
Choose metric or imperial units, light/dark/system theme, telemetry poll
interval, minimum session length, capture retention, interface port, and
whether LapDog starts with Windows.

All LapDog data stays on the local machine. The interface binds only to `127.0.0.1`,
so it is not reachable from another computer. Files are stored in:

```text
%LOCALAPPDATA%\lapdog
```

The folder contains `lapdog.db`, `config.json`, `lapdog.log`, saved telemetry
captures, and updater state. Captures can include your customer identifier and
the names and identifiers of other drivers in sessions you joined. Treat them
as private data. **Open data folder** in the tray menu opens the location.

Uninstalling preserves racing history by default. Select **Delete my racing
history** in the uninstaller only when you intend to remove the database,
settings, logs, and capture files permanently.

**Re-index saved captures** in Settings is a destructive debugging tool. It
deletes all stored sessions, laps, and position events, then rebuilds them from
captures that are still retained. History without a retained capture cannot be
recovered.

### Incremental desktop sync

The first sync after upgrading sends completed summaries in batches of up to
500 to establish per-session checkpoints. Later checks send only new or
changed summaries, including corrections and weather recovered by reindexing.
Each accepted batch is checkpointed for that server origin and driver. If a
later batch fails, the next check resumes with outstanding changes.

**Disconnect** removes the saved connection even if the server is offline.
If the server does not confirm revocation, the old credential may still
work there. You can immediately choose another server under **Server origin**.

The server identifies each driver's history with a generation ID. After an
unban or a fresh server database, disconnect and reconnect with Garage 61.
The next automatic sync or **Sync now** resends all completed summaries
still on this desktop. Reconnecting to the same history keeps checkpoints.
The first generation received after an upgrade can cause a one-time full sync.

An older backup can retain the same generation. After restoring one, choose
**Sync → Force full sync**. Deleting a local session does not remove its server copy.

### Session and lap weather

The session heading shows the predominant sky and track conditions and
average readings from non-replay samples. Temperature ranges show the
minimum and maximum. Wind direction uses a circular average. Rain intensity,
track wetness and permission to use rain tires are separate observations.
Lap tables show the reading at the finish-line crossing. Missing readings
stay unknown, including the SDK's unknown track wetness code.

Re-indexing recovers weather from retained captures that contain the
telemetry. Back up the database first. A rebuild retains matching session
UUIDs for sync. With sync enabled, session weather and weather for the
fastest clean lap travel with the existing summary. Update LapDog Server
first because older servers reject unknown fields in uploads.

## Updates

Release builds check the stable GitHub Releases channel after startup and then
every 24 hours. An available update appears in the sidebar and tray. Installing
always requires consent: choose **Upgrade now**, **Ask me later**, or **Skip this
version**. While downloading, LapDog reports transferred bytes and percentage
when GitHub supplies the archive size, then reports verification separately. It
waits for an active recording or re-index to finish before replacing the
executable and restarting.

The updater changes `lapdog.exe` only. Portable users can instead download and
extract the new portable archive manually.

## Current limitations

- Recorded on-track captures replay with completed laps, driving time, race
  results, and position events. Continued Windows checks are still valuable as
  iRacing telemetry and session formats change.
- Real online sessions have produced rating observations. Offline placeholder
  ratings remain intentionally ignored.
- The automatic updater's full executable replacement and rollback path still
  needs its documented Windows fake-release exercise.
- Release executables are not Authenticode-signed.

## Development

Building, testing, architecture, capture replay, packaging, and release
instructions are in [DEVELOPMENT.md](DEVELOPMENT.md).

### Windows startup diagnostics

For a startup failure, build the dedicated diagnostic executable on the Mac and
copy `dist/lapdog-debug.exe` to Windows:

```bash
make build-windows-diagnostic
```

Then launch it directly from Command Prompt:

```bat
lapdog-debug.exe --debug
```

This build uses the Windows console subsystem, so Command Prompt waits for it and
panic output remains visible. It retains Go symbols and disables automatic
updates. Use the tray's Quit command or Ctrl+C to stop it.

The regular GUI-subsystem executable also supports console diagnostics:

```bat
start "" /wait lapdog.exe --console --debug
```

`--console` attaches to the launching console, or opens one when launched without
an existing console. `start /wait` keeps Command Prompt waiting for the GUI
executable to finish. `--debug` enables detailed logging for this run without
changing saved settings. Structured logs go to
`%LOCALAPPDATA%\lapdog\lapdog.log`, including ordinary startup errors after the
log opens. Unhandled panics and runtime fatal errors also append to
`%LOCALAPPDATA%\lapdog\lapdog-crash.log`. Errors before the logs open print to
the attached console. These flags require a build containing the console
diagnostics change; older releases do not implement them.

### Spectating and ghost driving

When the local driver's session data explicitly reports `IsSpectator`, LapDog
records the visit as **Spectating / ghost driving**, outside competitive race
counts and results. Watching adds connected time only; entering Test Drive can
add in-car and driving time when the local telemetry supports it. Replay time
remains excluded. Lap times are recorded only from reported local lap telemetry
while in the ghost car. Spectator and competitor visits to the same online event
have separate records, including after reconnects.

These paths have synthetic regression coverage; real spectator/ghost telemetry
still needs the Windows capture procedure in `ToDo.md`. Older recordings are not
automatically rewritten. The existing reclassification command can relabel rows
whose saved provenance identifies a spectator, but cannot recover time or laps
that were incorrectly attributed before this change.
