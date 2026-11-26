package admin

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestAdminAPIKeyHandler_InputUsagePolicy(t *testing.T) {
	service := newStubAdminService()
	router := setupAPIKeyHandler(service)
	for _, body := range []string{`{"input_usage_correction_enabled":true,"input_usage_allowance_percent":100}`, `{"input_usage_correction_enabled":false,"input_usage_allowance_percent":0}`} {
		req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/api-keys/10", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		require.Equal(t, http.StatusOK, response.Code)
		require.Equal(t, gjson.Get(body, "input_usage_correction_enabled").Bool(), gjson.GetBytes(response.Body.Bytes(), "data.api_key.input_usage_correction_enabled").Bool())
		require.Equal(t, gjson.Get(body, "input_usage_allowance_percent").Int(), gjson.GetBytes(response.Body.Bytes(), "data.api_key.input_usage_allowance_percent").Int())
	}
	for _, body := range []string{`{"input_usage_allowance_percent":-1}`, `{"input_usage_allowance_percent":10001}`, `{"input_usage_allowance_percent":1.5}`} {
		req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/api-keys/10", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		require.Equal(t, http.StatusBadRequest, response.Code)
	}
}
