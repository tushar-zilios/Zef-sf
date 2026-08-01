package summary

import (
	"context"
	"crypto/rand"
	"fmt"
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

func seedService(t *testing.T) *dbservice.Service {
	t.Helper()
	s, err := dbservice.Create(context.Background(), randomUUID(), "svc-for-summary", "", "", "", "")
	if err != nil {
		t.Fatalf("seedService: Create failed: %v", err)
	}
	t.Cleanup(func() {
		_ = dbservice.Delete(context.Background(), s.ServiceID)
	})
	return s
}

func TestCreateAndGetActiveSummary(t *testing.T) {
	requirePool(t)
	ctx := context.Background()
	s := seedService(t)

	created, err := Create(ctx, CreateParams{
		ServiceID: s.ServiceID,
		Content:   "first summary",
		Status:    "generated",
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if created.Version != 1 || created.Content != "first summary" {
		t.Fatalf("unexpected first summary: %+v", created)
	}

	got, err := GetActiveByService(ctx, s.ServiceID)
	if err != nil {
		t.Fatalf("GetActiveByService failed: %v", err)
	}
	if got.SummaryID != created.SummaryID {
		t.Fatalf("unexpected active summary: %+v", got)
	}
}

func TestCreate_RegenerateIncrementsVersion(t *testing.T) {
	requirePool(t)
	ctx := context.Background()
	s := seedService(t)

	first, err := Create(ctx, CreateParams{ServiceID: s.ServiceID, Content: "v1", Status: "generated"})
	if err != nil {
		t.Fatalf("Create v1 failed: %v", err)
	}

	second, err := Create(ctx, CreateParams{ServiceID: s.ServiceID, Content: "v2", Status: "generated", ChangeReason: "regenerated"})
	if err != nil {
		t.Fatalf("Create v2 failed: %v", err)
	}
	if second.Version != first.Version+1 {
		t.Fatalf("expected version to increment, got %d then %d", first.Version, second.Version)
	}
	if second.Content != "v2" {
		t.Fatalf("expected updated content, got %+v", second)
	}
}

func TestApproveSummary(t *testing.T) {
	requirePool(t)
	ctx := context.Background()
	s := seedService(t)

	created, err := Create(ctx, CreateParams{ServiceID: s.ServiceID, Content: "to approve", Status: "generated"})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	approved, err := Approve(ctx, created.SummaryID)
	if err != nil {
		t.Fatalf("Approve failed: %v", err)
	}
	if !approved.IsApproved || approved.Status != "approved" {
		t.Fatalf("expected approved summary, got %+v", approved)
	}
}

func TestGetActiveByService_NotFound(t *testing.T) {
	requirePool(t)
	_, err := GetActiveByService(context.Background(), randomUUID())
	if err == nil {
		t.Fatal("expected error for service with no summary")
	}
}
