package util

import (
	"os"

	"github.com/joho/godotenv"
)

// LoadDotEnv loads .env from the current directory or the repo root. Existing environment variables are not overwritten.
func LoadDotEnv() {
	for _, p := range []string{".env", "go/.env"} {
		if _, err := os.Stat(p); err == nil {
			_ = godotenv.Load(p)
			return
		}
	}
}
