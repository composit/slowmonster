//go:build integrationTest

package tickets_test

import (
	"context"
	"os"
	"strconv"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

// connectTestPool wires database.Pool to the local dev Postgres using the same
// SLOWMOSRV_DB_* env vars the server reads (see dev/docker-compose.yml).
// Defaults match the dev compose stack. Skips the test if no host is reachable.
func connectTestPool(ctx context.Context, t *testing.T) {
	t.Helper()

	getenv := func(key, def string) string {
		if v := os.Getenv(key); v != "" {
			return v
		}
		return def
	}

	port, err := strconv.Atoi(getenv("SLOWMOSRV_DB_PORT", "5432"))
	if err != nil {
		t.Fatalf("bad SLOWMOSRV_DB_PORT: %v", err)
	}

	cfg := &database.Config{
		User:     getenv("SLOWMOSRV_DB_USER", "slowmonster"),
		Password: getenv("SLOWMOSRV_DB_PASSWORD", "slowmonster"),
		DBName:   getenv("SLOWMOSRV_DB_DBNAME", "slowmonster"),
		Host:     getenv("SLOWMOSRV_DB_HOST", "localhost"),
		Port:     port,
		SSLMode:  getenv("SLOWMOSRV_DB_SSLMODE", "disable"),
	}

	if errPool := database.SetPool(ctx, cfg); errPool != nil {
		t.Skipf("no dev database reachable (run `just dev`): %v", errPool)
	}
}

// devUserID returns the seeded "dev" user's UUID (see dev/seed.sql).
func devUserID(ctx context.Context, t *testing.T) uuid.UUID {
	t.Helper()

	var id uuid.UUID
	err := database.Pool.QueryRow(ctx, `SELECT id FROM users WHERE username = 'dev'`).Scan(&id)
	if err != nil {
		t.Skipf("dev user missing (run `just seed`): %v", err)
	}
	return id
}

func TestCountOpenChildren(t *testing.T) {
	ctx := context.Background()
	connectTestPool(ctx, t)
	userID := devUserID(ctx, t)

	// Parent A: 2 open children + 1 closed child. Parent B: 0 children.
	parentA, err := tickets.CreateTicket(ctx, userID, &tickets.Ticket{Description: "parent A"})
	if err != nil {
		t.Fatalf("create parent A: %v", err)
	}
	parentB, err := tickets.CreateTicket(ctx, userID, &tickets.Ticket{Description: "parent B"})
	if err != nil {
		t.Fatalf("create parent B: %v", err)
	}

	created := []uuid.UUID{parentA.ID, parentB.ID}
	t.Cleanup(func() {
		_, _ = database.Pool.Exec(ctx, `DELETE FROM tickets WHERE id = ANY(@ids)`, pgx.NamedArgs{"ids": created})
	})

	for i := 0; i < 2; i++ {
		child, errChild := tickets.CreateTicket(ctx, userID, &tickets.Ticket{
			Description: "open child",
			ParentID:    &parentA.ID,
		})
		if errChild != nil {
			t.Fatalf("create open child: %v", errChild)
		}
		created = append(created, child.ID)
	}

	closedChild, err := tickets.CreateTicket(ctx, userID, &tickets.Ticket{
		Description: "closed child",
		ParentID:    &parentA.ID,
	})
	if err != nil {
		t.Fatalf("create closed child: %v", err)
	}
	created = append(created, closedChild.ID)
	if _, err = database.Pool.Exec(ctx,
		`UPDATE tickets SET closed_at = now() WHERE id = @id`, pgx.NamedArgs{"id": closedChild.ID}); err != nil {
		t.Fatalf("close child: %v", err)
	}

	counts, err := tickets.CountOpenChildren(ctx, userID, []uuid.UUID{parentA.ID, parentB.ID})
	if err != nil {
		t.Fatalf("CountOpenChildren: %v", err)
	}

	if got := counts[parentA.ID]; got != 2 {
		t.Errorf("parent A count = %d, want 2 (closed child must not count)", got)
	}
	if _, ok := counts[parentB.ID]; ok {
		t.Errorf("parent B should be absent from map (0 children), got %d", counts[parentB.ID])
	}
}

func TestCountOpenChildren_EmptyInput(t *testing.T) {
	ctx := context.Background()

	counts, err := tickets.CountOpenChildren(ctx, uuid.New(), nil)
	if err != nil {
		t.Fatalf("CountOpenChildren(nil): %v", err)
	}
	if len(counts) != 0 {
		t.Errorf("empty input should yield empty map, got %d entries", len(counts))
	}
}
