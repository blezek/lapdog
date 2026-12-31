# LapDog help

LapDog runs in the Windows notification area and records iRacing sessions in a
local database. Choose **Open LapDog** from the tray menu to open the interface
at `http://127.0.0.1:47047`. See the [README](README.md#install) for installation
and portable downloads.

## Try LapDog before driving

Open **Help** and choose **Explore sample data** to browse fictional sessions,
or **Start tour** for a guided walkthrough. You can filter the sample history
and open individual races and laps. **End tour** leaves the sample open.
**Exit sample** returns to your own dashboard.

The sample runs in memory. It cannot upload or export sessions. Recording
and automatic sync of your own sessions continue as usual. The first-run
checklist can be dismissed and reopened from **Help**.

## Check whether recording is working

Open **Live** after joining iRacing. **Connected** time reflects the active
session, **In car** time includes the pit box, and **Driving** time counts
movement under live control. Replay adds no driving time. If telemetry becomes
stale, instantaneous values such as speed clear while accumulated time remains
visible.

If the page says **Can’t reach the LapDog service**, check that LapDog is
running in the Windows tray. The page retries automatically. Use **Retry now**
to try immediately. If the service is reachable but iRacing is disconnected,
join a session and check the Live page again.

A visit can be missing from history if it was shorter than **Minimum session
length** in Settings, or if recording was paused. Watching as a spectator
adds connected time. Ghost driving can add its own driving time when iRacing
reports usable local telemetry. Those visits have a separate Spectator label.

## Find and review a session

- Use the shared filters to narrow the date, session type, context, car, or
  track. Save and recall a filter with **View**. **Exclude AI** hides standalone
  AI and Career Mode. To see only career sessions, choose **Career Mode**
  under context.
- In **Races**, use the **Mode** column to sort Live, AI, or Career Mode races.
  The **Sessions** column opens the race, practice, or qualifying record when
  the corresponding session was recorded.
- In **Sessions**, hover over **Lap times and incident points** to inspect the
  same lap in both plots. The overall median uses all timed laps. The rolling
  median uses clean, timed, non-pit laps. The incident total for the session can
  differ from the points assigned to individual recorded laps.
- Scroll down to review fuel usage, race position changes, or recent sessions
  for the same car, track layout, and session type. Use **Table** on a chart
  card to see its values.

## Read the Dashboard incident figures

**Incident points / hour** defaults to **Races only**. It divides race incident
points by race driving time. Choose **All session types** to include all
sessions allowed by the current filters. LapDog remembers the choice in your
browser.

**Incident points by event** shows practice, qualifying, and race totals for up
to 40 recent human races. A zero means a recorded session had zero incident
points. A gap means LapDog has no matching practice or qualifying record.

## Change settings and find your files

- Use **Elapsed time display** to switch between the default duration format
  and clock time. Clock time can show seconds or round to the nearest minute.
- Find the database, capture folder, and log paths in **Settings**, or open
  the directory from **Open data folder** in the tray. Captures can include
  other drivers’ names and identifiers. Keep them private.
- **Re-index saved captures** replaces stored session, lap, and position
  history with records reconstructed from retained captures. Back up the
  database first if you need to preserve sessions whose captures are missing.
- When an update appears, choose **Upgrade now**, **Ask me later**, or
  **Skip this version**. If a session is recording, LapDog can queue the upgrade
  until the recording ends.

For startup diagnostics or CLI commands, see the
[development guide](DEVELOPMENT.md#command-line-diagnostics).
