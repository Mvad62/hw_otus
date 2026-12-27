package main

import (
	"fmt"
	"strings"

	"github.com/spf13/viper"
)

// Config is the root configuration of the sender process.
type Config struct {
	Logger LoggerConf `mapstructure:"logger"`
	Queue  QueueConf  `mapstructure:"queue"`
}

// LoggerConf configures the process logger.
type LoggerConf struct {
	Level  string `mapstructure:"level"`
	Output string `mapstructure:"output"`
}

// QueueConf configures the message queue connection and topology.
type QueueConf struct {
	URL        string `mapstructure:"url"`
	Exchange   string `mapstructure:"exchange"`
	Queue      string `mapstructure:"queue"`
	RoutingKey string `mapstructure:"routing_key"`
}

// NewConfig reads the YAML configuration file at the given path.
func NewConfig(path string) (Config, error) {
	v := viper.New()
	v.SetConfigFile(path)
	v.SetConfigType("yaml")

	v.SetDefault("logger.level", "info")
	v.SetDefault("logger.output", "stdout")
	v.SetDefault("queue.exchange", "calendar.notifications")
	v.SetDefault("queue.queue", "calendar.notifications")
	v.SetDefault("queue.routing_key", "notification")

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
	if strings.TrimSpace(c.Queue.URL) == "" {
		return fmt.Errorf("queue.url is required")
	}
	if strings.TrimSpace(c.Queue.Queue) == "" {
		return fmt.Errorf("queue.queue is required")
	}
	return nil
}
