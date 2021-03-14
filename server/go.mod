module git.sr.ht/~mr_mattr/slowmonster/server

go 1.15

replace git.sr.ht/~mr_mattr/slowmonster/api => ../api

require (
	git.sr.ht/~mr_mattr/slowmonster/api v0.0.0-20210305031101-e7fb1a786485
	github.com/dgrijalva/jwt-go v3.2.0+incompatible
	github.com/golang-migrate/migrate/v4 v4.14.1
	github.com/jmoiron/sqlx v1.3.1
	github.com/lib/pq v1.9.0
	github.com/mitchellh/go-homedir v1.1.0
	github.com/pkg/errors v0.9.1
	github.com/spf13/viper v1.7.1
	golang.org/x/crypto v0.0.0-20210220033148-5ea612d1eb83
	google.golang.org/grpc v1.36.0
)
