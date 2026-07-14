package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	ServerPort           int
	EpochInterval        time.Duration
	MaxWorkers           int
	StalenessThreshold   time.Duration
	DatabaseURL          string
	RedisURL             string
	GitHubAppID          int64
	GitHubPrivateKeyPath string
	GitHubWebhookSecret  string
	TeamCityURL          string
	TeamCityToken        string
	SQSURL               string
	S3Bucket             string
	LogLevel             string
	LeaderLockTTL        time.Duration
	ConflictDepth        int
}

func Load() (*Config, error) {
	cfg := &Config{
		ServerPort:         8080,
		EpochInterval:      30 * time.Second,
		MaxWorkers:         10,
		StalenessThreshold: 36 * time.Hour,
		LogLevel:           "info",
		LeaderLockTTL:      60 * time.Second,
		ConflictDepth:      2,
	}

	if v := os.Getenv("SQ_SERVER_PORT"); v != "" {
		port, err := strconv.Atoi(v)
		if err != nil {
			return nil, fmt.Errorf("invalid SQ_SERVER_PORT: %w", err)
		}
		cfg.ServerPort = port
	}

	if v := os.Getenv("SQ_EPOCH_INTERVAL"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			return nil, fmt.Errorf("invalid SQ_EPOCH_INTERVAL: %w", err)
		}
		cfg.EpochInterval = d
	}

	if v := os.Getenv("SQ_MAX_WORKERS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return nil, fmt.Errorf("invalid SQ_MAX_WORKERS: %w", err)
		}
		cfg.MaxWorkers = n
	}

	if v := os.Getenv("SQ_LEADER_LOCK_TTL"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			return nil, fmt.Errorf("invalid SQ_LEADER_LOCK_TTL: %w", err)
		}
		cfg.LeaderLockTTL = d
	}

	if v := os.Getenv("SQ_STALENESS_THRESHOLD"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			return nil, fmt.Errorf("invalid SQ_STALENESS_THRESHOLD: %w", err)
		}
		cfg.StalenessThreshold = d
	}

	if v := os.Getenv("SQ_CONFLICT_DEPTH"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return nil, fmt.Errorf("invalid SQ_CONFLICT_DEPTH: %w", err)
		}
		cfg.ConflictDepth = n
	}

	if v := os.Getenv("SQ_LOG_LEVEL"); v != "" {
		cfg.LogLevel = v
	}

	cfg.DatabaseURL = os.Getenv("SQ_DATABASE_URL")
	cfg.RedisURL = os.Getenv("SQ_REDIS_URL")
	cfg.GitHubPrivateKeyPath = os.Getenv("SQ_GITHUB_PRIVATE_KEY_PATH")
	cfg.GitHubWebhookSecret = os.Getenv("SQ_GITHUB_WEBHOOK_SECRET")
	cfg.TeamCityURL = os.Getenv("SQ_TEAMCITY_URL")
	cfg.TeamCityToken = os.Getenv("SQ_TEAMCITY_TOKEN")
	cfg.SQSURL = os.Getenv("SQ_SQS_URL")
	cfg.S3Bucket = os.Getenv("SQ_S3_BUCKET")

	if v := os.Getenv("SQ_GITHUB_APP_ID"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid SQ_GITHUB_APP_ID: %w", err)
		}
		cfg.GitHubAppID = id
	}

	if err := cfg.validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

func (c *Config) validate() error {
	if c.DatabaseURL == "" {
		return fmt.Errorf("SQ_DATABASE_URL is required")
	}
	if c.RedisURL == "" {
		return fmt.Errorf("SQ_REDIS_URL is required")
	}
	return nil
}
