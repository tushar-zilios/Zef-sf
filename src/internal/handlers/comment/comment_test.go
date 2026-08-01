package comment

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"sf/src/internal/db"
	dbservice "sf/src/internal/db/service"

	"github.com/joho/godotenv"
)

func TestMain(m *testing.M) {
	_ = godotenv.Load("../../../../.env")
	if os.Getenv("RUN_DB_TESTS") != "1" {
		os.Exit(0)
	}
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		os.Exit(0)
	}
	if _, err := db.InitDB(context.Background(), dbURL); err != nil {
		os.Exit(0)
	}
	code := m.Run()
	db.CloseDB()
	os.Exit(code)
}

func requirePool(t *testing.T) {
	t.Helper()
	if !db.PoolReady() {
		t.Skip("DATABASE_URL not set; skipping DB test")
	}
}

func randomUUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func TestAddHandler_MissingFields(t *testing.T) {
	body, _ := json.Marshal(map[string]string{"service_id": ""})
	req := httptest.NewRequest(http.MethodPost, "/summary-comments", bytes.NewReader(body))
	w := httptest.NewRecorder()
	AddHandler(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestListHandler_MissingServiceID(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/summary-comments", nil)
	w := httptest.NewRecorder()
	ListHandler(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestAddAndListHandler(t *testing.T) {
	requirePool(t)
	s, err := dbservice.Create(context.Background(), randomUUID(), "svc-for-comment-handler", "", "", "", "")
	if err != nil {
		t.Fatalf("seed service failed: %v", err)
	}
	t.Cleanup(func() {
		_ = dbservice.Delete(context.Background(), s.ServiceID)
	})

	addBody, _ := json.Marshal(map[string]string{"service_id": s.ServiceID, "content": "a comment"})
	addReq := httptest.NewRequest(http.MethodPost, "/summary-comments", bytes.NewReader(addBody))
	addW := httptest.NewRecorder()
	AddHandler(addW, addReq)
	if addW.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", addW.Code, addW.Body.String())
	}

	listReq := httptest.NewRequest(http.MethodGet, "/summary-comments?service_id="+s.ServiceID, nil)
	listW := httptest.NewRecorder()
	ListHandler(listW, listReq)
	if listW.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", listW.Code)
	}
	var comments []map[string]interface{}
	if err := json.Unmarshal(listW.Body.Bytes(), &comments); err != nil {
		t.Fatalf("failed to decode comments: %v", err)
	}
	if len(comments) != 1 {
		t.Fatalf("expected exactly one comment, got %+v", comments)
	}
}
