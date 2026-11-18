package config

import (
	"errors"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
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

func PostgresCLIEnv() ([]string, string, error) {
	rawURL := os.Getenv("DATABASE_URL")
	if rawURL == "" {
		return nil, "", errors.New("DATABASE_URL is required for database backup and restore")
	}
	dsn, err := url.Parse(rawURL)
	if err != nil {
		return nil, "", errors.New("DATABASE_URL is invalid")
	}
	if dsn.Scheme != "postgres" && dsn.Scheme != "postgresql" {
		return nil, "", errors.New("DATABASE_URL must use PostgreSQL")
	}
	if dsn.Hostname() == "" || dsn.User == nil || dsn.User.Username() == "" ||
		strings.Trim(dsn.Path, "/") == "" {
		return nil, "", errors.New("DATABASE_URL must include a host, user, and database")
	}

	database := strings.Trim(dsn.Path, "/")
	port := dsn.Port()
	if port == "" {
		port = "5432"
	}
	env := append(os.Environ(),
		"PGHOST="+dsn.Hostname(),
		"PGPORT="+port,
		"PGDATABASE="+database,
		"PGUSER="+dsn.User.Username(),
	)
	if password, ok := dsn.User.Password(); ok {
		env = append(env, "PGPASSWORD="+password)
	}
	if sslMode := dsn.Query().Get("sslmode"); sslMode != "" {
		env = append(env, "PGSSLMODE="+sslMode)
	}
	return env, database, nil
}
