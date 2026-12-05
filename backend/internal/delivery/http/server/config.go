package server

import (
	"fmt"
	"time"

	"github.com/kelseyhightower/envconfig"
)

type Config struct {
	Port              int32         `envconfig:"PORT" default:"5051"`
	ReadHeaderTimeout time.Duration `envconfig:"READ_HEADER_TIMEOUT" default:"5s"`
	ReadTimeout       time.Duration `envconfig:"READ_TIMEOUT" default:"10s"`
	WriteTimeout      time.Duration `envconfig:"WRITE_TIMEOUT" default:"15s"`
	IdleTimeout       time.Duration `envconfig:"IDLE_TIMEOUT" default:"60s"`
}

func NewConfig() (Config, error) {
	var conf Config

	err := envconfig.Process("HTTP", &conf)
	if err != nil {
		return Config{}, fmt.Errorf(
			"process envconf: %w",
			err,
		)
	}

	return conf, nil
}

func NewConfigMust() Config {
	conf, err := NewConfig()
	if err != nil {
		panic(fmt.Errorf("get gRPC config: %w", err))
	}

	return conf
}
