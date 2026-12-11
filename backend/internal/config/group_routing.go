package config

type GroupRoutingHealthConfig struct {
	WindowSeconds       float64 `mapstructure:"window_seconds"`
	WindowSamples       int     `mapstructure:"window_samples"`
	HalfLifeSeconds     float64 `mapstructure:"half_life_seconds"`
	MinSamples          int     `mapstructure:"min_samples"`
	PriorSeconds        float64 `mapstructure:"prior_seconds"`
	ConsecutiveFailures int     `mapstructure:"consecutive_failures"`
	FailureRate         float64 `mapstructure:"failure_rate"`
	CooldownSeconds     float64 `mapstructure:"cooldown_seconds"`
	MaxCooldownSeconds  float64 `mapstructure:"max_cooldown_seconds"`
	RecoverySuccesses   int     `mapstructure:"recovery_successes"`
}

func (c GroupRoutingHealthConfig) WithDefaults() GroupRoutingHealthConfig {
	if c.WindowSeconds <= 0 {
		c.WindowSeconds = 600
	}
	if c.WindowSamples <= 0 {
		c.WindowSamples = 50
	}
	if c.HalfLifeSeconds <= 0 {
		c.HalfLifeSeconds = 120
	}
	if c.MinSamples <= 0 {
		c.MinSamples = 10
	}
	if c.PriorSeconds <= 0 {
		c.PriorSeconds = 10
	}
	if c.ConsecutiveFailures <= 0 {
		c.ConsecutiveFailures = 3
	}
	if c.FailureRate <= 0 || c.FailureRate > 1 {
		c.FailureRate = .5
	}
	if c.CooldownSeconds <= 0 {
		c.CooldownSeconds = 30
	}
	if c.MaxCooldownSeconds <= 0 {
		c.MaxCooldownSeconds = 300
	}
	if c.RecoverySuccesses <= 0 {
		c.RecoverySuccesses = 2
	}
	return c
}
