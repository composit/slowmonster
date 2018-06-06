package client

import "github.com/composit/slowmo/api"

//TimeClient is the interfacee to the time API
type TimeClient interface {
	GetTimes(api.TimesQuery) ([]api.Time, error)
	CreateTime(api.Time) error
	UpdateTime(api.Time) error
	DeleteTime(api.Time) error
}

//GetTimes calls the API to get times according
//to query results
func (s *Session) GetTimes(api.TimesQuery) ([]api.Time, error) {
	//TODO
	return []api.Time{}, nil
}

//CreateTime calls the API to create a time
func (s *Session) CreateTime(api.Time) error {
	//TODO
	return nil
}

//UpdateTime calls the API to update a time
func (s *Session) UpdateTime(api.Time) error {
	//TODO
	return nil
}

//DeleteTime calls the API to delete a time
func (s *Session) DeleteTime(api.Time) error {
	//TODO
	return nil
}
