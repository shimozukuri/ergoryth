package email

import (
	"fmt"

	"github.com/kelseyhightower/envconfig"
)

type Config struct {
	Host     string `envconfig:"HOST" required:"true"`
	Port     string `envconfig:"PORT" required:"true"`
	Username string `envconfig:"USERNAME" required:"true"`
	Password string `envconfig:"PASSWORD" required:"true"`
	From     string `envconfig:"FROM" required:"true"`
	To       string `envconfig:"TO" required:"true"`
}

func NewConfig() (Config, error) {
	var conf Config

	if err := envconfig.Process("SMTP", &conf); err != nil {
		return Config{}, fmt.Errorf(
			"process envconfig: %w",
			err,
		)
	}

	return conf, nil
}

func NewConfigMust() Config {
	conf, err := NewConfig()
	if err != nil {
		panic(fmt.Errorf("get smtp config: %w", err))
	}

	return conf
}
