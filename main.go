package main

import (
	"fmt"
	"log/slog"
	"os"
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))

	config, err := NewConfig()
	if err != nil {
		slog.Error("failed to load config", "err", err)
		os.Exit(1)
	}

	err = VRSStandings(config)
	if err != nil {
		slog.Error("failed to sync VRS standings", "err", err)
		os.Exit(1)
	}
	err = Tournaments(config)
	if err != nil {
		slog.Error("failed to sync tournaments", "err", err)
		os.Exit(1)
	}
}

// VRSStandings fetches the latest VRS standings from GitHub and syncs them to the database.
func VRSStandings(config Config) error {
	url, err := getRawUrl()
	if err != nil {
		slog.Error("failed to fetch standings URL from GitHub", "err", err)
		return fmt.Errorf("fetch standings URL: %w", err)
	}

	file, err := getRawFile(url)
	if err != nil {
		slog.Error("failed to download standings file", "url", url, "err", err)
		return fmt.Errorf("download standings file: %w", err)
	}

	standings := parseStandings(file)

	synced, err := SyncStandings(config, standings)
	if err != nil {
		slog.Error("failed to sync standings to database", "err", err)
		return fmt.Errorf("sync standings: %w", err)
	}

	if synced {
		slog.Info("standings synced", "count", len(standings))
	} else {
		slog.Info("standings up to date, skipping sync", "date", standings[0].StandingsDate)
	}
	return nil
}

// Tournaments fetches the active (upcoming + running) tournaments from PandaScore and
// syncs them to the database. Any tournaments that have dropped out of the active set
// are marked as finished.
func Tournaments(config Config) error {
	// Both fetches must succeed before we build the active set. If either fails we
	// bail out entirely — a partial set would make live tournaments look finished.
	upcoming, err := GetUpcomingPandaScoreTournaments(config.PandaScoreAPIKey)
	if err != nil {
		slog.Error("failed to fetch upcoming tournaments", "err", err)
		return fmt.Errorf("fetch upcoming tournaments: %w", err)
	}
	running, err := GetRunningPandaScoreTournaments(config.PandaScoreAPIKey)
	if err != nil {
		slog.Error("failed to fetch running tournaments", "err", err)
		return fmt.Errorf("fetch running tournaments: %w", err)
	}

	active := append(upcoming, running...)
	if err := SyncTournaments(config, active); err != nil {
		slog.Error("failed to sync tournaments", "err", err)
		return fmt.Errorf("sync tournaments: %w", err)
	}

	slog.Info("tournaments synced", "count", len(active), "upcoming", len(upcoming), "running", len(running))
	return nil
}
