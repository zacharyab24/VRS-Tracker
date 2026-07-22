package main

import "fmt"

// func main() {
// 	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))

// 	config, err := NewConfig()
// 	if err != nil {
// 		slog.Error("failed to load config", "err", err)
// 		os.Exit(1)
// 	}

// 	url, err := getRawUrl()
// 	if err != nil {
// 		slog.Error("failed to fetch standings URL from GitHub", "err", err)
// 		os.Exit(1)
// 	}

// 	file, err := getRawFile(url)
// 	if err != nil {
// 		slog.Error("failed to download standings file", "url", url, "err", err)
// 		os.Exit(1)
// 	}

// 	standings := parseStandings(file)

// 	synced, err := SyncStandings(config, standings)
// 	if err != nil {
// 		slog.Error("failed to sync standings to database", "err", err)
// 		os.Exit(1)
// 	}

// 	if synced {
// 		slog.Info("standings synced", "count", len(standings))
// 	} else {
// 		slog.Info("standings up to date, skipping sync", "date", standings[0].StandingsDate)
// 	}
// }

func main() {
	config, err := NewConfig()
	if err != nil {
		fmt.Println("Error loading config:", err)
		return
	}

	// Both fetches must succeed before we build the active set. If either fails we
	// bail out entirely — a partial set would make live tournaments look finished.
	upcoming, err := GetUpcomingPandaScoreTournaments(config.PandaScoreAPIKey)
	if err != nil {
		fmt.Println("Error fetching upcoming tournaments:", err)
		return
	}
	running, err := GetRunningPandaScoreTournaments(config.PandaScoreAPIKey)
	if err != nil {
		fmt.Println("Error fetching running tournaments:", err)
		return
	}

	active := append(upcoming, running...)
	if err := SyncTournaments(config, active); err != nil {
		fmt.Println("Error syncing tournaments:", err)
		return
	}

	fmt.Printf("Synced %d active tournaments (%d upcoming, %d running)\n", len(active), len(upcoming), len(running))
}
