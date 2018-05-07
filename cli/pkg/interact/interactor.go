package interact

import "time"

//Interactor is the interface that allows input from the user
type Interactor interface {
	Wait() error
	Edit([]byte) ([]byte, error)
	Display(...interface{})
	Displayf(string, ...interface{})
	Displayln(...interface{})
	Read() (string, error)
	ReadPassword() (string, error)
	Location() *time.Location
}
