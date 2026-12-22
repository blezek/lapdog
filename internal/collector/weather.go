package collector

import (
	"math"

	"github.com/blezek/lapdog/internal/irsdk"
	"github.com/blezek/lapdog/internal/store"
)

func (g *Segment) weatherSnapshot() *store.Weather {
	if g.weather == (store.Weather{}) {
		return nil
	}
	return &g.weather
}

func observeWeather(w *store.Weather, row irsdk.Row, model string) {
	w.Model = model
	add := func(dst **store.Measurement, name string, scale float64) {
		x, ok := row.Float(name)
		if !ok || math.IsNaN(x) || math.IsInf(x, 0) {
			return
		}
		x *= scale
		if *dst == nil {
			*dst = &store.Measurement{Min: x, Max: x}
		}
		m := *dst
		m.Count++
		m.Min = math.Min(m.Min, x)
		m.Max = math.Max(m.Max, x)
		m.Mean += (x - m.Mean) / float64(m.Count)
	}
	add(&w.Air, "AirTemp", 1)
	add(&w.Track, "TrackTempCrew", 1)
	add(&w.Wind, "WindVel", 1)
	add(&w.Rain, "Precipitation", 100)
	add(&w.Humidity, "RelativeHumidity", 100)
	add(&w.Fog, "FogLevel", 100)
	category := func(dst **store.Conditions, name string, low, high int) {
		n, ok := row.Int(name)
		v := int(n)
		if !ok || v < low || v > high {
			return
		}
		if *dst == nil {
			*dst = &store.Conditions{Start: v, Mode: v}
		}
		c := *dst
		c.End = v
		c.Peak = max(c.Peak, v)
		c.Counts[v]++
		if c.Counts[v] > c.Counts[c.Mode] {
			c.Mode = v
		}
	}
	category(&w.Sky, "Skies", 0, 3)
	// The SDK reserves wetness zero for unknown.
	category(&w.Wetness, "TrackWetness", 1, 7)
	if wet, ok := row.Bool("WeatherDeclaredWet"); ok && (wet || w.DeclaredWet == nil) {
		w.DeclaredWet = &wet
	}
	if dir, ok := row.Float("WindDir"); ok && !math.IsNaN(dir) && !math.IsInf(dir, 0) {
		s, c := math.Sincos(dir)
		w.WindSin += s
		w.WindCos += c
		w.WindDegrees = nil
		if math.Hypot(w.WindSin, w.WindCos) > 1e-6 {
			degrees := math.Mod(math.Atan2(w.WindSin, w.WindCos)*180/math.Pi+360, 360)
			w.WindDegrees = &degrees
		}
	}
}
