import { SessionReviewed } from '../components/Guide'
import { conditions } from '../weather'
import { useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'

import { api, type Config, type Lap, type PositionEvent, type Session } from '../api'
import {
  causeLabel,
  contextLabel,
  dateTime,
  day,
  delta,
  label,
  lapTime,
  num,
  position,
  sessionMode,
  volume,
} from '../format'
import { useDuration } from '../duration'
import { useFilter } from '../useFilter'
import { FuelChart, LapReview, PositionChart, SessionComparison } from './SessionCharts'
import { Card, Empty, ErrorNote, Icon, Loading, Stat } from '../components/ui'
import { Filters } from '../components/Filters'

function sessionTitle(session: Session, mode: ReturnType<typeof sessionMode>): string {
  const context = mode === 'AI' || mode === 'Career Mode' ? '' : session.eventContext
  return label(session.sessionType, context)
}

/**
 * Sessions is the explorer: facets narrow the set, the middle column lists what
 * matched, and the right pane shows the selected session in full.
 */
export function Sessions() {
  const duration = useDuration()
  const { filter, state, toggleIn } = useFilter()
  const [selected, setSelected] = useState<number | null>(null)
  const [params, setParams] = useSearchParams()
  const linkedId = Number(params.get('session'))
  const linked = Number.isSafeInteger(linkedId) && linkedId > 0 ? linkedId : null

  const selectSession = (id: number) => {
    setSelected(id)
    if (linked != null && linked !== id) {
      const next = new URLSearchParams(params)
      next.delete('session')
      setParams(next)
    }
  }

  const list = useQuery({
    queryKey: ['sessions', filter],
    queryFn: () => api.sessions({ ...filter, limit: 500 }),
  })
  const facets = useQuery({ queryKey: ['facets'], queryFn: api.facets })

  const items = list.data?.items ?? []
  const total = list.data?.total ?? 0
  const selectedInList = selected != null && items.some((s) => s.id === selected)
  const current = linked ?? (selectedInList ? selected : (items[0]?.id ?? null))

  return (
    <>
      <div className="page-head">
        <h1>Sessions</h1>
      </div>
      <p className="page-sub">
        Narrow the set, then open a session to see its laps and position changes.
      </p>

      <Filters
        matched={list.data ? `${num(list.data.total)} sessions matched` : undefined}
      />
      {total > items.length && (
        <p className="page-sub">Showing the latest {num(items.length)} of {num(total)} matching sessions. Narrow the filters to find older sessions.</p>
      )}

      <div className="explorer">
        <aside>
          <div className="card">
            <div className="facet-group">
              <div className="facet-title">Session type</div>
              {(facets.data?.sessionTypes ?? []).map((t) => (
                <label key={t} className="facet-row">
                  <input
                    type="checkbox"
                    checked={state.sessionType?.includes(t) ?? false}
                    onChange={() => toggleIn('type', t)}
                  />
                  {t}
                </label>
              ))}
            </div>

            <div className="facet-group">
              <div className="facet-title">Context</div>
              {(facets.data?.eventContexts ?? []).map((c) => (
                <label key={c} className="facet-row">
                  <input
                    type="checkbox"
                    checked={state.eventContext?.includes(c) ?? false}
                    onChange={() => toggleIn('context', c)}
                  />
                  {contextLabel(c)}
                </label>
              ))}
            </div>

            <div className="facet-group">
              <div className="facet-title">Track</div>
              {(facets.data?.tracks ?? []).slice(0, 20).map((t) => (
                <button
                  key={t.id}
                  type="button"
                  className="facet-row"
                  style={{
                    background: 'none',
                    border: 0,
                    width: '100%',
                    font: 'inherit',
                    color: state.trackIds?.includes(t.id) ? 'var(--accent)' : undefined,
                  }}
                  onClick={() =>
                    toggleIn('track', String(t.id))
                  }
                >
                  {t.name}
                  <span className="facet-count">{t.sessions}</span>
                </button>
              ))}
            </div>
          </div>
        </aside>

        <div className="session-list">
          {list.isError ? (
            <ErrorNote error={list.error} />
          ) : list.isLoading ? (
            <Loading />
          ) : items.length === 0 ? (
            <Empty>Nothing matches this filter.</Empty>
          ) : (
            items.map((s) => {
              const mode = sessionMode(s)
              return (
                <button
                  key={s.id}
                  type="button"
                  className={`session-row${current === s.id ? ' active' : ''}`}
                  data-session-mode={mode ?? undefined}
                  onClick={() => selectSession(s.id)}
                >
                  <div className="when">
                    {/*
                      The year is included here, unlike the dense tables elsewhere. This
                      list spans whatever the filter covers — two years under "All time" —
                      so a bare "Aug 4" is ambiguous between several sessions that are a
                      year apart and look otherwise identical.
                    */}
                    <span>{day(s.startedAt)} · {sessionTitle(s, mode)}</span>
                    {mode && <span className="session-mode">{mode}</span>}
                  </div>
                  <div className="what">
                    {s.trackName ?? 'Unknown track'} · {duration.seconds(s.drivingSeconds)} driving
                    {s.lapsCompleted > 0 && ` · ${s.lapsCompleted} laps`}
                  </div>
                </button>
              )
            })
          )}
        </div>

        <div>
          {current != null ? <Detail id={current} />
            : list.isError ? null
            : list.isLoading ? <Loading />
            : <Empty>No session matches this filter.</Empty>}
        </div>
      </div>
    </>
  )
}

/* ------------------------------------------------------------------- detail */

function Detail({ id }: { id: number }) {
  const duration = useDuration()
  const settings = useQuery({ queryKey: ['settings'], queryFn: api.settings })
  const units = settings.data?.units ?? 'metric'
  const session = useQuery({ queryKey: ['session', id], queryFn: () => api.session(id) })
  const laps = useQuery({ queryKey: ['session-laps', id], queryFn: () => api.sessionLaps(id) })
  const events = useQuery({
    queryKey: ['session-positions', id],
    queryFn: () => api.sessionPositions(id),
    enabled: session.data?.sessionType === 'Race',
  })

  if (settings.isError) return <ErrorNote error={settings.error} />
  if (!settings.data) return <Loading />
  if (session.isLoading) return <Loading />
  if (session.isError) return <ErrorNote error={session.error} />
  if (!session.data) return null
  const s = session.data
  const mode = sessionMode(s)

  return (
    <>
      <SessionReviewed />
      <div className="card session-heading" data-session-mode={mode ?? undefined} style={{ marginBottom: 14 }}>
        <div style={{ display: 'flex', alignItems: 'baseline', gap: 10, flexWrap: 'wrap' }}>
          <strong style={{ fontSize: 15 }}>{sessionTitle(s, mode)}</strong>
          {mode && <span className="session-mode">{mode}</span>}
          <span style={{ color: 'var(--text-secondary)', fontSize: 13 }}>
            {s.trackName ?? 'Unknown track'}
            {s.trackConfig ? ` · ${s.trackConfig}` : ''} · {s.carName ?? 'Unknown car'}
          </span>
        </div>
        <div style={{ color: 'var(--text-muted)', fontSize: 12, marginTop: 3 }}>
          {dateTime(s.startedAt)}
        </div>
        {s.weather && (
          <div style={{ marginTop: 8, fontSize: 13, lineHeight: 1.6 }}>
            <strong>Session weather</strong> · {conditions(s.weather, units === 'imperial', true)}
          </div>
        )}
      </div>

      {s.sessionType === 'Spectator' && (
        <p className="page-sub">Watching adds connected time only. Driving here is ghost driving, not race participation. Lap times appear only when reported by the simulator.</p>
      )}

      {/* The three counters, side by side, because the difference between them is
          the point: connected includes the garage, in-car includes the pit box. */}
      <div className="grid kpis" style={{ gridTemplateColumns: 'repeat(3, 1fr)' }}>
        <Stat label="Connected" value={duration.seconds(s.connectedSeconds)} />
        <Stat label="In car" value={duration.seconds(s.inCarSeconds)} />
        <Stat label="Driving" value={duration.seconds(s.drivingSeconds)} />
      </div>

      <div className="grid" style={{ marginTop: 14 }}>
        <div className="card">
          <div className="card-head">
            <span className="card-title">Result</span>
          </div>
          <ResultRows session={s} />
        </div>

        <Card
          title="Lap times and incident points"
          table={laps.data ? <LapTable laps={laps.data} bestLap={s.bestLapTimeS} units={units} /> : undefined}
        >
          {laps.isError && !laps.data ? (
            <ErrorNote error={laps.error} />
          ) : laps.data ? (
            <LapReview laps={laps.data} incidents={s.incidents} />
          ) : (
            <Loading />
          )}
        </Card>

        {laps.data && (
          <Card title="Fuel use by lap" table={<LapTable laps={laps.data} bestLap={s.bestLapTimeS} units={units} />}>
            <FuelChart laps={laps.data} units={units} />
          </Card>
        )}

        {s.sessionType === 'Race' && (
          <Card title="Position changes" table={events.data ? <EventTable events={events.data} /> : undefined}>
            <PositionChart laps={laps.data} events={events.data} />
            {events.isError ? (
              <ErrorNote error={events.error} />
            ) : events.isLoading ? (
              <Loading />
            ) : (events.data?.length ?? 0) === 0 ? (
              <Empty>No position changes recorded.</Empty>
            ) : (
              <EventList events={events.data!} />
            )}
          </Card>
        )}
        <SessionComparison session={s} laps={laps.data} />
      </div>
    </>
  )
}

function ResultRows({ session: s }: { session: Session }) {
  const rows: [string, string][] = [
    ['Laps completed', num(s.lapsCompleted)],
    ['Best lap', lapTime(s.bestLapTimeS)],
    ['Incident points', `${num(s.incidents)} (${s.incidentSource === 'live' ? 'live' : 'from results'})`],
  ]
  if (s.qualifyPosition != null) {
    rows.push(['Qualified', `${position(s.qualifyPosition)}${
      s.qualifyBestTimeS ? ` · ${lapTime(s.qualifyBestTimeS)}` : ''
    }`])
  }
  if (s.startingPosition != null) rows.push(['First observed position', position(s.startingPosition)])
  if (s.finishPosition != null) {
    rows.push(['Finished', `${position(s.finishPosition)}${
      s.fieldSize ? ` of ${s.fieldSize}` : ''
    }`])
  }
  if (s.aiOpponentCount > 0) {
    rows.push([
      'AI opponents',
      `${s.aiOpponentCount}${s.aiDetection === 'heuristic' ? ' (inferred)' : ''}`,
    ])
  }

  return (
    <div className="table-wrap">
      <table>
        <tbody>
          {rows.map(([k, v]) => (
            <tr key={k}>
              <td style={{ color: 'var(--text-muted)' }}>{k}</td>
              <td className="num" style={{ color: 'var(--text-primary)' }}>
                {v}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

function LapTable({ laps, bestLap, units }: { laps: Lap[]; bestLap: number | null; units: Config['units'] }) {
  return (
    <div className="table-wrap">
      <table>
        <thead>
          <tr>
            <th className="no-sort num">Lap</th>
            <th className="no-sort num">Time</th>
            <th className="no-sort num">Δ best</th>
            <th className="no-sort num">Fuel ({units === 'imperial' ? 'gal' : 'L'})</th>
            <th className="no-sort num">Inc pts</th>
            <th className="no-sort num">Pos</th>
            <th className="no-sort">Pit</th>
            <th className="no-sort">Weather at finish</th>
          </tr>
        </thead>
        <tbody>
          {laps.map((l) => (
            <tr key={l.id}>
              <td className="num">{l.lapNumber}</td>
              <td
                className="num"
                style={{
                  color:
                    bestLap != null && l.lapTimeS === bestLap
                      ? 'var(--text-primary)'
                      : undefined,
                  fontWeight: bestLap != null && l.lapTimeS === bestLap ? 600 : undefined,
                }}
              >
                {lapTime(l.lapTimeS)}
              </td>
              <td className="num">{delta(l.deltaToBestS)}</td>
              <td className="num">{l.fuelUsedL != null ? volume(l.fuelUsedL, units, 2, false) : '—'}</td>
              <td className="num">{l.incidentsOnLap || '—'}</td>
              <td className="num">{position(l.position)}</td>
              <td>{l.isPitLap ? 'yes' : ''}</td>
              <td style={{ whiteSpace: 'normal', minWidth: 200 }}>{conditions(l.weather, units === 'imperial')}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

/**
 * EventList shows position changes with the cause spelled out.
 *
 * The cause is what separates a real overtake from someone else pitting, so it is
 * always shown in words rather than implied by a colour.
 */
function EventList({ events }: { events: PositionEvent[] }) {
  const onTrack = events.filter((e) => e.cause === 'OnTrack')
  const made = onTrack.filter((e) => e.toPosition < e.fromPosition).length
  const lost = onTrack.filter((e) => e.toPosition > e.fromPosition).length
  const otherChanges = events.length - onTrack.length

  return (
    <>
      <div className="grid kpis" style={{ gridTemplateColumns: 'repeat(3, 1fr)', marginBottom: 10 }}>
        <Stat label="Passes made" value={String(made)} />
        <Stat label="Times passed" value={String(lost)} />
        <Stat label="Other/unknown changes" value={String(otherChanges)} note="not counted as on-track passes" />
      </div>
      <EventTable events={events} />
    </>
  )
}

function EventTable({ events }: { events: PositionEvent[] }) {
  return (
    <div className="table-wrap">
      <table>
        <thead>
          <tr>
            <th className="no-sort num">Lap</th>
            <th className="no-sort">Change</th>
            <th className="no-sort">Cause</th>
            <th className="no-sort">Opponent</th>
          </tr>
        </thead>
        <tbody>
          {events.map((e) => {
            const gained = e.toPosition < e.fromPosition
            return (
              <tr key={e.id}>
                <td className="num">{e.lapNumber}</td>
                <td>
                  <Icon
                    name={gained ? 'chart-line' : 'chart-line'}
                    className="legend-swatch"
                  />
                  P{e.fromPosition} → P{e.toPosition}
                </td>
                <td>{causeLabel(e.cause)}</td>
                <td>{e.opponentName ?? '—'}</td>
              </tr>
            )
          })}
        </tbody>
      </table>
    </div>
  )
}
