package auth

import (
	"crypto/x509"
	"encoding/pem"
	"os"
	"time"

	jwt "github.com/dgrijalva/jwt-go"
	"github.com/pkg/errors"
	"golang.org/x/crypto/bcrypt"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Session contains a session token.
type Session struct {
	Token string
}

const tokenExpiry = 24

// Login takes a username and password, authenticates the user,
// and returns a session object.
func Login(username, password, privateKeyFile string) (Session, error) {
	user, err := GetUserByUsername(username)
	if err != nil {
		return Session{}, err
	}

	if compareErr := bcrypt.CompareHashAndPassword(user.HashedPassword, []byte(password)); compareErr != nil {
		return Session{}, errors.Wrap(compareErr, "username or password is incorrect")
	}

	token := jwt.NewWithClaims(
		jwt.SigningMethodES512,
		jwt.MapClaims{
			"exp":     time.Now().Add(time.Hour * tokenExpiry).Unix(),
			"iat":     time.Now().Unix(),
			"user_id": user.ID,
		},
	)

	certData, readErr := os.ReadFile(privateKeyFile) //nolint:gosec // privateKeyFile comes from trusted server config
	if readErr != nil {
		wrappedErr := errors.Wrap(readErr, "failed to read private key file")

		return Session{}, status.Errorf(codes.Internal, "%s", wrappedErr.Error())
	}

	block, _ := pem.Decode(certData)
	if block == nil {
		return Session{}, errors.New("failed to decode key data")
	}

	if block.Type != "PRIVATE KEY" {
		return Session{}, errors.New("key is of the wrong type")
	}

	key, parseErr := x509.ParseECPrivateKey(block.Bytes)
	if parseErr != nil {
		wrappedErr := errors.Wrap(parseErr, "failed to parse private key file")

		return Session{}, status.Errorf(codes.Internal, "%s", wrappedErr.Error())
	}

	tokenString, signErr := token.SignedString(key)
	if signErr != nil {
		wrappedErr := errors.Wrap(signErr, "error signing JWT")

		return Session{}, status.Errorf(codes.Internal, "%s", wrappedErr.Error())
	}

	return Session{tokenString}, nil
}
