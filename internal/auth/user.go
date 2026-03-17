package auth

import (
	"github.com/pkg/errors"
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

const userInsertStmt = `INSERT INTO users (username, hashed_password)
	VALUES (:username, :hashed_password)
	RETURNING id`

// GetUserByUsername returns a persisted user given a username.
func GetUserByUsername(username string) (User, error) {
	user := User{}
	if err := database.DB.Get(&user, "SELECT id, username, hashed_password FROM users WHERE username = $1", username); err != nil {
		return User{}, errors.Wrap(err, "error fetching user by username")
	}

	return user, nil
}

// CreateUser adds a new user record to the database
// and populates the new ID.
func CreateUser(user *User) (*User, error) {
	if err := user.hashPassword(); err != nil {
		return &User{}, err
	}

	stmt, prepErr := database.DB.PrepareNamed(userInsertStmt)
	if prepErr != nil {
		return &User{}, errors.Wrap(prepErr, "failed preparing user statement")
	}

	var id int64
	if getErr := stmt.Get(&id, user); getErr != nil {
		return &User{}, errors.Wrap(getErr, "failed creating new user record")
	}

	user.ID = id

	return user, nil
}

func (user *User) hashPassword() error {
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(user.Password), bcrypt.DefaultCost)
	if err != nil {
		return errors.Wrap(err, "failed to hash password")
	}

	user.HashedPassword = hashedPassword

	return nil
}
