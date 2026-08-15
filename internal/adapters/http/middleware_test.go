package httpadapter

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLoggingRecordsMethodPathAndDuration(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&output, nil))
	handler := Logging(logger, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodDelete, "/api/v1/users/1", nil))

	for _, value := range []string{"method=DELETE", "path=/api/v1/users/1", "duration="} {
		if !strings.Contains(output.String(), value) {
			t.Errorf("log %q does not contain %q", output.String(), value)
		}
	}
}
