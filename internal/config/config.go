package config

import "github.com/caarlos0/env/v11"

type Config struct {
	HTTP HTTPConfig
	DB   DBConfig
	Log  LogConfig
}

type HTTPConfig struct {
	Port int `env:"HTTP_PORT" envDefault:"8080"`
}

type DBConfig struct {
	URL string `env:"DATABASE_URL,required"`
}

type LogConfig struct {
	Level string `env:"LOG_LEVEL" envDefault:"info"`
}

func Load() (Config, error) {
	var cfg Config
	if err := env.Parse(&cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}
