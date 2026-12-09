import { useMemo } from "react"
import { useQueries, useQuery, type UseQueryResult } from "@tanstack/react-query"

import { api, type Config, type Lap, type PositionEvent, type Session } from "../api"
import { causeLabel, dateTime, dayShort, delta, lapTime, num, volume } from "../format"
import { Chart, axisStyle, baseGrid, tooltipStyle, valueAxisStyle } from "../components/Chart"
import { Card, Empty, ErrorNote, Legend, Loading } from "../components/ui"
import { seriesColour, useTheme, type Theme } from "../theme"

function percentile(sorted: number[], fraction: number): number | null {
  if (!sorted.length) return null
  const index = (sorted.length - 1) * fraction
  const lower = Math.floor(index)
  const upper = Math.ceil(index)
  const start = sorted[lower]!
  return start + (sorted[upper]! - start) * (index - lower)
}

function timedLap(lap: Lap): number | null {
  return lap.lapTimeS != null && lap.lapTimeS > 0 ? lap.lapTimeS : null
}

function cleanLapTime(lap: Lap): number | null {
  return !lap.isPitLap && lap.incidentsOnLap === 0 ? timedLap(lap) : null
}

function cleanTimes(laps: Lap[]): number[] {
  return laps.map(cleanLapTime).filter((time) => time != null).sort((a, b) => a - b)
}

function lapAxis(theme: Theme, formatter = (lap: number) => String(lap)) {
  return {
    type: "value",
    min: "dataMin",
    max: "dataMax",
    minInterval: 1,
    ...axisStyle(theme.textMuted, theme.baseline),
    axisLabel: { color: theme.textMuted, fontSize: 11, formatter },
  }
}

