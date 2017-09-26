package slowmo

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

const (
	url = "http://amplerecompense.com:3000/api/sessions"
)

type user struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type loginResponse struct {
	Token  string `json: "token"`
	Errors string `json: "errors"`
}

func Do(name, pwd string) error {
	if name == "" {
		var err error
		name, err = getName()
		if err != nil {
			return err
		}
	}

	if pwd == "" {
		var err error
		pwd, err = getPwd()
		if err != nil {
			return err
		}
	}

	resp, err := callLogin(name, pwd)
	if err != nil {
		return err
	}

	if resp.Errors != "" {
		fmt.Println(resp.Errors)
		os.Exit(1)
	}

	fmt.Printf("Got the token! %s\n", resp.Token)
	return nil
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

func callLogin(name, pwd string) (*loginResponse, error) {
	body := struct {
		User user `json:"user"`
	}{
		User: user{
			Username: name,
			Password: pwd,
		},
	}

	b, err := json.Marshal(body)
	if err != nil {
		return &loginResponse{}, errors.Wrap(err, "failed to build the request body")
	}

	// Build the request
	req, err := http.NewRequest("POST", url, bytes.NewBuffer(b))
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

	var r *loginResponse
	if err := json.Unmarshal(rBody, &r); err != nil {
		return &loginResponse{}, errors.Wrap(err, "failed to process the server response")
	}

	return r, nil
}
