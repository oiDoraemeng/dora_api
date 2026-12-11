package repository

import (
	"encoding/json"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

func marshalRoutingTrace(trace *service.GroupRoutingTrace) any {
	if trace == nil {
		return nil
	}
	raw, err := json.Marshal(trace)
	if err != nil {
		return nil
	}
	return string(raw)
}
func unmarshalRoutingTrace(raw string) *service.GroupRoutingTrace {
	if raw == "" {
		return nil
	}
	var trace service.GroupRoutingTrace
	if json.Unmarshal([]byte(raw), &trace) != nil {
		return nil
	}
	return &trace
}
