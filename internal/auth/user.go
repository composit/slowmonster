package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"

	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
)

// ErrUserNotFound is returned when an update affects no user rows.
var ErrUserNotFound = errors.New("user not found")

// User represents a single system user.
type User struct {
	CreatedAt      time.Time `db:"created_at" json:"created_at"`
	UpdatedAt      time.Time `db:"updated_at" json:"updated_at"`
	Timezone       *string   `db:"timezone" json:"timezone,omitempty"`
	Username       string    `db:"username" json:"username"`
	Password       string    `db:"-" json:"password"`
	HashedPassword []byte    `db:"hashed_password"`
	ID             uuid.UUID `db:"id" json:"id"`
}

// GetUserByUsername returns a persisted user given a username.
func GetUserByUsername(ctx context.Context, username string) (User, error) {
	rows, err := database.Pool.Query(ctx,
		"SELECT id, username, hashed_password, timezone, created_at, updated_at FROM users WHERE username = @username",
		pgx.NamedArgs{"username": username})
	if err != nil {
		return User{}, fmt.Errorf("error fetching user by username: %w", err)
	}

	user, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[User])
	if err != nil {
		return User{}, fmt.Errorf("error fetching user by username: %w", err)
	}

	return user, nil
}

// GetUserByID returns a persisted user given a UUID.
func GetUserByID(ctx context.Context, id uuid.UUID) (User, error) {
	rows, err := database.Pool.Query(ctx,
		"SELECT id, username, hashed_password, timezone, created_at, updated_at FROM users WHERE id = @id",
		pgx.NamedArgs{"id": id})
	if err != nil {
		return User{}, fmt.Errorf("error fetching user by ID: %w", err)
	}

	user, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[User])
	if err != nil {
		return User{}, fmt.Errorf("error fetching user by ID: %w", err)
	}

	return user, nil
}

// UpdateUserTimezone sets users.timezone for the given user. Caller must have
// already validated the IANA name (see internal/timezones.Validate).
func UpdateUserTimezone(ctx context.Context, id uuid.UUID, timezone string) error {
	tag, err := database.Pool.Exec(ctx,
		"UPDATE users SET timezone = @timezone WHERE id = @id",
		pgx.NamedArgs{"id": id, "timezone": timezone})
	if err != nil {
		return fmt.Errorf("updating user timezone: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return fmt.Errorf("updating user timezone for id %s: %w", id, ErrUserNotFound)
	}

	return nil
}

// CreateUser adds a new user record to the database
// and populates the new ID.
func CreateUser(ctx context.Context, user *User) (*User, error) {
	if err := user.hashPassword(); err != nil {
		return &User{}, err
	}

	user.ID = uuid.Must(uuid.NewV7())

	err := database.Pool.QueryRow(
		ctx,
		"INSERT INTO users (id, username, hashed_password) VALUES (@id, @username, @hashed_password) RETURNING created_at, updated_at",
		pgx.NamedArgs{
			"id":              user.ID,
			"username":        user.Username,
			"hashed_password": user.HashedPassword,
		},
	).Scan(&user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		return &User{}, fmt.Errorf("failed creating new user record: %w", err)
	}

	return user, nil
}

func (user *User) hashPassword() error {
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(user.Password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("failed to hash password: %w", err)
	}

	user.HashedPassword = hashedPassword

	return nil
}
