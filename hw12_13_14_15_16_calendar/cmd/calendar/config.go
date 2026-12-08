package main

import (
	"fmt"
	"strings"

	"github.com/spf13/viper"
)

// Config — корневая структура конфигурации сервиса «Календарь».
// Заполняется из YAML-файла, путь к которому передаётся флагом --config.
type Config struct {
	Logger  LoggerConf  `mapstructure:"logger"`
	HTTP    HTTPConf    `mapstructure:"http"`
	Storage StorageConf `mapstructure:"storage"`
}

// LoggerConf — параметры логгера.
type LoggerConf struct {
	Level  string `mapstructure:"level"`
	Output string `mapstructure:"output"`
}

// HTTPConf — параметры встроенного HTTP-сервера.
type HTTPConf struct {
	Host string `mapstructure:"host"`
	Port string `mapstructure:"port"`
}

// Address возвращает строку "host:port" в формате, пригодном для http.Server.Addr.
func (h HTTPConf) Address() string {
	return strings.TrimSuffix(h.Host, ":") + ":" + strings.TrimPrefix(h.Port, ":")
}

// StorageConf — выбор и параметры реализации хранилища.
type StorageConf struct {
	Driver string  `mapstructure:"driver"`
	SQL    SQLConf `mapstructure:"sql"`
}

// SQLConf — настройки подключения к СУБД, используемые sql-реализацией.
type SQLConf struct {
	DSN string `mapstructure:"dsn"`
}

// NewConfig читает YAML-файл конфигурации по указанному пути и возвращает
// заполненный Config. Применяет значения по умолчанию для незаполненных полей
// и валидирует обязательные настройки.
func NewConfig(path string) (Config, error) {
	v := viper.New()
	v.SetConfigFile(path)
	v.SetConfigType("yaml")

	// Значения по умолчанию — чтобы минимальный конфиг всё равно запускал сервис.
	v.SetDefault("logger.level", "info")
	v.SetDefault("logger.output", "./calendar.log")
	v.SetDefault("http.host", "0.0.0.0")
	v.SetDefault("http.port", "8080")
	v.SetDefault("storage.driver", "memory")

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
	driver := c.Storage.Driver
	if driver != "memory" && driver != "sql" {
		return fmt.Errorf("unsupported storage driver %q (want memory or sql)", driver)
	}
	if driver == "sql" && c.Storage.SQL.DSN == "" {
		return fmt.Errorf("storage.sql.dsn is required when driver is %q", driver)
	}
	if c.HTTP.Port == "" {
		return fmt.Errorf("http.port is required")
	}
	return nil
}
