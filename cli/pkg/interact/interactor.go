package interact

//Interactor is the interface that allows input from the user
type Interactor interface {
	Wait() error
	Edit([]byte) ([]byte, error)
}
