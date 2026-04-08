# TUI Design

## Summary

Add an interactive TUI to `slowmo` that launches when the command is invoked with no subcommand. Displays a navigable list of tickets with keyboard shortcuts to drill into children, edit, and start times.

## Architecture

One new package: `slowmo/tui/`. Contains a single bubbletea `Model` that manages the list view and keyboard input.

The root cobra command gets a `RunE` handler that launches the TUI when no subcommand is provided. All existing subcommands continue to work unchanged.

## Views

A single list view serves both top-level tickets and child tickets. The header shows context:

- Top level: `Tickets`
- Children: `Children of: <parent description>`

Each row displays the ticket description. The cursor highlights the selected row.

## Keybindings

| Key | Action |
|---|---|
| `j` / `down` | Move cursor down |
| `k` / `up` | Move cursor up |
| `t` | Show children of selected ticket |
| `e` | Open edit session for selected ticket (suspends TUI) |
| `s` | Start a time on selected ticket |
| `Esc` / `b` | Go back to parent list |
| `q` | Quit |

## Data Flow

1. On launch, fetch all tickets via `client.GetTickets()`.
2. Filter to top-level tickets (no `parent_id`) for the initial view.
3. On `t`, filter the already-fetched list to children of the selected ticket.
4. On `e`, suspend the TUI, run `tickets.EditTicket()`, then re-fetch all tickets and restore the TUI.
5. On `s`, call `tickets.Start()` with the selected ticket ID and current time.

## Display

Minimal styling with lipgloss. Highlighted row for cursor position. No color beyond cursor highlight.

## Integration

The root cobra command's `RunE` is set to launch the TUI. Since cobra runs subcommands before the root `RunE`, existing subcommands are unaffected.

## Dependencies

- `github.com/charmbracelet/bubbletea` — TUI framework
- `github.com/charmbracelet/lipgloss` — already an indirect dependency
