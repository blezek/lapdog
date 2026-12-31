package store

import (
	"database/sql"
	"fmt"
	"math/rand/v2"
	"time"
)

// OpenSample creates fictional history without opening any file. SQLite's
// :memory: database belongs to one connection, so both handles must share it.
func OpenSample() (*Store, error) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{reader: db, writer: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.seedSample(time.Now()); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func sampleCondition(value int) *Conditions {
	c := &Conditions{Start: value, End: value, Mode: value, Peak: value}
	c.Counts[value] = 1
	return c
}

func (s *Store) seedSample(now time.Time) error {
	cars := []string{"Mazda MX-5 Cup", "Toyota GR86", "Porsche 911 GT3 R", "BMW M4 GT3"}
	tracks := []struct {
		name     string
		km, pace float64
	}{
		{"Lime Rock Park", 2.41, 61},
		{"Road America", 6.52, 143},
		{"Watkins Glen", 5.47, 125},
		{"Laguna Seca", 3.60, 98},
		{"Road Atlanta", 4.09, 90},
	}
	rng := rand.New(rand.NewPCG(42, 17))
	rating, discipline := 1370, "SportsCar"
	for event := 1; event <= 75; event++ {
		start := now.AddDate(0, 0, -2*(76-event)).Add(-time.Duration(rng.IntN(12)) * time.Hour)
		car, track := rng.IntN(len(cars))+1, rng.IntN(len(tracks))+1
		sky, wet := rng.IntN(4), 1
		if sky == 3 {
			wet = 4
		}
		weather := &Weather{Model: "Dynamic", Sky: sampleCondition(sky), Wetness: sampleCondition(wet)}
		circuit := tracks[track-1]
		base := circuit.pace*[]float64{1.04, 1, .86, .87}[car-1] + float64(wet-1)*2
		grid := 4 + rng.IntN(14)
		for num, kind := range []string{"Practice", "Qualify", "Race"} {
			count := []int{5 + rng.IntN(7), 2, 14 + rng.IntN(7)}[num]
			sr := 2.3 + float64(event)/60 + rng.Float64()*.15
			licence := fmt.Sprintf("B %.2f", sr)
			rec := Session{
				SessionKey: SessionKey(event, num, start), SubsessionID: event, SessionNum: num,
				SessionType: kind, EventContext: "OfficialRace", Official: 1,
				TrackID: &track, TrackName: &circuit.name, TrackLengthKm: &circuit.km,
				CarID: &car, CarName: &cars[car-1],
				DriverIRating: &rating, DriverSafetyRating: &sr, DriverLicString: &licence, DriverRatingCategory: &discipline,
				StartedAt: FormatTime(start), LapsCompleted: count, Weather: weather,
			}
			position, field := grid, 22
			if kind == "Race" {
				rec.StartingPosition, rec.QualifyPosition, rec.FieldSize = &grid, &grid, &field
			}
			fuel := 55.0
			var laps []Lap
			var moves []PositionEvent
			for n := 1; n <= count; n++ {
				seconds := base + rng.Float64()*2.5 + float64(75-event)/45
				if n == 1 {
					seconds += 4
				}
				if rec.BestLapTimeS == nil || seconds < *rec.BestLapTimeS {
					rec.BestLapTimeS = &seconds
				}
				rec.DrivingSeconds += seconds
				at := FormatTime(start.Add(time.Duration(rec.DrivingSeconds * float64(time.Second))))
				delta := seconds - *rec.BestLapTimeS
				lap := Lap{LapNumber: n, RecordedAt: at, LapTimeS: &seconds, DeltaToBestS: &delta, Weather: weather}
				used := circuit.km * (.30 + rng.Float64()*.06)
				fuel -= used
				remaining := fuel
				lap.FuelUsedL, lap.FuelLevelEndL = &used, &remaining
				if rng.IntN(9) == 0 {
					lap.IncidentsOnLap = 1
					rec.Incidents++
				}
				if kind == "Race" {
					if n%4 == 0 {
						from := position
						if position == 1 || rng.IntN(3) == 0 {
							position++
						} else {
							position--
						}
						rival := fmt.Sprintf("Driver %02d", 1+rng.IntN(12))
						moves = append(moves, PositionEvent{
							LapNumber: n, SessionTimeS: rec.DrivingSeconds, RecordedAt: at,
							FromPosition: from, ToPosition: position, OpponentName: &rival, Cause: CauseOnTrack,
						})
					}
					pos := position
					lap.Position, lap.ClassPosition = &pos, &pos
					rec.FinishPosition, rec.FinishClassPosition = &pos, &pos
				}
				laps = append(laps, lap)
			}
			rec.InCarSeconds = rec.DrivingSeconds + 20
			rec.ConnectedSeconds = rec.InCarSeconds + 90
			end := start.Add(time.Duration(rec.ConnectedSeconds * float64(time.Second)))
			ended := FormatTime(end)
			rec.EndedAt = &ended
			id, err := s.UpsertSession(&rec)
			if err != nil {
				return err
			}
			for _, lap := range laps {
				lap.SessionID = id
				if _, err := s.InsertLap(&lap); err != nil {
					return err
				}
			}
			for _, move := range moves {
				move.SessionID = id
				if _, err := s.InsertPositionEvent(&move); err != nil {
					return err
				}
			}
			start = end.Add(time.Minute)
		}
		rating += rng.IntN(65) - 26
	}
	return nil
}
