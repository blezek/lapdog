import { lazy, Suspense, useEffect, useState } from 'react'
import { NavLink, Navigate, Route, Routes, useLocation } from 'react-router-dom'
import { useQuery, useQueryClient } from '@tanstack/react-query'

import { api, type Status } from './api'
import { HistoryGuide, SampleGuide, GettingStarted } from './components/Guide'
import { isSample } from './sample'
import { applyTheme } from './theme'
import { Icon } from './components/ui'
import { Brand } from './components/Brand'
import { SplashScreen } from './components/SplashScreen'
import { UpdatePopdown } from './components/UpdatePopdown'
import { DurationProvider, useDuration } from './duration'
import { filterParams } from './useFilter'
import { buildIdentity, shouldOpenUpdate } from './update'

import { Live } from './pages/Live'
import { Dashboard } from './pages/Dashboard'
import { EntityPage } from './pages/Entity'
import { Sessions } from './pages/Sessions'
import { Races } from './pages/Races'
import { Laps } from './pages/Laps'
import { Top10 } from './pages/Top10'
import { Export } from './pages/Export'
import { Sync } from './pages/Sync'
import { Settings } from './pages/Settings'

const BrakeItApp = import.meta.env.DEV && !isSample
  ? lazy(() => import('./brake-it/BrakeItApp').then(({ BrakeItApp }) => ({ default: BrakeItApp })))
  : null

/**
 * nav is the historical and live pages, with settings pinned to the bottom separately.
 *
 * Live is first because it is the only page about the present moment; the rest
 * are about the past, and the answer to "is it working" is the one worth reaching
 * without reading the list.
 */
const historyNav = [
  { to: '/dashboard', label: 'Dashboard', icon: 'speedometer' },
  { to: '/cars', label: 'Cars', icon: 'car-sports' },
  { to: '/tracks', label: 'Tracks', icon: 'road-variant' },
  { to: '/sessions', label: 'Sessions', icon: 'flag-checkered' },
  { to: '/races', label: 'Races', icon: 'trophy' },
  { to: '/laps', label: 'Laps', icon: 'timer-outline' },
  { to: '/top-10', label: 'Top 10', icon: 'podium' },
]
const nav = isSample ? historyNav : [
  { to: '/live', label: 'Live', icon: 'steering' },
  ...historyNav,
  { to: '/export', label: 'Export', icon: 'download' },
  { to: '/sync', label: 'Sync', icon: 'open-in-new' },
]

export function App() {
  const location = useLocation()
  const config = useQuery({ queryKey: ['settings'], queryFn: api.settings })
  return (
    <DurationProvider config={config.data}>
      {BrakeItApp && (location.pathname === '/brake-it' || location.pathname.startsWith('/brake-it/'))
        ? (
          <Suspense fallback={<div className="brake-it brake-loading">Loading Brake-it…</div>}>
            <BrakeItApp />
          </Suspense>
        )
        : <LapDogApp />}
    </DurationProvider>
  )
}

