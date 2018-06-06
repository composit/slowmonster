package client

import "github.com/composit/slowmo/api"

//AmountClient is the interface to the amounts API
type AmountClient interface {
	GetAmounts(api.AmountsQuery) ([]api.Amount, error)
	CreateAmount(api.Amount) error
	UpdateAmount(api.Amount) error
	DeleteAmount(api.Amount) error
}

//GetAmounts calls the API to get amounts according
//to query params
func (s *Session) GetAmounts(api.AmountsQuery) ([]api.Amount, error) {
	//TODO
	return []api.Amount{}, nil
}

//CreateAmount calls the API to create an amount
func (s *Session) CreateAmount(api.Amount) error {
	//TODO
	return nil
}

//UpdateAmount calls the API to update an amount
func (s *Session) UpdateAmount(api.Amount) error {
	//TODO
	return nil
}

//DeleteAmount calls the API to delete an amount
func (s *Session) DeleteAmount(api.Amount) error {
	//TODO
	return nil
}
