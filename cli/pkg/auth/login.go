package auth

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"net/http"
	"os"
	"strings"
	"syscall"

	"github.com/pkg/errors"

	"golang.org/x/crypto/ssh/terminal"
)

const loginPath = "sessions"

//User represents a login user
type User struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type loginResponse struct {
	Data struct {
		Token string `json:"token"`
	} `json:"data"`
	Errors string `json:"errors"`
}

//AuthenticationError is returned when authentication fails
type AuthenticationError struct {
	Message string
}

func (a *AuthenticationError) Error() string {
	return a.Message
}

//Login calls the API to log a user in
func (s *Session) Login(name, pwd string) error {
	if name == "" {
		var err error
		name, err = getName()
		if err != nil {
			return errors.Wrap(err, "failed to get username")
		}
	}

	if pwd == "" {
		var err error
		pwd, err = getPwd()
		if err != nil {
			return errors.Wrap(err, "failed to get password")
		}
	}

	resp, err := s.callLogin(name, pwd)
	if err != nil {
		return errors.Wrap(err, "failed to authenticate with the API")
	}

	if resp.Errors != "" {
		return &AuthenticationError{resp.Errors}
	}

	fmt.Printf("Logged in as %s to %s\n", name, s.BaseURL)

	if err := s.writeToken(resp.Data.Token); err != nil {
		return errors.Wrap(err, "failed to write token")
	}

	return nil
}

func (s *Session) callLogin(name, pwd string) (*loginResponse, error) {
	body := struct {
		User User `json:"user"`
	}{
		User: User{
			Username: name,
			Password: pwd,
		},
	}

	b, err := json.Marshal(body)
	if err != nil {
		return &loginResponse{}, errors.Wrap(err, "failed to build the request body")
	}

	// Build the request
	req, err := http.NewRequest("POST", s.URL(loginPath), bytes.NewBuffer(b))
	if err != nil {
		return &loginResponse{}, errors.Wrap(err, "failed to create the request")
	}
	req.Header.Set("Content-Type", "application/json")

	// For control over HTTP client headers,
	// redirect policy, and other settings,
	// create a Client
	// A Client is an HTTP client
	client := &http.Client{}

	// Send the request via a client
	// Do sends an HTTP request and
	// returns an HTTP response
	resp, err := client.Do(req)
	if err != nil {
		return &loginResponse{}, errors.Wrap(err, "failed contacting the server")
	}

	// Callers should close resp.Body
	// when done reading from it
	// Defer the closing of the body
	defer resp.Body.Close()

	rBody, err := ioutil.ReadAll(resp.Body)
	if err != nil {
		return &loginResponse{}, errors.Wrap(err, "failed to read the response body")
	}

	var r loginResponse
	if err := json.Unmarshal(rBody, &r); err != nil {
		return &loginResponse{}, errors.Wrap(err, "failed to process the server response")
	}

	return &r, nil
}

func getName() (string, error) {
	reader := bufio.NewReader(os.Stdin)

	fmt.Print("Username, please: ")

	e, err := reader.ReadString('\n')
	if err != nil {
		return "", errors.Wrap(err, "Username broke a thing")
	}

	return strings.TrimSpace(e), nil
}

func getPwd() (string, error) {
	fmt.Print("Password, please: ")

	bytePassword, err := terminal.ReadPassword(int(syscall.Stdin))
	fmt.Println("") // otherwise later prints start on this line
	if err != nil {
		return "", errors.Wrap(err, "Password broke a thing")
	}

	return strings.TrimSpace(string(bytePassword)), nil
}
