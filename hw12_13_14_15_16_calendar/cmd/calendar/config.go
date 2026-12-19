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
	GRPC    GRPCConf    `mapstructure:"grpc"`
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
	return netAddress(h.Host, h.Port)
}

// GRPCConf — параметры gRPC-сервера. Хост и порт отдельны от HTTP, потому что
// оба сервера запускаются одновременно (ДЗ13).
type GRPCConf struct {
	Host string `mapstructure:"host"`
	Port string `mapstructure:"port"`
}

// Address возвращает строку "host:port" для net.Listen.
func (g GRPCConf) Address() string {
	return netAddress(g.Host, g.Port)
}

// netAddress склеивает хост и порт, не завися от того, написал ли пользователь
// ведущее двоеточие в конфиге.
func netAddress(host, port string) string {
	return strings.TrimSuffix(host, ":") + ":" + strings.TrimPrefix(port, ":")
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
	v.SetDefault("grpc.host", "0.0.0.0")
	v.SetDefault("grpc.port", "8090")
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
	if c.GRPC.Port == "" {
		return fmt.Errorf("grpc.port is required")
	}
	return nil
}
