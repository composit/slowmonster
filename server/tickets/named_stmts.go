package tickets

import (
	"github.com/composit/slowmo/server/database"
	"github.com/jmoiron/sqlx"
	"github.com/pkg/errors"
)

var (
	ticketInserter *sqlx.NamedStmt
	timeInserter   *sqlx.NamedStmt
	timeFinder     *sqlx.NamedStmt
	timeUpdater    *sqlx.NamedStmt
)

//SetNamedStmts initializes named statements
func SetNamedStmts() error {
	var err error

	ticketInserter, err = database.DB.PrepareNamed("INSERT INTO tickets (user_id, description, closed_at, days_in_week, priority) VALUES (:user_id, :description, :closed_at, :days_in_week, :priority) RETURNING id")
	if err != nil {
		return errors.Wrap(err, "failed to create ticket inserter named statement")
	}

	timeInserter, err = database.DB.PrepareNamed("INSERT INTO times (user_id, ticket_id, description, started_at, broke_at, ended_at) VALUES (:user_id, :ticket_id, :description, :started_at, :broke_at, :ended_at) RETURNING id")
	if err != nil {
		return errors.Wrap(err, "failed to create time inserter named statement")
	}

	timeFinder, err = database.DB.PrepareNamed("SELECT * FROM times WHERE id = :id and user_id = :user_id")
	if err != nil {
		return errors.Wrap(err, "failed to create time finder named statement")
	}

	timeUpdater, err = database.DB.PrepareNamed("UPDATE times SET description = :description, started_at = :started_at, broke_at = :broke_at, ended_at = :ended_at WHERE user_id = :user_id AND id = :id")
	if err != nil {
		return errors.Wrap(err, "failed to create time getter named statement")
	}

	return nil
}
