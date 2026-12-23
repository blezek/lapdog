interface Reading { min: number; mean: number; max: number }
interface Conditions { start: number; end: number; mode: number; peak: number }
export interface Weather {
  model?: string
  airC?: Reading
  trackC?: Reading
  windMS?: Reading
  windDegrees?: number
  rainPct?: Reading
  fogPct?: Reading
  humidityPct?: Reading
  declaredWet?: boolean
  sky?: Conditions
  wetness?: Conditions
}

const skies = ['Clear', 'Partly cloudy', 'Mostly cloudy', 'Overcast']
const surface = ['Unknown', 'Dry', 'Mostly dry', 'Very lightly wet', 'Lightly wet', 'Moderately wet', 'Very wet', 'Extremely wet']
export const weatherKeys = ['weather', 'sky', 'wetness'] as const
export type WeatherKey = typeof weatherKeys[number]

export function weatherLabel(key: WeatherKey, value: string): string {
  if (value === 'unknown') return { weather: 'Unknown model', sky: 'Unknown sky', wetness: 'Unknown wetness' }[key]
  if (key === 'weather') return value
  return (key === 'sky' ? skies : surface)[Number(value)] ?? value
}

export function weatherOptions(key: WeatherKey, models: string[]) {
  const values = key === 'weather' ? models : key === 'sky'
    ? [...skies.keys()].map(String).concat('unknown')
    : [...surface.keys()].slice(1).map(String).concat('unknown')
  return values.map((value) => ({ value, label: weatherLabel(key, value) }))
}

const compass = ['N', 'NE', 'E', 'SE', 'S', 'SW', 'W', 'NW']

export function conditions(w?: Weather | null, imperial = false, detail = false) {
  if (!w) return '—'
  const temp = (v: number) => (imperial ? v * 1.8 + 32 : v).toFixed(1) + (imperial ? '°F' : '°C')
  const temperature = (r: Reading) => {
    const range = detail && temp(r.min) !== temp(r.max) ? ' (' + temp(r.min) + '–' + temp(r.max) + ')' : ''
    return temp(r.mean) + range
  }
  const parts = []
  if (w.model) parts.push(w.model)
  if (w.sky) parts.push(skies[w.sky.mode])
  if (w.wetness) {
    parts.push(surface[w.wetness.mode])
    if (detail && w.wetness.peak !== w.wetness.mode) parts.push('Wettest: ' + surface[w.wetness.peak])
  }
  if (w.airC) parts.push('Air ' + temperature(w.airC))
  if (w.trackC) parts.push('Track ' + temperature(w.trackC))
  if (w.rainPct) parts.push('Rain ' + w.rainPct.mean.toFixed(1) + '%')
  if (w.windMS) {
    const direction = w.windDegrees == null ? '' : compass[Math.round(w.windDegrees / 45) % 8] + ' '
    parts.push('Wind ' + direction + (w.windMS.mean * (imperial ? 2.23694 : 3.6)).toFixed(1) + (imperial ? ' mph' : ' km/h'))
  }
  if (detail && w.humidityPct) parts.push('Humidity ' + Math.round(w.humidityPct.mean) + '%')
  if (detail && w.fogPct?.max) parts.push('Peak fog ' + w.fogPct.max.toFixed(1) + '%')
  if (w.declaredWet) parts.push('Rain tires permitted')
  return parts.join(' · ') || '—'
}
