package health_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Syferis-rm/eneba-interview/backend/internal/health"
	"github.com/Syferis-rm/eneba-interview/backend/internal/testdb"
)

type deadDB struct{}

func (deadDB) Ping(context.Context) error { return errors.New("connection refused") }

func TestHealthHandler(t *testing.T) {
	pool := testdb.New(t)

	tests := []struct {
		name       string
		db         health.Pinger
		wantStatus int
		wantBody   health.Response
	}{
		{"real database is reachable", pool, http.StatusOK, health.Response{Status: "ok", Database: "ok"}},
		{"database down", deadDB{}, http.StatusServiceUnavailable, health.Response{Status: "degraded", Database: "unreachable"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			health.Handler(tt.db)(rec, httptest.NewRequest(http.MethodGet, "/api/v1/healthz", nil))

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
				t.Errorf("content-type = %q", ct)
			}
			var got health.Response
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if got != tt.wantBody {
				t.Errorf("body = %+v, want %+v", got, tt.wantBody)
			}
		})
	}
}
