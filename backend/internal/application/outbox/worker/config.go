package worker

import (
	"fmt"
	"time"

	"github.com/kelseyhightower/envconfig"
)

type Config struct {
	BatchSize      int16         `envconfig:"BATCH_SIZE" default:"10"`
	PollInterval   time.Duration `envconfig:"POLL_INTERVAL" default:"5s"`
	Lease          time.Duration `envconfig:"LEASE" default:"5m"`
	SendTimeout    time.Duration `envconfig:"SEND_TIMEOUT" default:"15s"`
	MaxAttempts    int16         `envconfig:"MAX_ATTEMPTS" default:"5"`
	RetryBaseDelay time.Duration `envconfig:"RETRY_BASE_DELAY" default:"30s"`
	RetryMaxDelay  time.Duration `envconfig:"RETRY_MAX_DELAY" default:"30m"`
}

func NewConfig() (Config, error) {
	var conf Config

	if err := envconfig.Process("EMAIL_WORKER", &conf); err != nil {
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
		panic(fmt.Errorf("get email outbox worker config: %w", err))
	}

	return conf
}
