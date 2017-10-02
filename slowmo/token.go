package slowmo

import "io/ioutil"

func WriteToken(filename, token string) error {
	return ioutil.WriteFile(filename, []byte(token), 0600)
}
