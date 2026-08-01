package comment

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
	s, err := dbservice.Create(context.Background(), randomUUID(), "svc-for-comments", "", "", "", "")
	if err != nil {
		t.Fatalf("seedService: Create failed: %v", err)
	}
	t.Cleanup(func() {
		_ = dbservice.Delete(context.Background(), s.ServiceID)
	})
	return s
}

func TestAddAndListComments(t *testing.T) {
	requirePool(t)
	ctx := context.Background()
	s := seedService(t)
	uid := randomUUID()

	c, err := Add(ctx, s.ServiceID, "hello world", &uid)
	if err != nil {
		t.Fatalf("Add failed: %v", err)
	}
	if c.CommentID == "" || c.Content != "hello world" {
		t.Fatalf("unexpected comment: %+v", c)
	}

	list, err := ListByService(ctx, s.ServiceID)
	if err != nil {
		t.Fatalf("ListByService failed: %v", err)
	}
	if len(list) != 1 || list[0].CommentID != c.CommentID {
		t.Fatalf("expected exactly the added comment, got %+v", list)
	}
}

func TestListByService_Empty(t *testing.T) {
	requirePool(t)
	list, err := ListByService(context.Background(), randomUUID())
	if err != nil {
		t.Fatalf("ListByService failed: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("expected empty slice, got %+v", list)
	}
}
