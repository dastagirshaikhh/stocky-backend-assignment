package config

import (
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	DatabaseURL            string
	Port                   string
	PriceStaleAfterMinutes int
}

func Load() Config {
	_ = godotenv.Load()

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	priceStaleAfterMinutes := 120
	if raw := os.Getenv("PRICE_STALE_AFTER_MINUTES"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			priceStaleAfterMinutes = parsed
		}
	}

	return Config{
		DatabaseURL:            os.Getenv("DATABASE_URL"),
		Port:                   port,
		PriceStaleAfterMinutes: priceStaleAfterMinutes,
	}
}
