import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { renderToStaticMarkup } from 'react-dom/server'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, expect, it, vi } from 'vitest'

import { GettingStarted, HistoryGuide, SampleGuide } from './components/Guide'

afterEach(() => vi.unstubAllGlobals())

function render(sessions: number, path = '/dashboard') {
  const client = new QueryClient()
  client.setQueryData(['totals', 'all-time'], { sessions })
  client.setQueryData(['sync-connection'], { driver: { id: '1' } })
  return renderToStaticMarkup(
    <QueryClientProvider client={client}>
      <MemoryRouter initialEntries={[path]}>
        <Routes>
          <Route element={<HistoryGuide />}>
            <Route path="/dashboard" element={<p>Recorded history</p>} />
          </Route>
          <Route path="/help" element={<GettingStarted />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

it('offers a sample on a fresh dashboard and leaves existing history visible', () => {
  expect(render(0)).toContain('href="/sample/dashboard"')
  expect(render(1)).toContain('Recorded history')
  expect(render(1)).not.toContain('Getting started')
})

it('keeps Help available after dismissal and distinguishes connecting from syncing', () => {
  vi.stubGlobal('localStorage', { getItem: (key: string) => key === 'lapdog.gettingStarted' ? 'dismissed' : null })
  expect(render(0)).toContain('No sessions recorded yet')
  const help = render(1, '/help')
  expect(help).toContain('2 of 4 complete')
  expect(help).toContain('href="/sample/dashboard?tour=1"')
})

it('allows exploring sample data without automatically starting the tour', () => {
  const sample = (url: string) => renderToStaticMarkup(
    <MemoryRouter initialEntries={[url]}><SampleGuide /></MemoryRouter>,
  )
  expect(sample('/dashboard')).toContain('Start tour')
  expect(sample('/dashboard?tour=1')).toContain('Find your busiest days')
})

it('routes sample history reads separately from real history and preferences', async () => {
  vi.resetModules()
  vi.stubGlobal('window', { location: { pathname: '/sample/sessions' } })
  const fetch = vi.fn(async () => Response.json({}))
  vi.stubGlobal('fetch', fetch)
  const { api } = await import('./api')
  await api.sessionLaps(7)
  await api.settings()
  expect(fetch).toHaveBeenNthCalledWith(1, '/api/sample/sessions/7/laps', expect.anything())
  expect(fetch).toHaveBeenNthCalledWith(2, '/api/settings', expect.anything())
})
