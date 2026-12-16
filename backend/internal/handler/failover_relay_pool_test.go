package handler

import (
	"context"
	"net/http"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestRelay503DoesNotReopenExhaustedAccounts(t *testing.T) {
	for _, platform := range []string{service.PlatformAnthropic, service.PlatformOpenAI, service.PlatformGemini, ""} {
		t.Run(platform, func(t *testing.T) {
			fs := NewFailoverState(10, false)
			action := fs.HandleFailoverError(context.Background(), &mockTempUnscheduler{}, 43960, platform, 3,
				newTestFailoverErr(http.StatusServiceUnavailable, false, false))
			require.Equal(t, FailoverContinue, action, "other accounts must still be tried")
			require.Equal(t, platform, fs.LastFailoverPlatform)
			require.Equal(t, FailoverExhausted, fs.HandleSelectionExhausted(context.Background()))
			require.Contains(t, fs.FailedAccountIDs, int64(43960), "do not reselect the failed relay")
			require.Equal(t, 1, fs.SwitchCount)
		})
	}
}
