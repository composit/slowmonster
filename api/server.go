package api

// Server represents the gRPC server
type Server struct {
	// TODO is it ok to just store the key contents here?
	PrivateKeyFile string
}