export function LapReview({ laps, incidents }: { laps: Lap[]; incidents: number }) {
  const theme = useTheme()
  const clean = useMemo(() => cleanTimes(laps), [laps])
  const times = useMemo(() => laps.map(timedLap).filter((time) => time != null).sort((a, b) => a - b), [laps])
  const best = times[0]
  const median = percentile(times, 0.5)
  const timed = times.length > 0
  const recordedPoints = laps.reduce((sum, lap) => sum + lap.incidentsOnLap, 0)

  const option = useMemo(() => {
    const window: number[] = []
    const rolling = laps.map((lap) => {
      const time = cleanLapTime(lap)
      if (time != null) {
        window.push(time)
        if (window.length > 5) window.shift()
      }
      return window.length >= 3 ? percentile([...window].sort((a, b) => a - b), 0.5) : null
    })
    const byNumber = new Map(laps.map((lap) => [lap.lapNumber, lap]))
    const grid = { ...baseGrid, left: 58, right: 18, containLabel: false }
    const axis = (gridIndex: number) => ({
      type: "category",
      gridIndex,
      data: laps.map((lap) => lap.lapNumber),
      ...axisStyle(theme.textMuted, theme.baseline),
    })

    return {
      grid: timed ? [{ ...grid, top: 16, height: "56%" }, { ...grid, top: "67%", bottom: 26 }] : { ...grid, top: 12, bottom: 26 },
      axisPointer: { link: [{ xAxisIndex: "all" }] },
      tooltip: {
        trigger: "axis",
        ...tooltipStyle(theme.surface, theme.textPrimary, theme.line),
        formatter: (params: { axisValue: number | string }[]) => {
          const lap = byNumber.get(Number(params[0]?.axisValue))
          if (!lap) return ""
          return [
            `Lap ${lap.lapNumber}`,
            timedLap(lap) != null ? lapTime(lap.lapTimeS) : "",
            lap.deltaToBestS != null ? `Δ best ${delta(lap.deltaToBestS)}` : "",
            lap.isPitLap ? "Pit lap" : "",
            `${num(lap.incidentsOnLap)} recorded incident points`,
          ].filter(Boolean).join("<br/>")
        },
      },
      xAxis: timed ? [{ ...axis(0), axisLabel: { show: false } }, axis(1)] : axis(0),
      yAxis: [
        ...(timed ? [{
          type: "value",
          scale: true,
          ...valueAxisStyle(theme.textMuted, theme.line),
          axisLabel: { color: theme.textMuted, formatter: lapTime },
        }] : []),
        {
          type: "value",
          gridIndex: Number(timed),
          minInterval: 1,
          min: 0,
          max: ({ max }: { max: number }) => Math.max(1, max),
          splitNumber: 2,
          ...valueAxisStyle(theme.textMuted, theme.line),
        },
      ],
      series: [
        ...(timed ? [{
          name: "Lap time",
          type: "line",
          lineStyle: { color: theme.accent, width: 2 },
          markLine: best == null ? undefined : {
            silent: true,
            symbol: "none",
            data: [
              {
                yAxis: best,
                label: {
                  formatter: `${best === median ? "Best and median" : "Best"} ${lapTime(best)}`,
                  position: best === median ? "insideEndTop" : "insideEndBottom",
                },
              },
              ...(median == null || median === best ? [] : [{
                yAxis: median,
                label: { formatter: `Median ${lapTime(median)}`, position: "insideEndTop" },
                lineStyle: { color: theme.textSecondary, type: "dotted", width: 2 },
              }]),
            ],
            lineStyle: { color: theme.deEmphasis, type: "dashed" },
            label: { color: theme.textMuted, fontSize: 10 },
          },
          data: laps.map((lap) => ({
            value: timedLap(lap),
            itemStyle: { color: lap.isPitLap ? theme.deEmphasis : theme.accent },
          })),
        }, {
          name: "Rolling clean-lap median",
          type: "line",
          symbol: "none",
          lineStyle: { color: seriesColour(theme, 1), type: "dashed", width: 2 },
          data: rolling,
        }] : []),
        {
          name: "Incident points",
          type: "bar",
          xAxisIndex: Number(timed),
          yAxisIndex: Number(timed),
          itemStyle: { color: seriesColour(theme, 2) },
          data: laps.map((lap) => lap.incidentsOnLap),
        },
      ],
    }
  }, [best, laps, median, theme, timed])

  return (
    <>
      {laps.length > 0 ? (
        <>
          <Chart className={timed ? "chart tall" : "chart"} option={option} ariaLabel="Lap times and recorded incident points by lap" />
          <Legend items={[
            ...(timed ? [{ label: "Lap time", colour: theme.accent }, { label: "Pit lap", colour: theme.deEmphasis }] : []),
            ...(clean.length >= 3 ? [{ label: "Rolling clean-lap median (up to 5 laps)", colour: seriesColour(theme, 1) }] : []),
            { label: "Incident points", colour: seriesColour(theme, 2) },
          ]} />
        </>
      ) : <Empty>No recorded laps to plot.</Empty>}
      {median != null && <p className="chart-explain">Overall median {lapTime(median)} · All timed laps</p>}
      {clean.length > 0 && (
        <p className="chart-explain">
          Clean-lap median {lapTime(percentile(clean, 0.5))}
          {clean.length > 1 && ` · Middle 50% ${lapTime(percentile(clean, 0.25))} to ${lapTime(percentile(clean, 0.75))}`}
          {` · ${num(clean.length)} clean timed ${clean.length === 1 ? "lap" : "laps"}`}
        </p>
      )}
      <p className="chart-explain">{num(recordedPoints)} points on recorded laps · {num(incidents)} points in session total</p>
    </>
  )
}

export function FuelChart({ laps, units }: { laps: Lap[]; units: Config["units"] }) {
  const theme = useTheme()
  const unit = units === "imperial" ? "gal" : "L"
  const median = useMemo(() => {
    const usage = laps
      .filter((lap) => !lap.isPitLap)
      .map((lap) => lap.fuelUsedL)
      .filter((litres) => litres != null)
      .sort((a, b) => a - b)
    return percentile(usage, 0.5)
  }, [laps])

  // Keep the option stable when polling updates another part of the session.
  const option = useMemo(() => ({
    grid: { ...baseGrid, bottom: 24 },
    tooltip: {
      trigger: "axis",
      ...tooltipStyle(theme.surface, theme.textPrimary, theme.line),
      formatter: (params: { dataIndex: number }[]) => {
        const lap = laps[params[0]?.dataIndex ?? -1]
        if (!lap) return ""
        const usage = lap.fuelUsedL == null ? "Fuel use unavailable" : volume(lap.fuelUsedL, units)
        return `Lap ${lap.lapNumber}<br/>${usage}${lap.isPitLap ? "<br/>Pit lap" : ""}`
      },
    },
    xAxis: { type: "category", name: "Lap", nameLocation: "middle", nameGap: 22, data: laps.map((lap) => lap.lapNumber), ...axisStyle(theme.textMuted, theme.baseline) },
    yAxis: {
      type: "value",
      ...valueAxisStyle(theme.textMuted, theme.line),
      axisLabel: { color: theme.textMuted, formatter: (litres: number) => volume(litres, units, 1) },
    },
    series: [{
      id: "fuel-used",
      type: "bar",
      data: laps.map((lap) => ({
        value: lap.fuelUsedL,
        itemStyle: { color: lap.isPitLap ? theme.deEmphasis : theme.accent },
      })),
    }],
  }), [laps, theme, units])

  if (!laps.some((lap) => lap.fuelUsedL != null)) return <Empty>No recorded fuel use for these laps.</Empty>
  return (
    <>
      <Chart option={option} ariaLabel={`Fuel use by lap in ${unit}`} />
      <Legend items={[{ label: "Fuel used", colour: theme.accent }, { label: "Pit lap", colour: theme.deEmphasis }]} />
      {median != null && <p className="chart-explain">Median non-pit lap {volume(median, units)}</p>}
    </>
  )
}

