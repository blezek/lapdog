// Command lapdogctl is a development tool for LapDog databases and captures.
//
// It is a separate binary from cmd/lapdog because that one is linked
// -H windowsgui and therefore has no console. lapdogctl ships in the portable
// zip so it is available on the Windows machine that needs diagnostics.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"time"

	"github.com/blezek/lapdog/internal/api"
	"github.com/blezek/lapdog/internal/collector"
	"github.com/blezek/lapdog/internal/config"
	"github.com/blezek/lapdog/internal/reindex"
	"github.com/blezek/lapdog/internal/store"
	"github.com/blezek/lapdog/internal/version"
)

const usage = `lapdogctl — LapDog development tool

Usage:
  lapdogctl ingest <captures-dir> <lapdog.db>   replay captures into a database
  lapdogctl inspect [flags] <file.lpd>          read a capture: session YAML, or frames
  lapdogctl summary <lapdog.db>                 print what a database contains
  lapdogctl import-brake-catalog <json> <db>    import aggregate Brake-It scenarios
  lapdogctl reclassify <lapdog.db>              re-derive classification from stored provenance
  lapdogctl reclassify <lapdog.db> <captures-dir>   recover Career Mode classifications from saved captures
  lapdogctl serve <lapdog.db> [port]            serve the API and interface over a database
  lapdogctl version
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err := run(os.Args[1], os.Args[2:]); err != nil {
		fmt.Fprintf(os.Stderr, "lapdogctl: %v\n", err)
		os.Exit(1)
	}
}

func run(cmd string, args []string) error {
	switch cmd {
	case "ingest":
		if len(args) != 2 {
			return fmt.Errorf("ingest takes a captures directory and a database path")
		}
		return ingest(args[0], args[1])

	case "summary":
		if len(args) != 1 {
			return fmt.Errorf("summary takes a database path")
		}
		return summary(args[0])

	case "import-brake-catalog":
		if len(args) != 2 {
			return fmt.Errorf("import-brake-catalog takes a catalog path and a database path")
		}
		return importBrakeCatalog(args[0], args[1])

	case "inspect":
		return inspectCapture(args)

	case "reclassify":
		if len(args) < 1 || len(args) > 2 {
			return fmt.Errorf("reclassify takes a database path and an optional captures directory")
		}
		s, err := store.Open(args[0])
		if err != nil {
			return err
		}
		defer s.Close()
		var n int
		if len(args) == 2 {
			n, err = s.ReclassifyFromCaptures(args[1])
		} else {
			n, err = s.Reclassify()
		}
		if err != nil {
			return err
		}
		fmt.Printf("reclassified %d session(s)\n", n)
		return nil

	case "serve":
		if len(args) < 1 || len(args) > 2 {
			return fmt.Errorf("serve takes a database path and an optional port")
		}
		port := config.DefaultPort
		if len(args) == 2 {
			p, err := strconv.Atoi(args[1])
			if err != nil {
				return fmt.Errorf("invalid port %q: %w", args[1], err)
			}
			port = p
		}
		return serve(args[0], port)

	case "version":
		fmt.Println(version.String())
		return nil

	default:
		fmt.Fprint(os.Stderr, usage)
		return fmt.Errorf("unknown command %q", cmd)
	}
}

func importBrakeCatalog(catalogPath, dbPath string) error {
	file, err := os.Open(catalogPath)
	if err != nil {
		return fmt.Errorf("open brake catalog: %w", err)
	}
	defer file.Close()
	catalog, err := store.DecodeBrakeCatalog(file)
	if err != nil {
		return err
	}
	st, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer st.Close()
	count, err := st.ImportBrakeCatalog(catalog)
	if err != nil {
		return err
	}
	fmt.Printf("Reconciled %d Brake-It scenarios into %s\n", count, dbPath)
	return nil
}

// ingest replays every capture in dir through a real collector into dbPath.
//
// This is the same code path the live application uses, with the replay source
// substituted for the shared-memory reader. Nothing about ingestion is bypassed.
func ingest(dir, dbPath string) error {
	paths, err := reindex.Discover(dir)
	if err != nil {
		return err
	}

	st, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer st.Close()

	start := time.Now()
	result, err := reindex.Run(context.Background(), paths, st, reindex.Options{
		OnProgress: func(p reindex.Progress) {
			if p.Processed > 0 && (p.Processed%50 == 0 || p.Processed == p.Total) {
				fmt.Printf("\r  %d/%d captures", p.Processed, p.Total)
			}
		},
	})
	if err != nil {
		return err
	}
	for _, failure := range result.Failures {
		fmt.Fprintf(os.Stderr, "  %s: %s\n", failure.File, failure.Error)
	}
	fmt.Printf("\n\nIngested %d captures in %s", result.Replayed, time.Since(start).Round(time.Millisecond))
	if result.Failed > 0 {
		fmt.Printf(" (%d failed)", result.Failed)
	}
	fmt.Println()
	return summaryOf(st)
}

// timeFromName recovers the start time a generated capture encodes in its
// filename, falling back to now when the name carries no timestamp.
func timeFromName(name string) time.Time {
	return reindex.TimeFromName(name, time.Now().UTC())
}

func summary(dbPath string) error {
	s, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer s.Close()
	return summaryOf(s)
}

// summaryOf prints what a database contains, using the same aggregation queries
// the dashboard reads through.
func summaryOf(s *store.Store) error {
	all := store.Filter{}

	totals, err := s.Totals(all)
	if err != nil {
		return err
	}
	fmt.Printf("\nDatabase: %s\n", s.Path())
	fmt.Printf("  sessions        %d\n", totals.Sessions)
	fmt.Printf("  laps completed  %d\n", totals.Laps)
	fmt.Printf("  driving         %.1f h\n", totals.DrivingHours)
	fmt.Printf("  in car          %.1f h\n", totals.InCarHours)
	fmt.Printf("  connected       %.1f h\n", totals.ConnectedHours)
	fmt.Printf("  utilisation     %.0f%%\n", totals.Utilisation*100)
	fmt.Printf("  incidents       %d (%.2f per driving hour)\n", totals.Incidents, totals.IncidentsPerHour)

	human, err := s.Totals(store.Filter{ExcludeAI: true})
	if err != nil {
		return err
	}
	fmt.Printf("  passes made     %d\n", human.PassesMade)
	fmt.Printf("  times passed    %d   (human races only; AI excluded)\n", human.TimesPassed)

	rows, err := s.Summary(all, "typecontext")
	if err != nil {
		return err
	}
	fmt.Println("\n  driving hours by session type and context")
	for _, r := range rows {
		fmt.Printf("    %-34s %7.1f h  %4d sessions\n", r.Key, r.DrivingHours, r.Sessions)
	}

	daily, err := s.Daily(all)
	if err != nil {
		return err
	}
	if len(daily) > 0 {
		fmt.Printf("\n  active days     %d, from %s to %s\n",
			len(daily), daily[0].Day, daily[len(daily)-1].Day)
	}

	facets, err := s.Facets()
	if err != nil {
		return err
	}
	fmt.Printf("  distinct tracks %d\n", len(facets.Tracks))
	fmt.Printf("  distinct cars   %d\n", len(facets.Cars))
	fmt.Printf("  leagues         %d\n", len(facets.Leagues))
	return nil
}

// idleStatus reports a collector that is not running.
//
// serve exists to browse an already-ingested database, so there is no live
// telemetry to report. Saying so plainly is better than fabricating a connected
// state the interface would then display.
type idleStatus struct{}

func (idleStatus) Status() collector.Status {
	return collector.Status{Connected: false, IntervalSeconds: 1}
}

// Live reports no frame, for the same reason Status reports no connection:
// serve browses an existing database rather than reading a simulator, so
// there is nothing live to hand back.
func (idleStatus) Live() collector.Live {
	return collector.Live{Status: collector.Status{Connected: false, IntervalSeconds: 1}}
}

// serve runs the API and the embedded interface over an existing database.
//
// It is the development counterpart to the tray application: same handlers, same
// embedded assets, no simulator and no tray. It is what makes the synthetic
// dataset browsable.
func serve(dbPath string, port int) error {
	st, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer st.Close()

	// Settings are read and written against a scratch file rather than the real
	// per-user config, so browsing a dataset cannot disturb an installed instance.
	cfgPath := dbPath + ".serve-config.json"
	cfgStore, err := config.NewStore(cfgPath)
	if err != nil {
		return err
	}

	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	srv := api.New(st, idleStatus{}, cfgStore, log)

	if err := summaryOf(st); err != nil {
		return err
	}
	fmt.Printf("\nServing http://127.0.0.1:%d — press Ctrl-C to stop\n", port)
	return srv.ListenAndServe(port)
}
