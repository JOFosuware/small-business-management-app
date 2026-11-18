package config

import (
	"errors"
	"net"
	"net/url"
	"os"
	"strconv"
)

func DatabaseDSN(inProduction bool, host string, port int, name, user, password, sslMode string) (string, error) {
	if dsn := os.Getenv("DATABASE_URL"); dsn != "" {
		return dsn, nil
	}
	if inProduction {
		return "", errors.New("DATABASE_URL must be configured in production")
	}
	if host == "" || port <= 0 || name == "" || user == "" || password == "" {
		return "", errors.New("database host, port, name, user, and DB_PASSWORD are required")
	}

	dsn := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(user, password),
		Host:   net.JoinHostPort(host, strconv.Itoa(port)),
		Path:   "/" + name,
	}
	query := url.Values{}
	query.Set("sslmode", sslMode)
	dsn.RawQuery = query.Encode()
	return dsn.String(), nil
}
