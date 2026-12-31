// Enter and leave with a full navigation. Each mode has its own router
// basename, query cache and saved filters, even with both open in tabs.
export const isSample = typeof window !== 'undefined' && /^\/sample(\/|$)/.test(window.location.pathname)
export const historyRoot = isSample ? '/api/sample' : '/api'
export const preferencePrefix = isSample ? 'lapdog.sample' : 'lapdog'
