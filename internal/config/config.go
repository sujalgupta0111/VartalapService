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
		Server_HOST string `koanf:"host"`
		Server_Port int    `koanf:"port"`
	} `koanf:"server"`

	Database struct {
		DB_Host     string `koanf:"host"`
		DB_Port     int    `koanf:"port"`
		DB_UserName string `koanf:"user"`
		DB_Password string `koanf:"password"`
		DB_Name     string `koanf:"name"`
	} `koanf:"database"`
}

// findFile: Current folder aur parent folders (../../) mein file search karta hai
func findFile(filename string) string {
	paths := []string{
		filename,
		filepath.Join("configs", filename),
		filepath.Join("resources", filename),
		filepath.Join("..", "..", filename),
		filepath.Join("..", "..", "resources", filename),
	}

	for _, p := range paths {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return filename
}

func LoadConfig() (*Config, error) {
	// 1. .env file ko auto-path se load karein
	_ = godotenv.Load(findFile(".env"))
	profile := os.Getenv("APP_ENV")
	if profile == "" {
		profile = "local"
	}

	k := koanf.New(".")

	// 2. Base application.yml load karein
	baseFile := findFile("config.yml")
	if err := k.Load(file.Provider(baseFile), yaml.Parser()); err != nil {
		return nil, fmt.Errorf("error loading %s: %w", baseFile, err)
	}

	// 3. Profile YAML (e.g., application-local.yml) merge karein
	profileFile := findFile(fmt.Sprintf("config-%s.yml", profile))
	if _, err := os.Stat(profileFile); err == nil {
		if err := k.Load(file.Provider(profileFile), yaml.Parser()); err != nil {
			return nil, fmt.Errorf("error loading %s: %w", profileFile, err)
		}
	}

	// 4. Environment variables override (APP_DATABASE_HOST -> database.host)
	err := k.Load(env.Provider("APP_", ".", func(s string) string {
		key := strings.TrimPrefix(s, "APP_")
		key = strings.ToLower(key)
		return strings.ReplaceAll(key, "_", ".")
	}), nil)
	if err != nil {
		return nil, fmt.Errorf("error loading env variables: %w", err)
	}

	var cfg Config
	if err := k.Unmarshal("", &cfg); err != nil {
		return nil, fmt.Errorf("error unmarshaling config: %w", err)
	}

	log.Printf("Config loaded successfully [profile: %s] from %s", profile, baseFile)
	return &cfg, nil
}
