import { startTransition, useEffect, useRef, useState } from 'react'
import { Link, Outlet, useLocation, useNavigate } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'

import { api } from '../api'
import { isSample } from '../sample'
import { useSyncConnection } from '../pages/Sync'
import { ErrorNote, Loading } from './ui'

const steps = [
  { path: '/dashboard', title: 'Find your busiest days', tip: 'Use the calendar legend to compare driving time by day. Try Conditions to compare wet and dry sessions. The all-time figures stay fixed.' },
  { path: '/cars', title: 'Compare your cars', tip: 'Select a car to see where you drive it and how your pace changes. Tracks gives you the same view by circuit.' },
  { path: '/tracks', title: 'Learn a circuit', tip: 'Select a circuit to compare cars and follow your lap times over time.' },
  { path: '/sessions', title: 'Review a session', tip: 'Select a session to inspect its laps and position changes. Use the filters to narrow the list.' },
  { path: '/races', title: 'Follow a race weekend', tip: 'Compare starts with finishes. Open a Race link to inspect the session, or look at practice and qualifying when available.' },
  { path: '/laps', title: 'Find your best lap', tip: 'Choose a track and car, then switch between clean laps and all laps to see where incidents affected your times.' },
  { path: '/top-10', title: 'See your favourites', tip: 'Compare cars and tracks by laps and distance. Try a shorter date range to see how the rankings change.' },
]

export function SampleGuide() {
  const { pathname, search } = useLocation()
  const navigate = useNavigate()
  const [tour, setTour] = useState(() => new URLSearchParams(search).has('tour'))
  const index = steps.findIndex(step => step.path === pathname)
  const step = tour ? steps[index] : undefined
  const banner = useRef<HTMLElement>(null)
  const heading = useRef<HTMLDivElement>(null)

  useEffect(() => {
    const params = new URLSearchParams(search)
    if (params.has('tour')) {
      params.delete('tour')
      navigate({ search: params.toString() }, { replace: true })
    }
  }, [search, navigate])

  function go(i: number) {
    const destination = steps[i]
    if (!destination) return
    startTransition(() => {
      setTour(true)
      navigate(destination.path, { replace: true })
    })
  }

  useEffect(() => {
    if (!tour) return
    if (!step) {
      setTour(false)
      return
    }
    heading.current?.focus({ preventScroll: true })
    banner.current?.parentElement?.scrollTo({ top: 0 })
    function escape(event: KeyboardEvent) {
      if (event.key === 'Escape' && !event.defaultPrevented) setTour(false)
    }
    window.addEventListener('keydown', escape)
    return () => window.removeEventListener('keydown', escape)
  }, [tour, step])

  return (
    <aside ref={banner} className="sample-guide" aria-label="Sample data">
      <div className="guide-row">
        <strong>Sample data</strong>
        <span>Fictional sessions stay separate from your recordings and never sync.</span>
        {!step && <button className="ghost-btn" onClick={() => go(0)}>Start tour</button>}
        <a href="/dashboard">Exit sample</a>
      </div>
      {step && <div className="guide-row tour-step">
        <div ref={heading} tabIndex={-1} aria-live="polite">
          <strong>{index + 1} of {steps.length} · {step.title}</strong>
          <p>{step.tip}</p>
        </div>
        <div className="guide-actions">
          <button className="ghost-btn" onClick={() => setTour(false)}>End tour</button>
          {index > 0 && <button className="ghost-btn" onClick={() => go(index - 1)}>Back</button>}
          {index === steps.length - 1
            ? <button className="control" onClick={() => setTour(false)}>Finish</button>
            : <button className="control" onClick={() => go(index + 1)}>Next</button>}
        </div>
      </div>}
    </aside>
  )
}

function readPreference(key: string) {
  try { return localStorage.getItem(key) } catch { return null }
}

function remember(key: string, value: string) {
  try { localStorage.setItem(key, value) } catch { /* Storage may be disabled. */ }
}

const guideKey = 'lapdog.gettingStarted'
const reviewKey = 'lapdog.reviewedSession'

function useHistoryTotals() {
  return useQuery({
    queryKey: ['totals', 'all-time'],
    queryFn: () => api.totals({ range: 'all' }),
    enabled: !isSample,
    refetchInterval: query => query.state.data?.sessions ? false : 5000,
  })
}

