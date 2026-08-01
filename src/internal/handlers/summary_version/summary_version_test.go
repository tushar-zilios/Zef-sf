package summaryversion

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestListHandler_MissingSummaryID(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/summary-versions", nil)
	w := httptest.NewRecorder()
	ListHandler(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}
