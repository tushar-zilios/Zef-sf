package service

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"testing"

	"sf/src/internal/db"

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

// randomUUID returns a valid random UUIDv4 string, since project_id/service_id
// columns in this service are typed as UUID.
func randomUUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func TestCreateListUpdateDeleteService(t *testing.T) {
	requirePool(t)
	ctx := context.Background()
	projectID := randomUUID()

	s, err := Create(ctx, projectID, "my-service", "a description", "https://github.com/x/y", "backend", randomUUID())
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if s.ServiceID == "" || s.Name != "my-service" {
		t.Fatalf("unexpected created service: %+v", s)
	}

	list, err := ListByProject(ctx, projectID)
	if err != nil {
		t.Fatalf("ListByProject failed: %v", err)
	}
	if len(list) != 1 || list[0].ServiceID != s.ServiceID {
		t.Fatalf("expected exactly the created service, got %+v", list)
	}

	updated, err := Update(ctx, s.ServiceID, "renamed-service", "new desc", "https://github.com/x/z", "worker")
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	if updated.Name != "renamed-service" {
		t.Fatalf("update did not persist: %+v", updated)
	}

	if err := Delete(ctx, s.ServiceID); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	listAfter, err := ListByProject(ctx, projectID)
	if err != nil {
		t.Fatalf("ListByProject after delete failed: %v", err)
	}
	if len(listAfter) != 0 {
		t.Fatalf("expected no services after delete, got %+v", listAfter)
	}
}

func TestListByProject_Empty(t *testing.T) {
	requirePool(t)
	list, err := ListByProject(context.Background(), randomUUID())
	if err != nil {
		t.Fatalf("ListByProject failed: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("expected empty list for unseen project, got %+v", list)
	}
}
