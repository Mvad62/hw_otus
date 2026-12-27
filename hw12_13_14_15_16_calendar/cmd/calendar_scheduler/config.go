package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// Config is the root configuration of the scheduler process.
type Config struct {
	Logger    LoggerConf  `mapstructure:"logger"`
	Storage   StorageConf `mapstructure:"storage"`
	Queue     QueueConf   `mapstructure:"queue"`
	Scheduler SchedConf   `mapstructure:"scheduler"`
}

// LoggerConf configures the process logger.
type LoggerConf struct {
	Level  string `mapstructure:"level"`
	Output string `mapstructure:"output"`
}

// StorageConf selects and configures the calendar storage.
type StorageConf struct {
	Driver string  `mapstructure:"driver"`
	SQL    SQLConf `mapstructure:"sql"`
}

// SQLConf is the PostgreSQL DSN used when driver == "sql".
type SQLConf struct {
	DSN string `mapstructure:"dsn"`
}

// QueueConf configures the message queue connection and topology.
type QueueConf struct {
	URL        string `mapstructure:"url"`
	Exchange   string `mapstructure:"exchange"`
	Queue      string `mapstructure:"queue"`
	RoutingKey string `mapstructure:"routing_key"`
}

// SchedConf tunes the scheduler loop.
type SchedConf struct {
	ScanInterval string `mapstructure:"scan_interval"`
	Retain       string `mapstructure:"retain"`
}

// ScanInterval parses the scan period, defaulting to 1 minute.
func (c SchedConf) ScanIntervalOr(defaultVal time.Duration) time.Duration {
	if strings.TrimSpace(c.ScanInterval) == "" {
		return defaultVal
	}
	d, err := time.ParseDuration(c.ScanInterval)
	if err != nil || d <= 0 {
		return defaultVal
	}
	return d
}

// RetainOr parses the retention period, defaulting to one year.
func (c SchedConf) RetainOr(defaultVal time.Duration) time.Duration {
	if strings.TrimSpace(c.Retain) == "" {
		return defaultVal
	}
	d, err := time.ParseDuration(c.Retain)
	if err != nil || d <= 0 {
		return defaultVal
	}
	return d
}

// NewConfig reads the YAML configuration file at the given path.
func NewConfig(path string) (Config, error) {
	v := viper.New()
	v.SetConfigFile(path)
	v.SetConfigType("yaml")

	v.SetDefault("logger.level", "info")
	v.SetDefault("logger.output", "stdout")
	v.SetDefault("storage.driver", "sql")
	v.SetDefault("queue.exchange", "calendar.notifications")
	v.SetDefault("queue.queue", "calendar.notifications")
	v.SetDefault("queue.routing_key", "notification")
	v.SetDefault("scheduler.scan_interval", "1m")
	v.SetDefault("scheduler.retain", "8760h")

	if err := v.ReadInConfig(); err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return Config{}, fmt.Errorf("unmarshal config: %w", err)
	}
	if err := cfg.validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) validate() error {
	if c.Storage.Driver != "sql" {
		return fmt.Errorf("scheduler requires storage.driver %q, got %q", "sql", c.Storage.Driver)
	}
	if c.Storage.SQL.DSN == "" {
		return fmt.Errorf("storage.sql.dsn is required")
	}
	if strings.TrimSpace(c.Queue.URL) == "" {
		return fmt.Errorf("queue.url is required")
	}
	if strings.TrimSpace(c.Queue.Exchange) == "" {
		return fmt.Errorf("queue.exchange is required")
	}
	if strings.TrimSpace(c.Queue.Queue) == "" {
		return fmt.Errorf("queue.queue is required")
	}
	return nil
}
