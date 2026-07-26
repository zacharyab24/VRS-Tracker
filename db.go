package main

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// SyncStandings connects to PostgreSQL and replaces the standings if the fetched data
// is newer than what is stored. Returns true if a sync was performed, false if already
// up to date.
func SyncStandings(config Config, entries []VRSEntry) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, config.PostgresURI)
	if err != nil {
		return false, fmt.Errorf("connect: %w", err)
	}
	defer pool.Close()

	fetchedDate, err := time.Parse("2006_01_02", entries[0].StandingsDate)
	if err != nil {
		return false, fmt.Errorf("parse standings date %q: %w", entries[0].StandingsDate, err)
	}

	needed, err := syncNeeded(ctx, pool, fetchedDate)
	if err != nil {
		return false, err
	}
	if !needed {
		return false, nil
	}

	if err := deleteStandings(ctx, pool); err != nil {
		return false, err
	}
	if err := insertStandings(ctx, pool, entries, fetchedDate); err != nil {
		return false, err
	}
	return true, nil
}

// SyncTournaments upserts the active (upcoming + running) tournaments as not-finished,
// then marks any pandascore tournament that has dropped out of the active set as finished.
//
// The finished-sweep only runs when active is non-empty: an empty set almost always means
// a bad API response rather than "no tournaments exist", and sweeping on it would wrongly
// mark every row finished. Callers must ensure both PandaScore fetches succeeded before
// combining them into active — a failed fetch must not reach here as a short active set.
func SyncTournaments(config Config, active []Tournament) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, config.PostgresURI)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer pool.Close()

	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("SyncTournaments: begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	activeIDs := make([]string, 0, len(active))
	for _, t := range active {
		externalID := strconv.Itoa(t.ID)
		activeIDs = append(activeIDs, externalID)

		if _, err := tx.Exec(ctx, `
			INSERT INTO tournaments (external_id, source, name, round, series_id, is_finished)
			VALUES ($1, 'pandascore', $2, $3, $4, false)
			ON CONFLICT (source, external_id) DO UPDATE SET
				name      = EXCLUDED.name,
				round     = EXCLUDED.round,
				series_id = EXCLUDED.series_id
		`, externalID, t.DisplayName(), t.Round, strconv.Itoa(t.SerieID)); err != nil {
			return fmt.Errorf("SyncTournaments: upsert %q: %w", t.DisplayName(), err)
		}
	}

	if len(activeIDs) == 0 {
		return fmt.Errorf("SyncTournaments: empty active set, skipping finished-sweep")
	}

	if _, err := tx.Exec(ctx, `
		UPDATE tournaments
		   SET is_finished = true
		 WHERE source = 'pandascore'
		   AND is_finished = false
		   AND external_id <> ALL($1)
	`, activeIDs); err != nil {
		return fmt.Errorf("SyncTournaments: finished-sweep: %w", err)
	}

	return tx.Commit(ctx)
}

// syncNeeded returns true when the DB is empty, has an inconsistent state (multiple dates),
// or holds a different date than fetchedDate.
func syncNeeded(ctx context.Context, pool *pgxpool.Pool, fetchedDate time.Time) (bool, error) {
	var groupCount int
	var latestDate *time.Time
	err := pool.QueryRow(ctx, `
		SELECT COUNT(DISTINCT standings_date), MAX(standings_date) FROM team_rankings
	`).Scan(&groupCount, &latestDate)
	if err != nil {
		return false, fmt.Errorf("syncNeeded: %w", err)
	}

	switch groupCount {
	case 0:
		return true, nil
	case 1:
		return !latestDate.Truncate(24 * time.Hour).Equal(fetchedDate.Truncate(24 * time.Hour)), nil
	default:
		return true, nil // inconsistent state — resync
	}
}

// deleteStandings clears all team_rankings rows. The teams table is preserved
// since team identities have value beyond VRS data.
func deleteStandings(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, `DELETE FROM team_rankings`); err != nil {
		return fmt.Errorf("deleteStandings: %w", err)
	}
	return nil
}

// insertStandings upserts each team into the teams table then inserts their ranking.
func insertStandings(ctx context.Context, pool *pgxpool.Pool, entries []VRSEntry, standingsDate time.Time) error {
	now := time.Now()

	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("insertStandings: begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	for _, e := range entries {
		var teamID int
		err := tx.QueryRow(ctx, `
			INSERT INTO teams (canonical_name, source, external_id)
			VALUES ($1, 'vrs', $1)
			ON CONFLICT (source, external_id) DO UPDATE SET canonical_name = EXCLUDED.canonical_name
			RETURNING id
		`, e.TeamName).Scan(&teamID)
		if err != nil {
			return fmt.Errorf("insertStandings: upsert team %q: %w", e.TeamName, err)
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO team_rankings (team_id, standing, points, roster, standings_date, synced_at)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (team_id, standings_date) DO UPDATE SET
				standing   = EXCLUDED.standing,
				points     = EXCLUDED.points,
				roster     = EXCLUDED.roster,
				synced_at  = EXCLUDED.synced_at
		`, teamID, e.Standing, e.Points, e.Roster, standingsDate, now); err != nil {
			return fmt.Errorf("insertStandings: insert ranking for %q: %w", e.TeamName, err)
		}
	}

	return tx.Commit(ctx)
}
