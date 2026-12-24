package config

import (
	"errors"
	"os"
	"strconv"
)

type Config struct {
	Port, Host, DBPort, User, Password, Name string
}

func Load() (Config, error) {
	return load(os.LookupEnv)
}

func load(lookup func(string) (string, bool)) (Config, error) {
	value := func(key, fallback string) string {
		if v, ok := lookup(key); ok {
			return v
		}
		return fallback
	}
	c := Config{
		Port:     value("HTTP_PORT", "8080"),
		Host:     value("DB_HOST", "127.0.0.1"),
		DBPort:   value("DB_PORT", "3306"),
		User:     value("DB_USER", ""),
		Password: value("DB_PASSWORD", ""),
		Name:     value("DB_NAME", "inspector"),
	}
	if c.Host == "" || c.User == "" || c.Password == "" || c.Name == "" {
		return Config{}, errors.New("invalid database configuration")
	}
	for _, port := range []string{c.Port, c.DBPort} {
		if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
			return Config{}, errors.New("invalid port")
		}
	}
	return c, nil
}