export function GettingStarted({ dismiss }: { dismiss?: () => void }) {
  const totals = useHistoryTotals()
  const connection = useSyncConnection()
  if (totals.isError) return <ErrorNote error={totals.error} />
  if (!totals.data) return <Loading />
  const recorded = totals.data.sessions > 0
  const connected = Boolean(connection.data?.driver)
  const items = [
    { done: recorded, label: 'Record a session', note: 'Check Live for a connection', path: '/live' },
    { done: recorded && readPreference(reviewKey) === 'yes', label: 'Review a session', note: 'Inspect your laps and pace', path: '/sessions?range=all' },
    { done: connected, label: 'Connect to LapDog Global', note: 'Optional · Link your account', path: '/sync' },
    { done: connected && Boolean(connection.data?.lastSyncedAt), label: 'Sync your sessions', note: 'Optional · Upload after driving', path: '/sync' },
  ]
  const completed = items.filter(item => item.done).length
  if (dismiss && completed === items.length) return null
  return (
    <section className="card getting-started" aria-label="Getting started">
      <div className="guide-row">
        <h1>Getting started</h1>
        <span>{completed} of {items.length} complete</span>
        {dismiss && <button className="ghost-btn" onClick={dismiss}>Dismiss</button>}
      </div>
      <p>{!recorded
        ? 'Leave LapDog running in the Windows tray and drive in iRacing. Open Live to check your connection.'
        : 'Open Sessions to review your driving. Sharing with LapDog Global is optional.'}</p>
      <ol>
        {items.map((item, i) => <li key={item.label}>
          <span className={item.done ? 'done' : ''} aria-label={item.done ? 'Complete' : 'Incomplete'}>{item.done ? '✓' : i + 1}</span>
          <div>
            <Link to={item.path}>{item.label}</Link>
            <small>{item.note}</small>
          </div>
        </li>)}
      </ol>
      {connection.isError && <ErrorNote error={connection.error} />}
      <div className="guide-actions">
        <a className="control" href="/sample/dashboard">Explore sample data</a>
        <a href="/sample/dashboard?tour=1">Start tour</a>
        <span>Try the dashboard with fictional sessions.</span>
      </div>
    </section>
  )
}

export function FirstVisitTip({ path }: { path: string }) {
  const tip = steps.find(step => step.path === path)?.tip
  const key = 'lapdog.tip' + path
  const [visible, setVisible] = useState(() => !readPreference(key))
  useEffect(() => {
    if (visible && !isSample && tip) remember(key, 'seen')
  }, [key, visible, tip])
  if (!visible || !tip || isSample) return null
  return <aside className="guide-row guide-tip">
    <span>{tip}</span>
    <button className="ghost-btn" onClick={() => setVisible(false)}>Got it</button>
  </aside>
}

export function HistoryGuide() {
  const { pathname } = useLocation()
  const totals = useHistoryTotals()
  const [state, setState] = useState(() => readPreference(guideKey))
  const empty = totals.data?.sessions === 0
  useEffect(() => {
    if (!isSample && empty && !state) {
      remember(guideKey, 'started')
      setState('started')
    }
  }, [empty, state])
  if (!isSample && totals.isPending && pathname === '/dashboard') return <Loading />
  if (isSample || !totals.data || totals.isError) return <Outlet />
  function dismiss() {
    remember(guideKey, 'dismissed')
    setState('dismissed')
  }
  const checklist = pathname === '/dashboard' && (state === 'started' || (empty && !state))
  if (empty && !checklist) return (
    <section className="card getting-started">
      <h1>No sessions recorded yet</h1>
      <p>Keep LapDog running when you drive in iRacing. Your history will appear here automatically.</p>
      <div className="guide-actions">
        <Link to="/live">Check Live</Link>
        <a href="/sample/dashboard">Explore sample data</a>
        <Link to="/help">Getting started</Link>
      </div>
    </section>
  )
  return <>
    {checklist && <GettingStarted dismiss={dismiss} />}
    {!checklist && pathname !== '/races' && (pathname !== '/laps' || totals.data.laps > 0) &&
      <FirstVisitTip key={pathname} path={pathname} />}
    {!empty && <Outlet />}
  </>
}

export function SessionReviewed() {
  useEffect(() => {
    if (!isSample) remember(reviewKey, 'yes')
  }, [])
  return null
}
