package main

import (
	"os"
	"path/filepath"

	"github.com/joho/godotenv"
)

// Config holds the connection parameters for the database.
type Config struct {
	PostgresURI      string
	PandaScoreAPIKey string
}

// NewConfig loads configuration from a .env file and returns a populated Config.
func NewConfig() (Config, error) {
	exe, err := os.Executable()
	if err != nil {
		return Config{}, err
	}
	if err := godotenv.Load(filepath.Join(filepath.Dir(exe), ".env")); err != nil {
		return Config{}, err
	}

	return Config{
		PostgresURI:      os.Getenv("POSTGRES_URI"),
		PandaScoreAPIKey: os.Getenv("PANDASCORE_API_KEY"),
	}, nil
}
