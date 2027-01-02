package config

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/joho/godotenv"
	"github.com/knadh/koanf/parsers/yaml"
	"github.com/knadh/koanf/providers/env"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/v2"
)

type Config struct {
	App struct {
		Name string `koanf:"name"`
	} `koanf:"app"`

	Server struct {
		Host string `koanf:"host"`
		Port int    `koanf:"port"`
	} `koanf:"server"`

	Database struct {
		Host     string `koanf:"host"`
		Port     int    `koanf:"port"`
		UserName string `koanf:"user"`
		Password string `koanf:"password"`
		Name     string `koanf:"name"`
	} `koanf:"database"`

	JWT struct {
		Secret            string `koanf:"secret"`
		Issuer            string `koanf:"issuer"`
		AccessExpiration  int64  `koanf:"access-expiration"`
		RefreshExpiration int64  `koanf:"refresh-expiration"`
	} `koanf:"jwt"`

	UserServiceURL string `koanf:"userserviceurl"`
	FrontendURL    string `koanf:"frontendurl"`
}

// findFile: Current aur parent directories mein file ka path dhundhta hai
func findFile(filename string) string {
	paths := []string{
		filename,
		filepath.Join("configs", filename),
		filepath.Join("resources", filename),
		filepath.Join("..", "..", filename),
		filepath.Join("..", "..", "configs", filename),
		filepath.Join("..", "..", "resources", filename),
	}

	for _, p := range paths {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return filename
}

// Step 1: .env file load karein aur active profile (APP_ENV) return karein
func loadEnvAndGetProfile() string {
	envPath := findFile(".env")
	if err := godotenv.Load(envPath); err != nil {
		log.Printf("Note: .env file not found at %s, using system environment variables", envPath)
	} else {
		log.Printf("Step 1: Loaded .env from %s", envPath)
	}

	profile := strings.TrimSpace(os.Getenv("APP_ENV"))
	if profile == "" {
		profile = "local"
	}
	log.Printf("Profile From Env is  %s", profile)
	return profile
}

// Step 2: Common base file (config.yml) load karein
func loadBaseConfig(k *koanf.Koanf) error {
	baseFile := findFile("config.yml")
	if err := k.Load(file.Provider(baseFile), yaml.Parser()); err != nil {
		return fmt.Errorf("failed to load base config (%s): %w", baseFile, err)
	}
	log.Printf("Step 2: Loaded base config from %s", baseFile)
	return nil
}

// Step 3: Profile-specific file (e.g., config-local.yml, config-prod.yml) merge karein
func loadProfileConfig(k *koanf.Koanf, profile string) error {
	profileFile := findFile(fmt.Sprintf("config-%s.yml", profile))
	if _, err := os.Stat(profileFile); err != nil {
		log.Printf("Step 3: No profile config found for [%s], skipping", profile)
		return nil
	}

	if err := k.Load(file.Provider(profileFile), yaml.Parser()); err != nil {
		return fmt.Errorf("failed to load profile config (%s): %w", profileFile, err)
	}
	log.Printf("Step 3: Merged profile config from %s", profileFile)
	return nil
}

// Step 4: Environment variables (APP_*) se values override karein
func loadEnvOverrides(k *koanf.Koanf) error {
	err := k.Load(env.Provider("APP_", ".", func(s string) string {
		key := strings.TrimPrefix(s, "APP_")
		key = strings.ToLower(key)
		return strings.ReplaceAll(key, "_", ".")
	}), nil)

	if err != nil {
		return fmt.Errorf("failed to load env overrides: %w", err)
	}
	log.Println("Step 4: Applied APP_* environment variable overrides")
	return nil
}

// LoadConfig: Sabhi steps ko sequence mein execute karta hai
func LoadConfig() (*Config, error) {
	k := koanf.New(".")
	// Step 1: Load .env & fetch APP_ENV
	profile := loadEnvAndGetProfile()

	// Step 2: Load common config.yml
	if err := loadBaseConfig(k); err != nil {
		return nil, err
	}

	// Step 3: Load profile-specific config-{APP_ENV}.yml
	if err := loadProfileConfig(k, profile); err != nil {
		return nil, err
	}

	// Step 4: Override with APP_* environment variables
	if err := loadEnvOverrides(k); err != nil {
		return nil, err
	}

	// Final Step: Struct mein unmarshal karein
	var cfg Config
	if err := k.Unmarshal("", &cfg); err != nil {
		return nil, fmt.Errorf("error unmarshaling config: %w", err)
	}

	// Support standard shared env vars (JWT_SECRET, JWT_ISSUER, FRONTEND_URL) when APP_* overrides are unset
	if os.Getenv("APP_JWT_SECRET") == "" {
		if secret := strings.TrimSpace(os.Getenv("JWT_SECRET")); secret != "" {
			cfg.JWT.Secret = secret
		}
	}
	if os.Getenv("APP_JWT_ISSUER") == "" {
		if issuer := strings.TrimSpace(os.Getenv("JWT_ISSUER")); issuer != "" {
			cfg.JWT.Issuer = issuer
		}
	}
	if os.Getenv("APP_FRONTEND_URL") == "" {
		if frontendURL := strings.TrimSpace(os.Getenv("FRONTEND_URL")); frontendURL != "" {
			cfg.FrontendURL = frontendURL
		}
	}

	log.Printf("Configuration ready [Active Profile: %s]", profile)
	return &cfg, nil
}

// ParseAllowedOrigins returns a normalized set of allowed frontend origins.
// Falls back to local dev origins when frontendurl is empty.
func ParseAllowedOrigins(frontendURL string) map[string]struct{} {
	allowed := make(map[string]struct{})
	for _, raw := range strings.Split(frontendURL, ",") {
		if trimmed := strings.TrimRight(strings.TrimSpace(raw), "/"); trimmed != "" {
			allowed[trimmed] = struct{}{}
		}
	}
	if len(allowed) == 0 {
		allowed["http://localhost:3000"] = struct{}{}
		allowed["http://localhost:5173"] = struct{}{}
	}
	return allowed
}