export function PositionChart({ laps, events }: { laps?: Lap[]; events?: PositionEvent[] }) {
  const theme = useTheme()
  const chart = useMemo(() => {
    const observed = (laps ?? []).flatMap((lap, index) => {
      const previous = laps?.[index - 1]
      const position = lap.position != null && lap.position > 0 ? lap.position : null
      const point = [lap.lapNumber, position]
      return previous && lap.lapNumber > previous.lapNumber + 1
        ? [[previous.lapNumber + 1, null], point]
        : [point]
    })
    const changes = (events ?? []).filter((event) => event.lapNumber > 0 && event.toPosition > 0)
    if (!observed.some(([, position]) => position != null) && !changes.length) return null

    const kinds = [
      { name: "Pass made", shape: "triangle", rotation: 0, colour: seriesColour(theme, 1), events: changes.filter((event) => event.cause === "OnTrack" && event.toPosition < event.fromPosition) },
      { name: "Passed", shape: "triangle", rotation: 180, colour: seriesColour(theme, 2), events: changes.filter((event) => event.cause === "OnTrack" && event.toPosition > event.fromPosition) },
      { name: "Opponent pitted", shape: "diamond", rotation: 0, colour: seriesColour(theme, 3), events: changes.filter((event) => event.cause === "OpponentPit") },
      { name: "Other change", shape: "rect", rotation: 0, colour: theme.deEmphasis, events: changes.filter((event) => event.cause === "OpponentOffWorld" || event.cause === "Unknown") },
    ].filter((kind) => kind.events.length > 0)
    const option = {
      grid: { ...baseGrid, bottom: 24 },
      tooltip: { trigger: "item", ...tooltipStyle(theme.surface, theme.textPrimary, theme.line) },
      xAxis: { ...lapAxis(theme), name: "Lap", nameLocation: "middle", nameGap: 22 },
      yAxis: {
        type: "value",
        inverse: true,
        min: 1,
        minInterval: 1,
        ...valueAxisStyle(theme.textMuted, theme.line),
        axisLabel: { color: theme.textMuted, formatter: "P{value}" },
      },
      series: [{
        id: "end-of-lap-position",
        name: "End-of-lap position",
        type: "line",
        step: "end",
        data: observed,
        itemStyle: { color: theme.accent },
        tooltip: { formatter: ({ value }: { value: [number, number] }) => `Lap ${value[0]} · P${value[1]} at lap end` },
      }, ...kinds.map((kind) => ({
        id: kind.name,
        name: kind.name,
        type: "scatter",
        symbol: kind.shape,
        symbolRotate: kind.rotation,
        symbolSize: 10,
        itemStyle: { color: kind.colour },
        data: kind.events.map((event) => ({
          value: [event.lapNumber, event.toPosition],
          event,
        })),
        tooltip: {
          formatter: ({ data }: { data: { event: PositionEvent } }) => {
            const event = data.event
            return `Lap ${event.lapNumber} · P${event.fromPosition} → P${event.toPosition}<br/>${causeLabel(event.cause)}`
          },
        },
      }))],
    }
    const legend = [
      { label: "End-of-lap position", colour: theme.accent },
      ...kinds.map(({ name, colour }) => ({ label: name, colour })),
    ]
    return { option, legend }
  }, [events, laps, theme])

  if (!chart) return null
  return (
    <>
      <Chart ariaLabel="Race position by lap with recorded position changes" option={chart.option} />
      <Legend items={chart.legend} />
    </>
  )
}

function combineLapQueries(results: UseQueryResult<Lap[]>[]) {
  return {
    laps: results.map((result) => result.data),
    pending: results.some((result) => result.isPending),
    failed: results.some((result) => result.isError),
  }
}

