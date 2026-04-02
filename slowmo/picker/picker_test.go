package picker_test

import (
	"errors"
	"testing"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/picker"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/testhelper"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

func TestPickNoItems(t *testing.T) {
	t.Parallel()

	u := testhelper.NewReturner()

	_, err := picker.Pick(u, []picker.Item{}, "tickets")
	if err == nil {
		t.Fatal("expected error for empty items")
	}

	if !errors.Is(err, picker.ErrNoItems) {
		t.Errorf("expected ErrNoItems, got: %v", err)
	}
}

func TestPickSingleItemAutoSelects(t *testing.T) {
	t.Parallel()

	u := testhelper.NewReturner()

	items := []picker.Item{
		{ID: "42", Label: "42 - My ticket"},
	}

	id, err := picker.Pick(u, items, "tickets")
	if err != nil {
		t.Fatal(err)
	}

	if id != "42" {
		t.Errorf("expected ID 42, got %s", id)
	}
}

func TestPickMultipleItemsUsesSelect(t *testing.T) {
	t.Parallel()

	u := testhelper.NewReturner()
	u.SetSelect("7 - Weekly standup", nil)

	items := []picker.Item{
		{ID: "7", Label: "7 - Weekly standup"},
		{ID: "12", Label: "12 - Code review"},
	}

	id, err := picker.Pick(u, items, "tickets")
	if err != nil {
		t.Fatal(err)
	}

	if id != "7" {
		t.Errorf("expected ID 7, got %s", id)
	}
}

func TestPickSelectionCancelled(t *testing.T) {
	t.Parallel()

	u := testhelper.NewReturner()
	u.SetSelect("", ui.ErrSelectionCanceled)

	items := []picker.Item{
		{ID: "1", Label: "1 - Ticket A"},
		{ID: "2", Label: "2 - Ticket B"},
	}

	_, err := picker.Pick(u, items, "tickets")
	if !errors.Is(err, ui.ErrSelectionCanceled) {
		t.Errorf("expected ErrSelectionCanceled, got: %v", err)
	}
}
