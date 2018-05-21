package client

//C is the client instance
var C *Session

//Session represents a session with the API endpoint
type Session struct {
	BaseURL   string
	Port      int
	TokenFile string
}

//NewSession returns a populated session
func NewSession(baseURL string, port int, tokenFile string) *Session {
	return &Session{
		BaseURL:   baseURL,
		Port:      port,
		TokenFile: tokenFile,
	}
}
