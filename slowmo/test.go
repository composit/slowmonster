package slowmo

import (
	"fmt"
	"net/http"

	"github.com/pkg/errors"
)

func (s *SlowMo) Test() error {
	req, err := http.NewRequest("GET", s.loginURL(), nil)
	if err != nil {
		return errors.Wrap(err, "failed building request")
	}

	token, err := s.ReadToken()
	if err != nil {
		return errors.Wrap(err, "failed to read authorization token. Are you logged in?")
	}

	req.Header.Set("Authorization", fmt.Sprintf("Token token=\"%s\"", token))

	client := &http.Client{}

	resp, err := client.Do(req)
	if err != nil {
		return errors.Wrap(err, "failed doing test request")
	}

	if resp.StatusCode != http.StatusOK {
		fmt.Println("Bad status: %s\n", resp.Status)
		return fmt.Errorf("Failed Auth")
	}

	fmt.Println("!!!!!!")
	return nil
}
