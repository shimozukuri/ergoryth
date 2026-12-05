package server

import (
	"fmt"

	"github.com/kelseyhightower/envconfig"
)

type Config struct {
	Port int32 `envconfig:"PORT" default:"50051"`
}

func NewConfig() (Config, error) {
	var conf Config

	err := envconfig.Process("GRPC", &conf)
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
