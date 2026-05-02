package config

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/viper"
)

type Config struct {
	Log struct {
		Debug     bool   `mapstructure:"debug"`
		Level     string `mapstructure:"level"`
		Format    string `mapstructure:"format"` // json|text
		AddSource bool   `mapstructure:"add_source"`

		File struct {
			Enabled bool   `mapstructure:"enabled"`
			Path    string `mapstructure:"path"`
		} `mapstructure:"file"`
	} `mapstructure:"log"`

	Server struct {
		Host         string        `mapstructure:"host"`
		Port         int           `mapstructure:"port"`
		ReadTimeout  time.Duration `mapstructure:"read_timeout"`
		WriteTimeout time.Duration `mapstructure:"write_timeout"`
		IdleTimeout  time.Duration `mapstructure:"idle_timeout"`
	} `mapstructure:"server"`

	Postgres PostgresConfig `mapstructure:"postgres"`
}

type PostgresConfig struct {
	Host     string `mapstructure:"host"`
	Port     int    `mapstructure:"port"`
	User     string `mapstructure:"user"`
	Password string `mapstructure:"password"`
	DBName   string `mapstructure:"dbname"`
	SSLMode  string `mapstructure:"sslmode"`

	MaxConns        int           `mapstructure:"max_conns"`
	MinConns        int           `mapstructure:"min_conns"`
	MaxConnIdleTime time.Duration `mapstructure:"max_conn_idle_time"`
	MaxConnLifetime time.Duration `mapstructure:"max_conn_lifetime"`
}

func (p PostgresConfig) Dsn() string {
	// Example:
	// postgres://user:pass@localhost:5432/dbname?sslmode=disable
	return fmt.Sprintf(
		"postgres://%s:%s@%s:%d/%s?sslmode=%s",
		p.User,
		p.Password,
		p.Host,
		p.Port,
		p.DBName,
		p.SSLMode,
	)
}

func Load() (*Config, error) {
	v := viper.New()
	v.SetConfigName("config")
	v.SetConfigType("yaml")

	cwd, _ := os.Getwd()
	exe, _ := os.Executable()
	slog.Info("config debug info",
		slog.String("working_dir", cwd),
		slog.String("executable_path", exe),
	)

	v.AddConfigPath(".")
	v.AddConfigPath("./config")
	v.AddConfigPath(filepath.Join(filepath.Dir(exe), "config"))

	// ENV support
	v.AutomaticEnv()

	// ---- defaults: log
	v.SetDefault("log.debug", false)
	v.SetDefault("log.level", "info")
	v.SetDefault("log.format", "json")
	v.SetDefault("log.add_source", true)
	v.SetDefault("log.file.enabled", true)
	v.SetDefault("log.file.path", "app.log")

	// ---- defaults: server
	v.SetDefault("server.host", "0.0.0.0")
	v.SetDefault("server.port", 8080)
	v.SetDefault("server.read_timeout", "5s")
	v.SetDefault("server.write_timeout", "5s")
	v.SetDefault("server.idle_timeout", "30s")

	// ---- defaults: postgres
	v.SetDefault("postgres.host", "localhost")
	v.SetDefault("postgres.port", 5432)
	v.SetDefault("postgres.user", "postgres")
	v.SetDefault("postgres.password", "postgres")
	v.SetDefault("postgres.dbname", "geozone")
	v.SetDefault("postgres.sslmode", "disable")

	v.SetDefault("postgres.max_conns", 20)
	v.SetDefault("postgres.min_conns", 2)
	v.SetDefault("postgres.max_conn_idle_time", "5m")
	v.SetDefault("postgres.max_conn_lifetime", "30m")

	if err := v.ReadInConfig(); err != nil {
		slog.Warn("config file not found, using defaults",
			slog.String("error", err.Error()),
		)
	} else {
		slog.Info("config loaded", slog.String("path", v.ConfigFileUsed()))
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, err
	}

	// удобство: debug=true => level=debug
	if cfg.Log.Debug {
		cfg.Log.Level = "debug"
	}

	return &cfg, nil
}
