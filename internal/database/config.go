package database

import (
	"strconv"
	"strings"
)

// Config contains values used to connect to the database.
type Config struct {
	Driver   string
	Password string
	DBName   string
	Host     string
	User     string
	SSLMode  string
	Port     int
}

func (config *Config) connectStr() string {
	parts := []string{}

	if user := config.User; user != "" {
		parts = append(parts, "user="+user)
	}

	if password := config.Password; password != "" {
		parts = append(parts, "password="+password)
	}

	if dbName := config.DBName; dbName != "" {
		parts = append(parts, "dbname="+dbName)
	}

	if host := config.Host; host != "" {
		parts = append(parts, "host="+host)
	}

	if port := config.Port; port != 0 {
		parts = append(parts, "port="+strconv.Itoa(port))
	}

	if sslMode := config.SSLMode; sslMode != "" {
		parts = append(parts, "sslmode="+sslMode)
	}

	return strings.Join(parts, " ")
}
