package interact

import (
	"bufio"
	"fmt"
	"io/ioutil"
	"os"
	"os/exec"

	"github.com/pkg/errors"
)

//Terminal allows command-line interaction with the user
type Terminal struct {
	Editor string
}

//NewTerminal returns a new terminal instance with the provided editor
func NewTerminal(e string) *Terminal {
	return &Terminal{
		Editor: e,
	}
}

//Wait displays a message and waits for the user to press enter
func (t *Terminal) Wait() error {
	fmt.Println("Press enter to continue, Ctrl-c to exit")
	reader := bufio.NewReader(os.Stdin)
	_, err := reader.ReadString('\n')
	return err
}

//Edit opens contents in an editor and allows the user to edit them
func (t *Terminal) Edit(og []byte) ([]byte, error) {
	fileName, err := setupFile(og)
	if err != nil {
		return []byte{}, errors.Wrap(err, "error setting up a file to edit")
	}

	if err := editFile(fileName, t.Editor); err != nil {
		return []byte{}, errors.Wrap(err, "error editing file")
	}

	return loadNewContents(fileName)
}

func setupFile(contents []byte) (string, error) {
	f, err := ioutil.TempFile("", "slowmo-times")
	if err != nil {
		return "", errors.Wrap(err, "error opening temporary file to edit")
	}

	if _, err := f.Write(contents); err != nil {
		return "", errors.Wrap(err, "error writing contents to temporary file")
	}

	return f.Name(), nil
}

func editFile(fileName string, editor string) error {
	cmd := exec.Command(editor, fileName)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Start(); err != nil {
		return errors.Wrap(err, "error starting editor")
	}

	if err := cmd.Wait(); err != nil {
		return errors.Wrap(err, "error waiting for editor")
	}

	return nil
}

func loadNewContents(fileName string) ([]byte, error) {
	file, err := os.Open(fileName)
	if err != nil {
		return []byte{}, errors.Wrap(err, "error opening edit file")
	}
	defer file.Close()

	n := []byte{}
	if _, err := file.Read(n); err != nil {
		return []byte{}, errors.Wrap(err, "error reading contents from temp file")
	}

	return n, nil
}
