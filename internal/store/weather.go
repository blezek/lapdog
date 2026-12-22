package store

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
)

// Weather is a session aggregate or a single observation at a lap crossing.
// Counts and circular components allow an interrupted session to resume.
type Weather struct {
	Model       string       `json:"model,omitempty"`
	Air         *Measurement `json:"airC,omitempty"`
	Track       *Measurement `json:"trackC,omitempty"`
	Wind        *Measurement `json:"windMS,omitempty"`
	Rain        *Measurement `json:"rainPct,omitempty"`
	Humidity    *Measurement `json:"humidityPct,omitempty"`
	Fog         *Measurement `json:"fogPct,omitempty"`
	Sky         *Conditions  `json:"sky,omitempty"`
	Wetness     *Conditions  `json:"wetness,omitempty"`
	DeclaredWet *bool        `json:"declaredWet,omitempty"`
	WindDegrees *float64     `json:"windDegrees,omitempty"`
	WindSin     float64      `json:"windSin,omitempty"`
	WindCos     float64      `json:"windCos,omitempty"`
}

type Measurement struct {
	Count int     `json:"count"`
	Min   float64 `json:"min"`
	Mean  float64 `json:"mean"`
	Max   float64 `json:"max"`
}

type Conditions struct {
	Start  int    `json:"start"`
	End    int    `json:"end"`
	Peak   int    `json:"peak"`
	Mode   int    `json:"mode"`
	Counts [8]int `json:"counts"`
}

func (w Weather) Value() (driver.Value, error) {
	b, err := json.Marshal(w)
	return string(b), err
}
func (w *Weather) Scan(src any) error {
	s, ok := src.(string)
	if !ok {
		return fmt.Errorf("weather: expected JSON text, got %T", src)
	}
	return json.Unmarshal([]byte(s), w)
}
