package codingconvention

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// GenerateHandler calls out to Gemini and the database when validation passes;
// exercising that path is out of scope for unit tests (external API + infra).

func TestGetHandler_MissingProjectID(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/coding-conventions", nil)
	w := httptest.NewRecorder()
	GetHandler(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestGenerateHandler_MissingProjectID(t *testing.T) {
	body, _ := json.Marshal(map[string]string{"project_id": ""})
	req := httptest.NewRequest(http.MethodPost, "/coding-conventions/generate", bytes.NewReader(body))
	w := httptest.NewRecorder()
	GenerateHandler(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestListVersionsHandler_MissingID(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/coding-convention-versions", nil)
	w := httptest.NewRecorder()
	ListVersionsHandler(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}
