package webtest

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"sbx-ui/internal/sbx"
)

func TestActivityFailureMapsToStatus(t *testing.T) {
	rec := get(t, mustServer(t, fakeRunner{err: &sbx.Error{Err: context.DeadlineExceeded}}), "/api/activity")

	if rec.Code != http.StatusGatewayTimeout {
		t.Fatalf("status = %d, want 504", rec.Code)
	}
	var got errorPayload
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Kind != "timeout" {
		t.Fatalf("kind = %q, want timeout", got.Kind)
	}
}

func TestPutSettingsRejectsOutOfRangeTimeout(t *testing.T) {
	rec := do(t, mustServer(t, fakeRunner{}), http.MethodPut, "/api/settings",
		`{"binary":"sbx","cloud":false,"timeoutSeconds":9999}`)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	var got errorPayload
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Kind != "invalid-settings" {
		t.Fatalf("kind = %q, want invalid-settings", got.Kind)
	}
}
