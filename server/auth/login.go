package auth

import (
	"io/ioutil"
	"time"

	jwt "github.com/dgrijalva/jwt-go"
	"github.com/pkg/errors"
	"golang.org/x/crypto/bcrypt"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
)

const privateKeyFile = "/home/matt/.ssh/slowmo_id_ecdsa"

//Session contains a session token
type Session struct {
	Token string
}

//Login takes a username and password, authenticates the user,
//and returns a session object
func Login(username, password string) (Session, error) {
	user, err := GetUserByUsername(username)
	if err != nil {
		return Session{}, err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.HashedPassword), []byte(password)); err != nil {
		return Session{}, errors.Wrap(err, "username or password is incorrect")
	}

	token := jwt.NewWithClaims(
		jwt.SigningMethodES512,
		jwt.MapClaims{
			"exp":     time.Now().Add(time.Hour * 24).Unix(),
			"iat":     time.Now().Unix(),
			"user_id": user.ID,
		},
	)

	key, err := ioutil.ReadFile(privateKeyFile)
	if err != nil {
		return Session{}, grpc.Errorf(codes.Internal, err.Error())
	}

	tokenString, err := token.SignedString(key)
	if err != nil {
		return Session{}, grpc.Errorf(codes.Internal, err.Error())
	}

	return Session{tokenString}, nil
}
