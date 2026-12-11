package domain

// APIKeyGroupRouting configures per-key routing. An empty mode preserves legacy behavior.
type APIKeyGroupRouting struct {
	Mode    string                `json:"mode"`
	Members []APIKeyRoutingMember `json:"members"`
	Params  GroupRoutingParams    `json:"params,omitempty"`
}

// Pointer fields distinguish an omitted setting from an explicitly configured zero.
type GroupRoutingParams struct {
	FirstTokenTimeout *float64           `json:"first_token_timeout,omitempty"`
	TotalTimeout      *float64           `json:"total_timeout,omitempty"`
	Deadline          *float64           `json:"deadline,omitempty"`
	MaxSwitches       *int               `json:"max_switches,omitempty"`
	SpeedWeight       *float64           `json:"speed_weight,omitempty"`
	TTFTFloor         *float64           `json:"ttft_floor,omitempty"`
	RateFloor         *float64           `json:"rate_floor,omitempty"`
	HysteresisMargin  *float64           `json:"hysteresis_margin,omitempty"`
	TieBand           *float64           `json:"tie_band,omitempty"`
	TTFTCap           *float64           `json:"ttft_cap,omitempty"`
	ExplorationRatio  *float64           `json:"exploration_ratio,omitempty"`
	Keepalive         bool               `json:"keepalive"`
	ModelTimeouts     map[string]float64 `json:"model_timeouts,omitempty"`
}

func IsSmartRoutingMode(mode string) bool {
	return mode == "sequential" || mode == "cost" || mode == "speed" || mode == "balanced"
}

type APIKeyRoutingMember struct {
	GroupID  int64 `json:"group_id"`
	Priority int   `json:"priority"`
	Weight   int   `json:"weight"`
}
