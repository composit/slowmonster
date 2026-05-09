package auth

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"time"

	jwt "github.com/dgrijalva/jwt-go"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var (
	// ErrDecodeKeyData is returned when the private key PEM block cannot be decoded.
	ErrDecodeKeyData = errors.New("failed to decode key data")
	// ErrWrongKeyType is returned when the private key is not a PRIVATE KEY block.
	ErrWrongKeyType = errors.New("key is of the wrong type")
)

// Session contains a session token.
type Session struct {
	Token string
}

const tokenExpiry = 24

// Login takes a username and password, authenticates the user,
// and returns a session object.
func Login(ctx context.Context, username, password, privateKeyFile string) (Session, error) {
	user, err := GetUserByUsername(ctx, username)
	if err != nil {
		return Session{}, err
	}

	if compareErr := bcrypt.CompareHashAndPassword(user.HashedPassword, []byte(password)); compareErr != nil {
		return Session{}, fmt.Errorf("username or password is incorrect: %w", compareErr)
	}

	return MintSession(ctx, user.ID, privateKeyFile)
}

// MintSession returns a fresh signed JWT for the given user. Used both
// by password Login and by passkey assertion success. Caller is
// responsible for having authenticated the user. The ctx parameter is
// kept for symmetry with Login and future tracing.
func MintSession(_ context.Context, userID uuid.UUID, privateKeyFile string) (Session, error) {
	token := jwt.NewWithClaims(
		jwt.SigningMethodES512,
		jwt.MapClaims{
			"exp":     time.Now().Add(time.Hour * tokenExpiry).Unix(),
			"iat":     time.Now().Unix(),
			"user_id": userID.String(),
		},
	)

	certData, readErr := os.ReadFile(privateKeyFile) //nolint:gosec // privateKeyFile comes from trusted server config
	if readErr != nil {
		return Session{}, status.Errorf(codes.Internal, "failed to read private key file: %s", readErr)
	}

	block, _ := pem.Decode(certData)
	if block == nil {
		return Session{}, ErrDecodeKeyData
	}

	if block.Type != "PRIVATE KEY" {
		return Session{}, ErrWrongKeyType
	}

	parsed, parseErr := x509.ParsePKCS8PrivateKey(block.Bytes)
	if parseErr != nil {
		return Session{}, status.Errorf(codes.Internal, "failed to parse private key file: %s", parseErr)
	}

	tokenString, signErr := token.SignedString(parsed)
	if signErr != nil {
		return Session{}, status.Errorf(codes.Internal, "error signing JWT: %s", signErr)
	}

	return Session{tokenString}, nil
}
