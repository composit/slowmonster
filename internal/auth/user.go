package auth

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"

	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
)

// User represents a single system user.
type User struct {
	Username       string    `db:"username" json:"username"`
	Password       string    `db:"-" json:"password"`
	HashedPassword []byte    `db:"hashed_password"`
	CreatedAt      time.Time `db:"created_at" json:"created_at"`
	UpdatedAt      time.Time `db:"updated_at" json:"updated_at"`
	ID             uuid.UUID `db:"id" json:"id"`
}

// GetUserByUsername returns a persisted user given a username.
func GetUserByUsername(ctx context.Context, username string) (User, error) {
	rows, err := database.Pool.Query(ctx,
		"SELECT id, username, hashed_password, created_at, updated_at FROM users WHERE username = @username",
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

// CreateUser adds a new user record to the database
// and populates the new ID.
func CreateUser(ctx context.Context, user *User) (*User, error) {
	if err := user.hashPassword(); err != nil {
		return &User{}, err
	}

	user.ID = uuid.Must(uuid.NewV7())

	err := database.Pool.QueryRow(ctx,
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
