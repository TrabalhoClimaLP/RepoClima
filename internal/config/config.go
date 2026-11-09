package config

import (
	"os"
	"path/filepath"

	"github.com/TrabalhoClimaLP/RepoClima/internal/domain"
)

// BrasiliaPlaces is presentation data; services accept coordinates worldwide.
func BrasiliaPlaces() []domain.Place {
	return []domain.Place{
		{Name: "Rodoviária do Plano Piloto", Position: domain.Coordinate{Lat: -15.7939, Lon: -47.8828}},
		{Name: "Esplanada dos Ministérios", Position: domain.Coordinate{Lat: -15.7990, Lon: -47.8640}},
		{Name: "Praça dos Três Poderes", Position: domain.Coordinate{Lat: -15.8007, Lon: -47.8616}},
		{Name: "Universidade de Brasília", Position: domain.Coordinate{Lat: -15.7632, Lon: -47.8694}},
		{Name: "Parque da Cidade", Position: domain.Coordinate{Lat: -15.8032, Lon: -47.9084}},
	}
}

func DataDir() (string, error) {
	if value := os.Getenv("REPOCLIMA_DATA_DIR"); value != "" {
		return value, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "RepoClima"), nil
}

func CacheDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "RepoClima", "tiles"), nil
}

func EnvOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
