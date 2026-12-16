package config

import (
	"fmt"
	"os"
	"strconv"

	"go.yaml.in/yaml/v4"
)

type Config struct {
	HTTPAddr        string         `yaml:"http_addr"`
	GRPCAddr        string         `yaml:"grpc_addr"`
	BackendGRPCAddr string         `yaml:"backend_grpc_addr"`
	RedisAddr       string         `yaml:"redis_addr"`
	KafkaBroker     string         `yaml:"kafka_broker"`
	Database        DatabaseConfig `yaml:"database"`

	AnalyticsDatabase DatabaseConfig `yaml:"analytics_database"`
}

type DatabaseConfig struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	Username string `yaml:"username"`
	Password string `yaml:"password"`
	DBName   string `yaml:"name"`
	SSLMode  string `yaml:"ssl_mode"`
}

func (d DatabaseConfig) DSN() string {
	return fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=%s",
		d.Username, d.Password, d.Host, d.Port, d.DBName, d.SSLMode)
}

func LoadConfig(filename string) (*Config, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("decode config: %w", err)
	}
	for key, field := range map[string]*string{
		"HTTP_ADDR":         &cfg.HTTPAddr,
		"GRPC_ADDR":         &cfg.GRPCAddr,
		"BACKEND_GRPC_ADDR": &cfg.BackendGRPCAddr,
		"REDIS_ADDR":        &cfg.RedisAddr,
		"KAFKA_BROKER":      &cfg.KafkaBroker,
	} {
		if value, ok := os.LookupEnv(key); ok {
			*field = value
		}
	}

	applyDBEnv("DATABASE", &cfg.Database)
	applyDBEnv("ANALYTICS_DATABASE", &cfg.AnalyticsDatabase)
	return &cfg, nil
}

func applyDBEnv(prefix string, db *DatabaseConfig) {
	for key, field := range map[string]*string{
		"HOST":     &db.Host,
		"USERNAME": &db.Username,
		"PASSWORD": &db.Password,
		"NAME":     &db.DBName,
		"SSL_MODE": &db.SSLMode,
	} {
		if value, ok := os.LookupEnv(prefix + "_" + key); ok {
			*field = value
		}
	}
	if value, ok := os.LookupEnv(prefix + "_PORT"); ok {
		if port, err := strconv.Atoi(value); err == nil {
			db.Port = port
		}
	}
}
