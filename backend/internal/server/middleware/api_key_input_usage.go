package middleware

import (
	"errors"
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/pkg/inputusage"
	"github.com/Wei-Shaw/sub2api/internal/pkg/requestmodel"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func prepareAPIKeyInputUsage(c *gin.Context, key *service.APIKey) bool {
	if key == nil || !key.InputUsageCorrectionEnabled || c.Request.Method != http.MethodPost {
		return true
	}
	path := strings.TrimRight(c.Request.URL.Path, "/")
	if !(strings.HasSuffix(path, "/messages") || strings.HasSuffix(path, "/chat/completions") || strings.HasSuffix(path, "/responses") || strings.HasSuffix(path, ":generateContent") || strings.HasSuffix(path, ":streamGenerateContent")) {
		return true
	}
	body, err := httputil.ReadRequestBodyWithPrealloc(c.Request)
	if err != nil {
		status := http.StatusBadRequest
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			status = http.StatusRequestEntityTooLarge
		}
		if strings.Contains(path, ":generateContent") || strings.Contains(path, ":streamGenerateContent") {
			abortWithGoogleError(c, status, "Failed to read request body")
		} else {
			AbortWithError(c, status, "INVALID_REQUEST_BODY", "Failed to read request body")
		}
		return false
	}
	requestmodel.ResetRequestBody(c.Request, body)
	ctx := inputusage.WithRequest(c.Request.Context(), key.ID, key.InputUsageAllowancePercent, body)
	c.Request = c.Request.WithContext(ctx)
	return true
}
