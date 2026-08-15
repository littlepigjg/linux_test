package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"delay-scheduler/internal/model"
)

type Config struct {
	Port             int
	Host             string
	LogLevel         string
	ShutdownTimeout  time.Duration
	ScanInterval     time.Duration
	MaxWorkers       int
	QueueSize        int
	MaxHistorySize   int
	EnableDebug      bool
	Version          string
	ReadTimeout      time.Duration
	WriteTimeout     time.Duration
	IdleTimeout      time.Duration
	MaxHeaderBytes   int
	RateLimitEnabled bool
	RateLimitMax     int
	RateLimitWindow  time.Duration
	CORSEnabled      bool
	CORSAllowOrigin  string
	CORSAllowMethods string
}

func DefaultConfig() *Config {
	return &Config{
		Port:             8080,
		Host:             "0.0.0.0",
		LogLevel:         "info",
		ShutdownTimeout:  5 * time.Second,
		ScanInterval:     1 * time.Second,
		MaxWorkers:       10,
		QueueSize:        1000,
		MaxHistorySize:   100,
		EnableDebug:      false,
		Version:          "1.0.0",
		ReadTimeout:      30 * time.Second,
		WriteTimeout:     30 * time.Second,
		IdleTimeout:      60 * time.Second,
		MaxHeaderBytes:   1 << 20,
		RateLimitEnabled: false,
		RateLimitMax:     100,
		RateLimitWindow:  1 * time.Second,
		CORSEnabled:      false,
		CORSAllowOrigin:  "*",
		CORSAllowMethods:  "GET,POST,DELETE,OPTIONS",
	}
}

func LoadConfigFromEnv() (*Config, error) {
	cfg := DefaultConfig()

	if val := os.Getenv("SERVER_PORT"); val != "" {
		port, err := strconv.Atoi(val)
		if err != nil {
			return nil, fmt.Errorf("invalid SERVER_PORT: %s", val)
		}
		cfg.Port = port
	}

	if val := os.Getenv("SERVER_HOST"); val != "" {
		cfg.Host = val
	}

	if val := os.Getenv("LOG_LEVEL"); val != "" {
		cfg.LogLevel = val
	}

	if val := os.Getenv("SHUTDOWN_TIMEOUT"); val != "" {
		d, err := time.ParseDuration(val)
		if err != nil {
			return nil, fmt.Errorf("invalid SHUTDOWN_TIMEOUT: %s", val)
		}
		cfg.ShutdownTimeout = d
	}

	if val := os.Getenv("SCAN_INTERVAL"); val != "" {
		d, err := time.ParseDuration(val)
		if err != nil {
			return nil, fmt.Errorf("invalid SCAN_INTERVAL: %s", val)
		}
		cfg.ScanInterval = d
	}

	if val := os.Getenv("MAX_WORKERS"); val != "" {
		n, err := strconv.Atoi(val)
		if err != nil {
			return nil, fmt.Errorf("invalid MAX_WORKERS: %s", val)
		}
		cfg.MaxWorkers = n
	}

	if val := os.Getenv("QUEUE_SIZE"); val != "" {
		n, err := strconv.Atoi(val)
		if err != nil {
			return nil, fmt.Errorf("invalid QUEUE_SIZE: %s", val)
		}
		cfg.QueueSize = n
	}

	if val := os.Getenv("MAX_HISTORY_SIZE"); val != "" {
		n, err := strconv.Atoi(val)
		if err != nil {
			return nil, fmt.Errorf("invalid MAX_HISTORY_SIZE: %s", val)
		}
		cfg.MaxHistorySize = n
	}

	if val := os.Getenv("ENABLE_DEBUG"); val != "" {
		cfg.EnableDebug = strings.EqualFold(val, "true") || val == "1"
	}

	if val := os.Getenv("VERSION"); val != "" {
		cfg.Version = val
	}

	if val := os.Getenv("READ_TIMEOUT"); val != "" {
		d, err := time.ParseDuration(val)
		if err != nil {
			return nil, fmt.Errorf("invalid READ_TIMEOUT: %s", val)
		}
		cfg.ReadTimeout = d
	}

	if val := os.Getenv("WRITE_TIMEOUT"); val != "" {
		d, err := time.ParseDuration(val)
		if err != nil {
			return nil, fmt.Errorf("invalid WRITE_TIMEOUT: %s", val)
		}
		cfg.WriteTimeout = d
	}

	if val := os.Getenv("IDLE_TIMEOUT"); val != "" {
		d, err := time.ParseDuration(val)
		if err != nil {
			return nil, fmt.Errorf("invalid IDLE_TIMEOUT: %s", val)
		}
		cfg.IdleTimeout = d
	}

	if val := os.Getenv("MAX_HEADER_BYTES"); val != "" {
		n, err := strconv.Atoi(val)
		if err != nil {
			return nil, fmt.Errorf("invalid MAX_HEADER_BYTES: %s", val)
		}
		cfg.MaxHeaderBytes = n
	}

	if val := os.Getenv("RATE_LIMIT_ENABLED"); val != "" {
		cfg.RateLimitEnabled = strings.EqualFold(val, "true") || val == "1"
	}

	if val := os.Getenv("RATE_LIMIT_MAX"); val != "" {
		n, err := strconv.Atoi(val)
		if err != nil {
			return nil, fmt.Errorf("invalid RATE_LIMIT_MAX: %s", val)
		}
		cfg.RateLimitMax = n
	}

	if val := os.Getenv("RATE_LIMIT_WINDOW"); val != "" {
		d, err := time.ParseDuration(val)
		if err != nil {
			return nil, fmt.Errorf("invalid RATE_LIMIT_WINDOW: %s", val)
		}
		cfg.RateLimitWindow = d
	}

	if val := os.Getenv("CORS_ENABLED"); val != "" {
		cfg.CORSEnabled = strings.EqualFold(val, "true") || val == "1"
	}

	if val := os.Getenv("CORS_ALLOW_ORIGIN"); val != "" {
		cfg.CORSAllowOrigin = val
	}

	if val := os.Getenv("CORS_ALLOW_METHODS"); val != "" {
		cfg.CORSAllowMethods = val
	}

	return cfg, cfg.Validate()
}

