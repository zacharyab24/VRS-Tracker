package main

import (
	"encoding/json"
	"fmt"
	"net/http"
)

type Tournament struct {
	ID      int    `json:"id"`
	Round   string `json:"name"`
	SerieID int    `json:"serie_id"`

	League struct {
		Name string `json:"name"`
	} `json:"league"`

	Serie struct {
		Name     string `json:"name"`
		FullName string `json:"full_name"`
	} `json:"serie"`
}

func GetUpcomingPandaScoreTournaments(apiKey string) ([]Tournament, error) {
	// page[size]=100 so the full active set fits in one call — the finished-diff
	// treats any DB tournament missing from the active set as finished, so a
	// truncated page would wrongly mark the overflow as finished.
	return getPandaScoreTournaments(apiKey, "https://api.pandascore.co/csgo/tournaments/upcoming?filter[tier]&page[size]=100")
}

func GetRunningPandaScoreTournaments(apiKey string) ([]Tournament, error) {
	return getPandaScoreTournaments(apiKey, "https://api.pandascore.co/csgo/tournaments/running?filter[tier]&page[size]=100")
}

func getPandaScoreTournaments(apiKey, url string) ([]Tournament, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}

	req.Header.Add("accept", "application/json")
	req.Header.Add("authorization", "Bearer " + apiKey)

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %d from %s", res.StatusCode, url)
	}

	var tournaments []Tournament
	if err := json.NewDecoder(res.Body).Decode(&tournaments); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}
	return tournaments, nil
}

func (t Tournament) DisplayName() string {
	if t.Serie.Name != "" {
		return fmt.Sprintf("%s %s", t.League.Name, t.Serie.Name)
	}

	if t.Serie.FullName != "" {
		return fmt.Sprintf("%s %s", t.League.Name, t.Serie.FullName)
	}

	return t.League.Name
}