export function SessionComparison({ session, laps }: { session: Session; laps: Lap[] | undefined }) {
  const theme = useTheme()
  const hasIdentity = session.carId != null && session.trackId != null && session.sessionType !== ""
  const filter = {
    range: "all",
    carIds: session.carId == null ? [] : [session.carId],
    trackIds: session.trackId == null ? [] : [session.trackId],
    sessionType: [session.sessionType],
    limit: 6,
  }
  const matching = useQuery({
    queryKey: ["session-comparison", filter],
    queryFn: () => api.sessions(filter),
    enabled: hasIdentity,
    refetchInterval: false,
  })
  const { id, startedAt, bestLapTimeS } = session
  const others = useMemo(() => (
    (matching.data?.items ?? []).filter((item) => item.id !== id).slice(0, 5)
  ), [id, matching.data])
  // Combine query data with structural sharing so unrelated session updates keep the chart option stable.
  const otherLaps = useQueries({
    queries: others.map((item) => ({
      queryKey: ["session-laps", item.id],
      queryFn: () => api.sessionLaps(item.id),
      refetchInterval: false as const,
    })),
    combine: combineLapQueries,
  })
  const rows = useMemo(() => {
    const selected = { id, startedAt, bestLapTimeS }
    return [...others.map((item, index) => ({ item, laps: otherLaps.laps[index] })), { item: selected, laps }]
      .sort((a, b) => a.item.startedAt.localeCompare(b.item.startedAt) || a.item.id - b.item.id)
      .map((row) => ({
        item: row.item,
        median: row.laps ? percentile(cleanTimes(row.laps), 0.5) : null,
        best: row.item.bestLapTimeS != null && row.item.bestLapTimeS > 0 ? row.item.bestLapTimeS : null,
      }))
  }, [bestLapTimeS, id, laps, otherLaps.laps, others, startedAt])

  const option = useMemo(() => ({
    grid: baseGrid,
    tooltip: {
      trigger: "axis",
      ...tooltipStyle(theme.surface, theme.textPrimary, theme.line),
      formatter: (params: { dataIndex: number }[]) => {
        const row = rows[params[0]?.dataIndex ?? -1]
        if (!row) return ""
        return `${dateTime(row.item.startedAt)}<br/>Clean-lap median ${lapTime(row.median)}<br/>Best lap ${lapTime(row.best)}`
      },
    },
    xAxis: {
      type: "category",
      data: rows.map((row) => `${dayShort(row.item.startedAt)}${row.item.id === id ? " •" : ""}`),
      ...axisStyle(theme.textMuted, theme.baseline),
    },
    yAxis: {
      type: "value", scale: true,
      ...valueAxisStyle(theme.textMuted, theme.line),
      axisLabel: { color: theme.textMuted, formatter: lapTime },
    },
    series: [
      { id: "clean-lap-median", name: "Clean-lap median", type: "line", data: rows.map((row) => row.median), itemStyle: { color: theme.accent } },
      { id: "best-lap", name: "Best lap", type: "line", data: rows.map((row) => row.best), itemStyle: { color: seriesColour(theme, 1) } },
    ],
  }), [id, rows, theme])

  const ready = hasIdentity && others.length > 0
  return (
    <Card title="Recent comparable sessions" table={ready ? (
      <div className="table-wrap">
        <table>
          <thead><tr><th>Session</th><th>Clean-lap median</th><th>Best lap</th></tr></thead>
          <tbody>{rows.map((row) => (
            <tr key={row.item.id}>
              <td>{dateTime(row.item.startedAt)}{row.item.id === session.id && " · Selected"}</td>
              <td>{lapTime(row.median)}</td>
              <td>{lapTime(row.best)}</td>
            </tr>
          ))}</tbody>
        </table>
      </div>
    ) : undefined}>
      {!hasIdentity ? <Empty>A recorded car, track layout, and session type are needed for comparison.</Empty>
        : matching.isError ? <ErrorNote error={matching.error} />
        : matching.isPending || otherLaps.pending ? <Loading />
        : !ready ? <Empty>No other sessions for this car, track layout, and session type.</Empty>
        : !rows.some((row) => row.best != null || row.median != null) ? <Empty>No comparable lap times recorded.</Empty>
        : (
          <>
            <Chart ariaLabel="Clean-lap median and best lap across comparable sessions" option={option} />
            <Legend items={[{ label: "Clean-lap median", colour: theme.accent }, { label: "Best lap", colour: seriesColour(theme, 1) }]} />
            <p className="chart-explain">Same car, track layout, and session type. • marks the selected session.</p>
            {otherLaps.failed && <p className="chart-explain">Some lap records could not be loaded.</p>}
          </>
        )}
    </Card>
  )
}
