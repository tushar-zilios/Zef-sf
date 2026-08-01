package apiendpoint

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// GenerateHandler calls out to Gemini and the database when validation passes;
// exercising that path is out of scope for unit tests (external API + infra).
// We only verify the request-validation guard clauses here.

func TestGetHandler_MissingServiceID(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api-endpoints", nil)
	w := httptest.NewRecorder()
	GetHandler(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestGenerateHandler_MissingServiceID(t *testing.T) {
	body, _ := json.Marshal(map[string]string{"service_id": ""})
	req := httptest.NewRequest(http.MethodPost, "/api-endpoints/generate", bytes.NewReader(body))
	w := httptest.NewRecorder()
	GenerateHandler(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestListVersionsHandler_MissingID(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api-endpoint-versions", nil)
	w := httptest.NewRecorder()
	ListVersionsHandler(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}
