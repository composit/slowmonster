package mcpserver

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// Nullable is a tri-state value for MCP partial-update inputs. A plain pointer
// cannot distinguish an omitted key from an explicit JSON null; Nullable can:
//
//   - key absent       → Present == false
//   - key set to null  → Present == true, Value == nil
//   - key set to value → Present == true, Value != nil
//
// This lets an update handler tell "leave unchanged" apart from "clear to null".
type Nullable[T any] struct {
	Value   *T   // nil means the JSON value was null
	Present bool // the key appeared in the JSON object
}

// UnmarshalJSON records that the key was present and captures null vs value.
// The JSON decoder only calls this for keys that actually appear in the object,
// so an absent key leaves Present false.
func (n *Nullable[T]) UnmarshalJSON(data []byte) error {
	n.Present = true

	if string(bytes.TrimSpace(data)) == "null" {
		n.Value = nil

		return nil
	}

	var v T

	if err := json.Unmarshal(data, &v); err != nil {
		return fmt.Errorf("unmarshal nullable value: %w", err)
	}

	n.Value = &v

	return nil
}
