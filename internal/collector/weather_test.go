package collector

import (
	"math"
	"testing"

	"github.com/blezek/lapdog/internal/irsdk"
	"github.com/blezek/lapdog/internal/store"
)

func TestWeatherObservations(t *testing.T) {
	vars := []irsdk.VarHeader{
		{Name: "AirTemp", Type: irsdk.VarFloat, Count: 1},
		{Name: "WindDir", Type: irsdk.VarFloat, Count: 1, Offset: 4},
		{Name: "Skies", Type: irsdk.VarInt, Count: 1, Offset: 8},
		{Name: "TrackWetness", Type: irsdk.VarInt, Count: 1, Offset: 12},
		{Name: "WeatherDeclaredWet", Type: irsdk.VarBool, Count: 1, Offset: 16},
		{Name: "Precipitation", Type: irsdk.VarFloat, Count: 1, Offset: 17},
	}
	b := irsdk.NewRowBuilder(vars, 21)
	var w store.Weather
	for i, sky := range []int32{0, 2, 2} {
		for _, err := range []error{b.SetFloat("AirTemp", float64(i*10)), b.SetInt("Skies", sky), b.SetInt("TrackWetness", []int32{0, 5, 1}[i]), b.SetBool("WeatherDeclaredWet", i == 1), b.SetFloat("Precipitation", 0.125), b.SetFloat("WindDir", []float64{350, 10, 0}[i]*math.Pi/180)} {
			if err != nil {
				t.Fatal(err)
			}
		}
		observeWeather(&w, irsdk.NewRow(vars, b.Bytes()), "Realistic")
	}
	if w.Air == nil || *w.Air != (store.Measurement{Count: 3, Min: 0, Mean: 10, Max: 20}) || w.Track != nil {
		t.Fatalf("temperature: %+v", w.Air)
	}
	if w.Sky == nil || w.Sky.Start != 0 || w.Sky.Mode != 2 || w.Wetness == nil || w.Wetness.Start != 5 || w.Wetness.Peak != 5 || w.Wetness.End != 1 {
		t.Fatalf("conditions: %+v %+v", w.Sky, w.Wetness)
	}
	if w.Rain == nil || w.Rain.Mean != 12.5 || w.DeclaredWet == nil || !*w.DeclaredWet {
		t.Fatal("rain or wet declaration lost")
	}
	if w.WindDegrees == nil || math.Abs(math.Remainder(*w.WindDegrees, 360)) > 0.001 {
		t.Fatalf("wind should average north: %+v", w.WindDegrees)
	}
}
