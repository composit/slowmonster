package database

import (
	"net/url"
	"strconv"
	"strings"
)

// Config contains values used to connect to the database.
type Config struct {
	Password string
	DBName   string
	Host     string
	User     string
	SSLMode  string
	Schema   string
	Port     int
}

// ConnectURL returns a URL-style connection string for use with golang-migrate's pgx5 driver.
func (config *Config) ConnectURL() string {
	u := &url.URL{
		Scheme: "pgx5",
		Host:   config.Host,
		Path:   config.DBName,
	}

	if config.Port != 0 {
		u.Host += ":" + strconv.Itoa(config.Port)
	}

	if config.User != "" {
		if config.Password != "" {
			u.User = url.UserPassword(config.User, config.Password)
		} else {
			u.User = url.User(config.User)
		}
	}

	q := u.Query()
	if config.SSLMode != "" {
		q.Set("sslmode", config.SSLMode)
	}

	if config.Schema != "" {
		q.Set("search_path", config.Schema)
	}

	u.RawQuery = q.Encode()

	return u.String()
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

	if schema := config.Schema; schema != "" {
		parts = append(parts, "search_path="+schema)
	}

	return strings.Join(parts, " ")
}
