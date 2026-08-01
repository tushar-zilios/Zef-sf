package service

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"sf/src/internal/db"
	dbservice "sf/src/internal/db/service"

	"github.com/go-chi/chi/v5"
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

func TestListHandler_MissingProjectID(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/services", nil)
	w := httptest.NewRecorder()
	ListHandler(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestCreateHandler_MissingFields(t *testing.T) {
	body, _ := json.Marshal(map[string]string{"name": ""})
	req := httptest.NewRequest(http.MethodPost, "/services", bytes.NewReader(body))
	w := httptest.NewRecorder()
	CreateHandler(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestCreateAndListAndUpdateAndDeleteHandler(t *testing.T) {
	requirePool(t)

	projectID := "11111111-1111-4111-8111-111111111111"
	createBody, _ := json.Marshal(map[string]string{
		"project_id": projectID,
		"name":       "handler-service",
	})
	createReq := httptest.NewRequest(http.MethodPost, "/services", bytes.NewReader(createBody))
	createW := httptest.NewRecorder()
	CreateHandler(createW, createReq)
	if createW.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", createW.Code, createW.Body.String())
	}
	var created dbservice.Service
	if err := json.Unmarshal(createW.Body.Bytes(), &created); err != nil {
		t.Fatalf("failed to decode created service: %v", err)
	}

	listReq := httptest.NewRequest(http.MethodGet, "/services?project_id="+projectID, nil)
	listW := httptest.NewRecorder()
	ListHandler(listW, listReq)
	if listW.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", listW.Code)
	}

	updateBody, _ := json.Marshal(map[string]string{"name": "renamed"})
	updateReq := httptest.NewRequest(http.MethodPut, "/services/"+created.ServiceID, bytes.NewReader(updateBody))
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", created.ServiceID)
	updateReq = updateReq.WithContext(context.WithValue(updateReq.Context(), chi.RouteCtxKey, rctx))
	updateW := httptest.NewRecorder()
	UpdateHandler(updateW, updateReq)
	if updateW.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", updateW.Code, updateW.Body.String())
	}

	deleteReq := httptest.NewRequest(http.MethodDelete, "/services/"+created.ServiceID, nil)
	rctx2 := chi.NewRouteContext()
	rctx2.URLParams.Add("id", created.ServiceID)
	deleteReq = deleteReq.WithContext(context.WithValue(deleteReq.Context(), chi.RouteCtxKey, rctx2))
	deleteW := httptest.NewRecorder()
	DeleteHandler(deleteW, deleteReq)
	if deleteW.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", deleteW.Code, deleteW.Body.String())
	}
}
