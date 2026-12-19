package config

import (
	"os"
	"path/filepath"

	"github.com/joho/godotenv"
	"github.com/spf13/viper"
)

type Config struct {
	NeonDSN         string
	FirestoreProj   string
	FirestoreCred   string
	OpenRouterKey   string
	OpenRouterModel string
}

func Load() (Config, error) {
	// .env first: current dir, parents, then executable dir
	_ = godotenv.Load()
	if _, err := os.Stat(".env"); err != nil {
		dir, _ := os.Getwd()
		for i := 0; i < 5 && dir != "" && dir != filepath.Dir(dir); i++ {
			candidate := filepath.Join(dir, ".env")
			if _, err := os.Stat(candidate); err == nil {
				_ = godotenv.Load(candidate)
				break
			}
			dir = filepath.Dir(dir)
		}
	}
	if _, err := os.Stat(".env"); err != nil {
		if exe, err := os.Executable(); err == nil {
			_ = godotenv.Load(filepath.Join(filepath.Dir(exe), ".env"))
		}
	}

	viper.AutomaticEnv()
	viper.SetDefault("OPENROUTER_MODEL", "openrouter/free")

	cfg := Config{
		NeonDSN:         firstEnv([]string{"NEON_DSN", "DATABASE_URL", "NEON_DATABASE_URL", "POSTGRES_DSN"}, "neon.dsn"),
		FirestoreProj:   firstEnv([]string{"FIRESTORE_PROJECT", "FIREBASE_PROJECT_ID", "GCP_PROJECT", "GOOGLE_CLOUD_PROJECT", "GCLOUD_PROJECT"}, "firestore.project"),
		FirestoreCred:   firstEnv([]string{"GOOGLE_APPLICATION_CREDENTIALS", "FIRESTORE_CREDENTIALS", "GCP_CREDENTIALS"}, "firestore.credentials"),
		OpenRouterKey:   firstEnv([]string{"OPENROUTER_API_KEY", "OPENROUTER_KEY"}, "openrouter.api_key"),
		OpenRouterModel: viper.GetString("OPENROUTER_MODEL"),
	}
	if cfg.OpenRouterModel == "" || cfg.OpenRouterModel == "anthropic/claude-3.5-sonnet" {
		cfg.OpenRouterModel = "openrouter/free"
	}
	return cfg, nil
}

func firstEnv(envs []string, key string) string {
	for _, e := range envs {
		if v := os.Getenv(e); v != "" {
			return v
		}
	}
	return viper.GetString(key)
}
