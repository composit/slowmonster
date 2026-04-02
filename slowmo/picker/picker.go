// Package picker provides interactive item selection for CLI commands.
package picker

import (
	"errors"
	"fmt"
	"strings"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

// Item represents a selectable option with an ID and display label.
type Item struct {
	Label string
	ID    string
}

var (
	// ErrNoItems is returned when there are no items to select from.
	ErrNoItems = errors.New("no items available")
	// ErrInvalidSelection is returned when the selected label cannot be parsed.
	ErrInvalidSelection = errors.New("invalid selection format")
)

// labelSplitParts is the max number of parts when splitting a label on " - ".
const labelSplitParts = 2

// Pick presents items for interactive selection and returns the chosen item's ID.
// If there is exactly one item, it is auto-selected. If there are multiple items,
// fzf is used for selection via the Interactor.
func Pick(u ui.Interactor, items []Item, itemType string) (string, error) {
	if len(items) == 0 {
		return "", fmt.Errorf("no %s found: %w", itemType, ErrNoItems)
	}

	if len(items) == 1 {
		u.Displayf("Auto-selected: %s\n", items[0].Label)

		return items[0].ID, nil
	}

	labels := make([]string, len(items))
	for i, item := range items {
		labels[i] = item.Label
	}

	selected, err := u.Select(labels)
	if err != nil {
		if errors.Is(err, ui.ErrSelectionCanceled) {
			return "", ui.ErrSelectionCanceled
		}

		return "", fmt.Errorf("selection failed: %w", err)
	}

	id, err := parseIDFromLabel(selected)
	if err != nil {
		return "", fmt.Errorf("failed to parse selection: %w", err)
	}

	return id, nil
}

// parseIDFromLabel extracts the ID from the beginning of a label like "abc-123 - description".
func parseIDFromLabel(label string) (string, error) {
	parts := strings.SplitN(label, " - ", labelSplitParts)
	if len(parts) == 0 {
		return "", fmt.Errorf("%w: %q", ErrInvalidSelection, label)
	}

	return strings.TrimSpace(parts[0]), nil
}
