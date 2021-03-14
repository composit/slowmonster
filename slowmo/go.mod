module git.sr.ht/~mr_mattr/slowmonster/slowmo

go 1.15

replace git.sr.ht/~mr_mattr/slowmonster/api => ../api

require (
	git.sr.ht/~mr_mattr/slowmonster/api v0.0.0-00010101000000-000000000000
	github.com/mitchellh/go-homedir v1.1.0
	github.com/pkg/errors v0.9.1
	github.com/spf13/cobra v1.1.3
	github.com/spf13/viper v1.7.1
	golang.org/x/crypto v0.0.0-20210220033148-5ea612d1eb83
	google.golang.org/grpc v1.36.0
)
