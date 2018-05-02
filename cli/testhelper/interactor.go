package testhelper

import "fmt"

//Returner implements interactor and allows a test to determine the inputs and outputs of an edit
type Returner struct {
	input  []byte
	output []byte
}

//NewReturner returns an instance of Returner with input and output
func NewReturner(i, o []byte) *Returner {
	return &Returner{
		input:  i,
		output: o,
	}
}

//Wait implements interactor, but does nothing
func (r *Returner) Wait() error {
	return nil
}

//Edit checks that input matches expected and returns output
func (r *Returner) Edit(og []byte) ([]byte, error) {
	if string(og) != string(r.input) {
		return []byte{}, fmt.Errorf("unexpected input\ngot:      '%s'\nexpected: '%s'", og, r.input)
	}

	return r.output, nil
}
