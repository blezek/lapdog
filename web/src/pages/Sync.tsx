import { useState, type FormEvent } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { Card, ErrorNote } from '../components/ui'

interface Connection {
  origin: string
  driver?: { id: string; name: string }
  hasDiscrepancies?: boolean
  public?: boolean
  lastSyncedAt?: string
  paused?: boolean
}

interface SyncOutcome {
  synced: number
  public: boolean
  lastSyncedAt?: string
  paused: boolean
}

async function request<T>(path: string, body?: object): Promise<T> {
  const response = await fetch(path, body && {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  })
  if (!response.ok) {
    const failure = await response.json().catch(() => ({})) as { error?: string }
    throw new Error(failure.error ?? 'Could not complete the sync request.')
  }
  return response.status === 204 ? undefined as T : await response.json() as T
}

export function useSyncConnection() {
  return useQuery({
    queryKey: ['sync-connection'],
    queryFn: () => request<Connection>('/api/sync'),
    refetchInterval: 15_000,
  })
}

export function Sync() {
  const client = useQueryClient()
  const [editedOrigin, setEditedOrigin] = useState<string>()
  const [publicOnConnect, setPublicOnConnect] = useState(true)
  const [callbackFailed, setCallbackFailed] = useState(
    () => new URLSearchParams(window.location.search).get('connection') === 'failed',
  )
  const connection = useSyncConnection()
  const visibilityStatus = useQuery({
    queryKey: ['sync-visibility-status', connection.data?.origin, connection.data?.driver?.id],
    enabled: Boolean(connection.data?.driver) && !connection.data?.paused,
    staleTime: 60_000,
    refetchInterval: 60_000,
    retry: false,
    queryFn: async () => {
      const status = await request<{ public: boolean }>('/api/sync/visibility/check', {})
      await client.invalidateQueries({ queryKey: ['sync-connection'] })
      return status
    },
  })
  const connect = useMutation({
    mutationFn: (origin: string) => request<{ url: string }>('/api/sync/connect', { origin, public: publicOnConnect }),
    onSuccess: ({ url }) => window.location.assign(url),
  })
  function updateVisibility(result: { public: boolean }) {
    client.setQueryData<Connection>(['sync-connection'], (current) =>
      current ? { ...current, public: result.public } : current)
    client.setQueryData(['sync-visibility-status', connection.data?.origin, connection.data?.driver?.id], result)
  }
  const upload = useMutation({
    mutationFn: (force: boolean) => request<SyncOutcome>('/api/sync', { force }),
    onSuccess: ({ public: publicStats, lastSyncedAt, paused }) => {
      void client.invalidateQueries({ queryKey: ['sync-connection'] })
      client.setQueryData<Connection>(['sync-connection'], (current) =>
        current ? { ...current, public: publicStats, lastSyncedAt, paused } : current)
    },
  })
  const visibility = useMutation({
    mutationFn: (publicStats: boolean) => request<{ public: boolean }>('/api/sync/visibility', { public: publicStats }),
    onSuccess: updateVisibility,
  })
  const disconnect = useMutation({
    mutationFn: () => request<{ revoked: boolean } | undefined>('/api/sync/disconnect', {}),
    onSuccess: async () => {
      setEditedOrigin(undefined)
      upload.reset()
      visibility.reset()
      await client.invalidateQueries({ queryKey: ['sync-connection'] })
    },
  })
  const origin = editedOrigin ?? connection.data?.origin ?? ''
  const pending = connect.isPending || upload.isPending || disconnect.isPending || visibility.isPending

  function start(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setCallbackFailed(false)
    connect.mutate(origin)
  }

  const visibilityOption = (
    <div>
      <label>
        <input
          type="checkbox"
          checked={connection.data?.driver ? connection.data.public === true : publicOnConnect}
          disabled={pending}
          aria-describedby="sync-visibility-details"
          onChange={(event) => {
            if (connection.data?.driver) visibility.mutate(event.target.checked)
            else setPublicOnConnect(event.target.checked)
          }}
        />{' '}
        Make my statistics public
      </label>
      <p id="sync-visibility-details" className="stat-note">
        Private records are only viewable by you. Public statistics and recent session summaries are visible to anyone
        visiting LapDog Server. Garage 61 practice appears on public leaderboards after you opt in to share it.
      </p>
      {visibilityStatus.isError && <p className="stat-note" role="status">
        Could not check the current server visibility. Showing the last saved choice.
      </p>}
      {visibility.isPending && <p role="status">Saving visibility…</p>}
      {visibility.isError && <ErrorNote error={visibility.error} />}
    </div>
  )

  return (
    <>
      <div className="page-head"><h1>Sync</h1></div>
      <p className="page-sub">
        Send completed sessions for your Garage 61-linked iRacing account, including race positions and fastest clean laps when available.
        LapDog checks every five minutes and sends only new or changed summaries after you disconnect from iRacing.
        Use Force full sync to resend all completed sessions after a server restore.
      </p>
      <Card title="LapDog Server">
        {connection.isPending && <p role="status">Checking connection…</p>}
        {connection.isError && <ErrorNote error={connection.error} />}
        {connection.data?.driver && (
          <>
            <p>Connected as <strong>{connection.data.driver.name || 'iRacing driver'}</strong> (iRacing ID {connection.data.driver.id}).</p>
            <p>{connection.data.origin}</p>
            <p>
              Last synced{' '}
              {connection.data.lastSyncedAt
                ? <time dateTime={connection.data.lastSyncedAt}>{new Date(connection.data.lastSyncedAt).toLocaleString()}</time>
                : '— no results uploaded yet'}
            </p>
            {connection.data.hasDiscrepancies && <p role="status" className="stat-note">
              Some of your sessions have discrepancies. An administrator will review them.
              Until then, server totals may differ from your desktop totals.
            </p>}
            {connection.data.paused && <p role="status">Sync paused while iRacing is connected.</p>}
            {visibilityOption}
            <button type="button" className="control" disabled={pending || connection.data.paused} onClick={() => upload.mutate(false)}>
              {upload.isPending ? 'Syncing…' : 'Sync now'}
            </button>{' '}
            <button type="button" className="control" disabled={pending || connection.data.paused} onClick={() => upload.mutate(true)}>
              Force full sync
            </button>{' '}
            <button type="button" className="control" disabled={pending} onClick={() => disconnect.mutate()}>
              {disconnect.isPending ? 'Disconnecting…' : 'Disconnect'}
            </button>
          </>
        )}
        {connection.data && !connection.data.driver && (
          <form onSubmit={start}>
            {disconnect.data?.revoked === false && (
              <p role="status">Disconnected on this device. The previous server may still accept the old credential.</p>
            )}
            <label className="setting">
              <span className="setting-label">Server origin</span>
              <input type="url" required maxLength={512} value={origin} disabled={pending}
                onChange={(event) => setEditedOrigin(event.target.value)} />
            </label>
            <div style={{ marginBlock: 12 }}>{visibilityOption}</div>
            <button type="submit" className="control" disabled={pending}>
              {connect.isPending ? 'Connecting…' : 'Connect with Garage 61'}
            </button>
          </form>
        )}
        {callbackFailed && <p role="alert">Could not complete the Garage 61 connection. Connect again to retry.</p>}
        {connect.isError && <ErrorNote error={connect.error} />}
        {upload.isError && <ErrorNote error={upload.error} />}
        {disconnect.isError && <ErrorNote error={disconnect.error} />}
        {upload.data && !upload.data.paused && <p role="status">
          {upload.data.synced ? `Synced ${upload.data.synced} session summaries.` : 'No new or changed sessions to sync.'}
        </p>}
      </Card>
    </>
  )
}