func (c *Config) Validate() error {
	if c.Port <= 0 || c.Port > 65535 {
		return fmt.Errorf("invalid port: %d, must be between 1 and 65535", c.Port)
	}

	if c.Host == "" {
		return fmt.Errorf("host cannot be empty")
	}

	if c.LogLevel != "debug" && c.LogLevel != "info" && c.LogLevel != "warn" && c.LogLevel != "error" {
		return fmt.Errorf("invalid log level: %s", c.LogLevel)
	}

	if c.ShutdownTimeout <= 0 {
		return fmt.Errorf("shutdown timeout must be positive")
	}

	if c.ScanInterval <= 0 {
		return fmt.Errorf("scan interval must be positive")
	}

	if c.MaxWorkers <= 0 {
		return fmt.Errorf("max workers must be positive")
	}

	if c.QueueSize <= 0 {
		return fmt.Errorf("queue size must be positive")
	}

	if c.MaxHistorySize <= 0 {
		return fmt.Errorf("max history size must be positive")
	}

	if c.ReadTimeout <= 0 {
		return fmt.Errorf("read timeout must be positive")
	}

	if c.WriteTimeout <= 0 {
		return fmt.Errorf("write timeout must be positive")
	}

	if c.IdleTimeout <= 0 {
		return fmt.Errorf("idle timeout must be positive")
	}

	if c.MaxHeaderBytes <= 0 {
		return fmt.Errorf("max header bytes must be positive")
	}

	if c.RateLimitMax <= 0 {
		return fmt.Errorf("rate limit max must be positive")
	}

	if c.RateLimitWindow <= 0 {
		return fmt.Errorf("rate limit window must be positive")
	}

	return nil
}

func (c *Config) SchedulerConfig() *model.SchedulerConfig {
	return &model.SchedulerConfig{
		ScanInterval: c.ScanInterval,
		MaxWorkers:   c.MaxWorkers,
		QueueSize:    c.QueueSize,
	}
}

func (c *Config) Address() string {
	return fmt.Sprintf("%s:%d", c.Host, c.Port)
}

func (c *Config) SetPort(port int) error {
	if port <= 0 || port > 65535 {
		return fmt.Errorf("invalid port: %d", port)
	}
	c.Port = port
	return nil
}

func (c *Config) SetLogLevel(level string) error {
	validLevels := map[string]bool{"debug": true, "info": true, "warn": true, "error": true}
	if !validLevels[strings.ToLower(level)] {
		return fmt.Errorf("invalid log level: %s", level)
	}
	c.LogLevel = strings.ToLower(level)
	return nil
}

func (c *Config) SetScanInterval(interval time.Duration) error {
	if interval <= 0 {
		return fmt.Errorf("scan interval must be positive")
	}
	c.ScanInterval = interval
	return nil
}

func (c *Config) SetMaxWorkers(workers int) error {
	if workers <= 0 {
		return fmt.Errorf("max workers must be positive")
	}
	c.MaxWorkers = workers
	return nil
}

func (c *Config) SetQueueSize(size int) error {
	if size <= 0 {
		return fmt.Errorf("queue size must be positive")
	}
	c.QueueSize = size
	return nil
}

func (c *Config) SetShutdownTimeout(timeout time.Duration) error {
	if timeout <= 0 {
		return fmt.Errorf("shutdown timeout must be positive")
	}
	c.ShutdownTimeout = timeout
	return nil
}

func (c *Config) String() string {
	return fmt.Sprintf("Config{Port: %d, Host: %s, LogLevel: %s, Version: %s}",
		c.Port, c.Host, c.LogLevel, c.Version)
}
