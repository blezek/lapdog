import { FirstVisitTip } from '../components/Guide'
import { useMemo, useState } from 'react'
import { Link, useLocation } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import {
  createColumnHelper,
  flexRender,
  getCoreRowModel,
  getSortedRowModel,
  useReactTable,
  type SortingState,
} from '@tanstack/react-table'

import { api, type Session } from '../api'
import { contextLabel, dayShort, num, position, sessionMode } from '../format'
import { useDuration } from '../duration'
import { positionChange, raceStats } from '../race'
import { filterParams, useFilter } from '../useFilter'
import { Filters } from '../components/Filters'
import { Card, Empty, ErrorNote, Loading, SortableHeader, Stat } from '../components/ui'

const LIMIT = 500
const col = createColumnHelper<Session>()

/** Races is the result-oriented view of race sessions only. */
export function Races() {
  const duration = useDuration()
  const { search } = useLocation()
  const { filter } = useFilter()
  const raceFilter = useMemo(() => ({ ...filter, sessionType: ['Race'] }), [filter])
  const [sorting, setSorting] = useState<SortingState>([{ id: 'startedAt', desc: true }])
  const query = useQuery({
    queryKey: ['races', raceFilter],
    queryFn: () => api.sessions({ ...raceFilter, limit: LIMIT }, true),
  })
  const rows = query.data?.items ?? []
  const total = query.data?.total ?? 0
  const eventSessions = query.data?.eventSessions
  const stats = useMemo(() => raceStats(rows), [rows])
  const scope = total > rows.length ? `latest ${num(rows.length)} races` : `${num(rows.length)} races`

  const columns = useMemo(() => {
    const filters = filterParams(new URLSearchParams(search))
    // Races always uses the race type, even if the shared URL contains another type.
    filters.delete('type')
    const destination = (id: number) => {
      const params = new URLSearchParams(filters)
      params.set('session', String(id))
      return { pathname: '/sessions', search: `?${params}` }
    }
    return [
      col.accessor('startedAt', { header: 'Date', cell: (c) => dayShort(c.getValue()) }),
      col.accessor(sessionMode, {
        id: 'mode',
        header: 'Mode',
        cell: (c) => {
          const mode = c.getValue()
          return mode
            ? <span className="session-mode">{mode}</span>
            : contextLabel(c.row.original.eventContext) || 'Unknown'
        },
      }),
      col.accessor('trackName', { header: 'Track', cell: (c) => c.getValue() ?? 'Unknown track' }),
      col.accessor('carName', { header: 'Car', cell: (c) => c.getValue() ?? 'Unknown car' }),
      col.accessor('drivingSeconds', {
        header: 'Driving', cell: (c) => duration.seconds(c.getValue()), meta: { num: true },
      }),
      col.accessor('lapsCompleted', { header: 'Laps', meta: { num: true } }),
      col.accessor('incidents', { header: 'Inc pts', meta: { num: true } }),
      col.accessor('startingPosition', {
        header: 'Start position', cell: (c) => position(c.getValue()), meta: { num: true },
      }),
      col.accessor('finishPosition', {
        header: 'Finish', cell: (c) => position(c.getValue()), meta: { num: true },
      }),
      col.accessor((race) => positionChange(race), {
        id: 'positionChange', header: 'Position change',
      }),
      col.display({
        id: 'sessionLinks',
        header: 'Sessions',
        cell: ({ row }) => {
          const { practiceId, qualifyingId } = eventSessions?.[row.original.id] ?? {}
          return (
            <div className="race-session-links">
              <Link to={destination(row.original.id)}>Race</Link>
              {practiceId != null && <Link to={destination(practiceId)}>Practice</Link>}
              {qualifyingId != null && <Link to={destination(qualifyingId)}>Qualifying</Link>}
            </div>
          )
        },
      }),
    ]
  }, [duration, eventSessions, search])

  const table = useReactTable({
    data: rows,
    columns,
    state: { sorting },
    onSortingChange: setSorting,
    getCoreRowModel: getCoreRowModel(),
    getSortedRowModel: getSortedRowModel(),
  })

  return (
    <>
      <div className="page-head"><h1>Races</h1></div>
      <p className="page-sub">
        Race results, time, incident points, and movement from the first observed position to the finish.
        Start position is the first player position observed after the race began; it may differ from the official grid.
      </p>
      {total > 0 && <FirstVisitTip path="/races" />}
      <Filters matched={query.data ? `${num(total)} races matched` : undefined} hide={['type']} />

      {query.isError ? <ErrorNote error={query.error} /> : query.isLoading ? <Loading /> : (
        <>
          <div className="grid kpis race-kpis">
            <Stat label="Races" value={num(total)} note="total matched" />
            <Stat label="Race time" value={duration.seconds(stats.drivingSeconds)} note={scope} />
            <Stat label="Wins" value={num(stats.wins)} note={`${num(stats.classified)} recorded finishes in ${scope}`} />
            <Stat label="Podiums" value={num(stats.podiums)} note={`${num(stats.classified)} recorded finishes in ${scope}`} />
            <Stat
              label="Average finish"
              value={stats.avgFinish == null ? '—' : `P${stats.avgFinish.toFixed(1)}`}
              note={`${num(stats.classified)} recorded finishes in ${scope}`}
            />
            <Stat
              label="Average positions gained"
              value={stats.avgPositionsGained == null ? '—' : stats.avgPositionsGained.toFixed(1)}
              note={`${num(stats.positionPairs)} with start and finish in ${scope}`}
            />
          </div>

          <Card title={`Race results — ${scope}`}>
            {rows.length === 0 ? <Empty>No races match this filter.</Empty> : (
              <div className="table-wrap">
                <table className="race-results">
                  <thead>
                    {table.getHeaderGroups().map((group) => (
                      <tr key={group.id}>
                        {group.headers.map((header) => {
                          const isNum = (header.column.columnDef.meta as { num?: boolean })?.num
                          const direction = header.column.getIsSorted()
                          const label = flexRender(header.column.columnDef.header, header.getContext())
                          if (!header.column.getCanSort()) return <th key={header.id}>{label}</th>
                          return (
                            <SortableHeader
                              key={header.id}
                              numeric={isNum}
                              direction={direction}
                              onSort={() => header.column.toggleSorting()}
                              label={label}
                            />
                          )
                        })}
                      </tr>
                    ))}
                  </thead>
                  <tbody>
                    {table.getRowModel().rows.map((row) => (
                      <tr key={row.original.id} data-session-mode={row.getValue<ReturnType<typeof sessionMode>>('mode') ?? undefined}>
                        {row.getVisibleCells().map((cell) => {
                          const isNum = (cell.column.columnDef.meta as { num?: boolean })?.num
                          return (
                            <td key={cell.id} data-column={cell.column.id} className={isNum ? 'num' : undefined}>
                              {flexRender(cell.column.columnDef.cell, cell.getContext())}
                            </td>
                          )
                        })}
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </Card>
        </>
      )}
    </>
  )
}
