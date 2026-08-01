package summaryversion

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"testing"

	"sf/src/internal/db"
	dbservice "sf/src/internal/db/service"
	dbsummary "sf/src/internal/db/summary"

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

func seedSummary(t *testing.T) *dbsummary.Summary {
	t.Helper()
	ctx := context.Background()
	s, err := dbservice.Create(ctx, randomUUID(), "svc-for-summary-version", "", "", "", "")
	if err != nil {
		t.Fatalf("seedSummary: service Create failed: %v", err)
	}
	t.Cleanup(func() {
		_ = dbservice.Delete(context.Background(), s.ServiceID)
	})
	sm, err := dbsummary.Create(ctx, dbsummary.CreateParams{ServiceID: s.ServiceID, Content: "base", Status: "generated"})
	if err != nil {
		t.Fatalf("seedSummary: summary Create failed: %v", err)
	}
	return sm
}

func TestCreateAndListSummaryVersions(t *testing.T) {
	requirePool(t)
	ctx := context.Background()
	sm := seedSummary(t)

	v, err := Create(ctx, CreateParams{
		SummaryID:    sm.SummaryID,
		Content:      "archived content",
		Version:      1,
		ChangeReason: "regenerated",
		Model:        "gemini",
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if v.SummaryVersionID == "" || v.Content != "archived content" {
		t.Fatalf("unexpected version: %+v", v)
	}

	list, err := ListBySummary(ctx, sm.SummaryID)
	if err != nil {
		t.Fatalf("ListBySummary failed: %v", err)
	}
	if len(list) != 1 || list[0].SummaryVersionID != v.SummaryVersionID {
		t.Fatalf("expected exactly the created version, got %+v", list)
	}
}

func TestListBySummary_Empty(t *testing.T) {
	requirePool(t)
	list, err := ListBySummary(context.Background(), randomUUID())
	if err != nil {
		t.Fatalf("ListBySummary failed: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("expected empty slice, got %+v", list)
	}
}
