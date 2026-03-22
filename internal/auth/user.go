package auth

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"

	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
)

// User represents a single system user.
type User struct {
	Username       string `db:"username" json:"username"`
	Password       string `db:"-" json:"password"`
	HashedPassword []byte `db:"hashed_password"`
	ID             int64  `db:"id" json:"id"`
}

// GetUserByUsername returns a persisted user given a username.
func GetUserByUsername(ctx context.Context, username string) (User, error) {
	rows, err := database.Pool.Query(ctx,
		"SELECT id, username, hashed_password FROM users WHERE username = @username",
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

	err := database.Pool.QueryRow(ctx,
		"INSERT INTO users (username, hashed_password) VALUES (@username, @hashed_password) RETURNING id",
		pgx.NamedArgs{
			"username":        user.Username,
			"hashed_password": user.HashedPassword,
		},
	).Scan(&user.ID)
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
