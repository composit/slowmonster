package api

import context "golang.org/x/net/context"

//GetAmounts calls the API to get all amounts based
//on query parameters
func (s *Server) GetAmounts(ctx context.Context, q *AmountsQuery) ([]Amount, error) {
	//TODO
	return []Amount{}, nil
}