function LapDogApp() {
  const location = useLocation()
  const sharedSearch = filterParams(new URLSearchParams(location.search)).toString()
  const routeTo = (pathname: string) => ({ pathname, search: sharedSearch ? `?${sharedSearch}` : '' })
  // The theme preference lives in settings, so it is applied as soon as it loads.
  const config = useQuery({ queryKey: ['settings'], queryFn: api.settings })
  const queryClient = useQueryClient()
  const status = useQuery({
    queryKey: ['status'],
    queryFn: api.status,
    enabled: !isSample,
    refetchInterval: (query) => query.state.status === 'error' ? 5000 : 2000,
    retry: false,
    networkMode: 'always',
  })
  const backendUnavailable = status.isError || status.errorUpdatedAt > status.dataUpdatedAt
  useEffect(() => {
    if (status.isSuccess && status.errorUpdatedAt > 0) {
      void queryClient.invalidateQueries({
        predicate: (query) => query.queryKey[0] !== 'status',
      })
    }
  }, [queryClient, status.isSuccess, status.errorUpdatedAt])

  const update = useQuery({
    queryKey: ['update'],
    queryFn: api.update,
    enabled: !isSample,
    refetchInterval: 2000,
    retry: false,
  })
  const [updateOpen, setUpdateOpen] = useState(false)
  const [minimumSplashElapsed, setMinimumSplashElapsed] = useState(false)
  useEffect(() => {
    if (config.data?.theme) applyTheme(config.data.theme)
  }, [config.data?.theme])
  useEffect(() => {
    // Keep a successful loopback response from reducing the splash to a flicker.
    const timer = window.setTimeout(() => setMinimumSplashElapsed(true), 1200)
    return () => window.clearTimeout(timer)
  }, [])
  useEffect(() => {
    if (!update.data || !shouldOpenUpdate(update.data, location.search)) return
    setUpdateOpen(true)
    if (update.data.promptEligible) {
      void api.updateAction('shown').then(() => update.refetch())
    }
  }, [location.search, update.data?.promptEligible, update.data?.availableRelease?.version])

  const showSplash = !isSample && (!minimumSplashElapsed || (config.isPending && status.isPending && !backendUnavailable))

  return (
    <>
      <SplashScreen visible={showSplash} />
      <div className="shell" aria-hidden={showSplash || undefined} inert={showSplash}>
        <nav className="sidebar">
          <Brand />

          {nav.map((item) => (
            <NavLink
              key={item.to}
              to={routeTo(item.to)}
              className={({ isActive }) => `nav-item${isActive ? ' active' : ''}`}
            >
              <Icon name={item.icon} />
              {item.label}
            </NavLink>
          ))}

          <div className="nav-spacer" />
          {update.data?.availableRelease && (
            <button type="button" className="nav-item update-nav" onClick={() => setUpdateOpen(true)}>
              <Icon name="download" /> Update{' '}
              <span className="version-badge">{update.data.availableRelease.version}</span>
            </button>
          )}
          {update.data && (
            <div className="nav-version mono">
              {buildIdentity(update.data.currentVersion, null).version}
            </div>
          )}
          {isSample ? (
            <a className="nav-item" href="/dashboard"><Icon name="steering" /> Exit sample</a>
          ) : <>
            <NavLink className="nav-item" to="/help">
              <Icon name="information-outline" /> Help
            </NavLink>
            <NavLink
              to={routeTo('/settings')}
              className={({ isActive }) => `nav-item${isActive ? ' active' : ''}`}
            >
              <Icon name="cog" />
              Settings
            </NavLink>
          </>}
          {!backendUnavailable && status.data && <ConnectionStatus status={status.data} />}
        </nav>

        <main className="main">
          {backendUnavailable && (
            <BackendWarning
              lastContact={status.dataUpdatedAt}
              retrying={status.isFetching}
              onRetry={() => void status.refetch()}
            />
          )}
          {isSample && <SampleGuide />}
          <Routes>
            <Route path="/" element={<Navigate to={routeTo('/dashboard')} replace />} />
            <Route element={<HistoryGuide />}>
              <Route path="/dashboard" element={<Dashboard />} />
              <Route path="/cars" element={<EntityPage dimension="car" />} />
              <Route path="/tracks" element={<EntityPage dimension="track" />} />
              <Route path="/sessions" element={<Sessions />} />
              <Route path="/races" element={<Races />} />
              <Route path="/laps" element={<Laps />} />
              <Route path="/top-10" element={<Top10 />} />
            </Route>
            {!isSample && <>
              <Route path="/help" element={<GettingStarted />} />
              <Route path="/live" element={<Live backendUnavailable={backendUnavailable} />} />
              <Route path="/export" element={<Export />} />
              <Route path="/sync" element={<Sync />} />
              <Route path="/settings" element={<Settings backendUnavailable={backendUnavailable} />} />
            </>}
            <Route path="*" element={<Navigate to={routeTo('/dashboard')} replace />} />
          </Routes>
        </main>
        {update.data && (
          <UpdatePopdown
            status={update.data}
            open={updateOpen}
            onClose={() => setUpdateOpen(false)}
          />
        )}
      </div>
    </>
  )
}

/**
 * ConnectionStatus shows whether the simulator is being read.
 *
 * The state is always stated in words as well as by the dot colour, since colour
 * alone must never carry meaning.
 */
function ConnectionStatus({ status }: { status: Status }) {
  const duration = useDuration()

  const colour = status.paused
    ? 'var(--status-warning)'
    : status.connected
      ? 'var(--status-good)'
      : 'var(--text-muted)'
  const word = status.paused ? 'Paused' : status.connected ? 'Connected' : 'Not connected'

  return (
    <div className="status-pill" title={`LapDog ${status.version}`}>
      <span className="status-dot" style={{ background: colour }} />
      <span>
        {word}
        {status.sessionLabel && (
          <>
            <br />
            {status.sessionLabel}
            {status.drivingSeconds > 0 && ` · ${duration.seconds(status.drivingSeconds)}`}
          </>
        )}
      </span>
    </div>
  )
}

function BackendWarning({
  lastContact,
  retrying,
  onRetry,
}: {
  lastContact: number
  retrying: boolean
  onRetry: () => void
}) {
  const [showRecovery, setShowRecovery] = useState(false)
  useEffect(() => {
    const timer = window.setTimeout(() => setShowRecovery(true), 30_000)
    return () => window.clearTimeout(timer)
  }, [])

  return (
    <div className="backend-warning">
      <div role="status">
        <strong>Can’t reach the LapDog service. Retrying…</strong>
        {lastContact > 0 && (
          <div>Last contact at {new Date(lastContact).toLocaleTimeString()}.</div>
        )}
        {showRecovery && (
          <div>Check whether LapDog is running in the Windows system tray. Reopen it if needed.</div>
        )}
      </div>
      <button type="button" className="ghost-btn" disabled={retrying} onClick={onRetry}>
        Retry now
      </button>
    </div>
  )
}
