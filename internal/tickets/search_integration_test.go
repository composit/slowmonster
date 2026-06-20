//go:build integrationTest

package tickets_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

// setupSearchDB connects database.Pool to the dev DB named by
// SLOWMONSTER_TEST_DATABASE_URL (e.g.
// "postgres://slowmonster:slowmonster@localhost:5432/slowmonster?sslmode=disable").
// The DB is expected to already have migrations applied (just dev runs them).
func setupSearchDB(ctx context.Context, t *testing.T) {
	t.Helper()

	dsn := os.Getenv("SLOWMONSTER_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("SLOWMONSTER_TEST_DATABASE_URL not set; skipping DB integration test")
	}

	if err := database.SetPoolFromURL(ctx, dsn); err != nil {
		t.Fatalf("connecting to test db: %v", err)
	}
}

func TestSearchTickets(t *testing.T) {
	ctx := context.Background()
	setupSearchDB(ctx, t)

	userID := uuid.New()
	const token = "zqxwidget"

	openDesc, err := tickets.CreateTicket(ctx, userID, &tickets.Ticket{
		Description: "running the " + token + " deployment",
		Notes:       "",
	})
	if err != nil {
		t.Fatalf("create open desc ticket: %v", err)
	}

	openNotes, err := tickets.CreateTicket(ctx, userID, &tickets.Ticket{
		Description: "unrelated title",
		Notes:       "a note mentioning " + token,
	})
	if err != nil {
		t.Fatalf("create open notes ticket: %v", err)
	}

	closed, err := tickets.CreateTicket(ctx, userID, &tickets.Ticket{
		Description: "closed " + token + " ticket",
		Notes:       "",
	})
	if err != nil {
		t.Fatalf("create closed ticket: %v", err)
	}

	// No CloseTicket helper exists; update closed_at directly in the DB.
	_, err = database.Pool.Exec(ctx,
		"UPDATE tickets SET closed_at = now() WHERE id = @id AND user_id = @user_id",
		pgx.NamedArgs{"id": closed.ID, "user_id": userID},
	)
	if err != nil {
		t.Fatalf("close ticket: %v", err)
	}

	results, err := tickets.SearchTickets(ctx, userID, token, 50)
	if err != nil {
		t.Fatalf("SearchTickets: %v", err)
	}

	ids := map[uuid.UUID]bool{}
	for _, r := range results {
		ids[r.Ticket.ID] = true
	}
	if !ids[openDesc.ID] {
		t.Errorf("expected open description match %s in results", openDesc.ID)
	}
	if !ids[openNotes.ID] {
		t.Errorf("expected notes-only match %s in results", openNotes.ID)
	}
	if ids[closed.ID] {
		t.Errorf("closed ticket %s must be excluded", closed.ID)
	}

	rank := map[uuid.UUID]int{}
	for i, r := range results {
		rank[r.Ticket.ID] = i
	}
	if rank[openDesc.ID] > rank[openNotes.ID] {
		t.Errorf("description match should rank >= notes-only match: desc idx %d notes idx %d",
			rank[openDesc.ID], rank[openNotes.ID])
	}

	var descRes *tickets.SearchResult
	for i := range results {
		if results[i].Ticket.ID == openDesc.ID {
			descRes = &results[i]
		}
	}
	if descRes == nil {
		t.Fatal("missing description result for snippet assertion")
	}
	if !strings.Contains(descRes.DescSnippet, tickets.HighlightStart) ||
		!strings.Contains(descRes.DescSnippet, tickets.HighlightEnd) {
		t.Errorf("desc snippet missing highlight sentinels: %q", descRes.DescSnippet)
	}

	// Stemming check: "run" should match openDesc whose description contains "running".
	stemHits, err := tickets.SearchTickets(ctx, userID, "run", 50)
	if err != nil {
		t.Fatalf("SearchTickets stem check: %v", err)
	}
	stemIDs := map[uuid.UUID]bool{}
	for _, r := range stemHits {
		stemIDs[r.Ticket.ID] = true
	}
	if !stemIDs[openDesc.ID] {
		t.Errorf("stemming: expected openDesc %s in results for query \"run\"", openDesc.ID)
	}
}
