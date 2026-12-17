package config

import (
	"flag"
	"os"
)

type Config struct {
	Addr    string
	Env     string
	LogJSON bool
}

func Load(args []string) Config {
	fs := flag.NewFlagSet("api", flag.ContinueOnError)
	addr := fs.String("addr", envOr("APP_ADDR", "127.0.0.1:18088"), "listen address")
	e := fs.String("env", envOr("APP_ENV", "dev"), "environment name")
	jsonLog := fs.Bool("json", os.Getenv("APP_LOG_JSON") == "1", "emit JSON logs")
	_ = fs.Parse(args)
	return Config{Addr: *addr, Env: *e, LogJSON: *jsonLog}
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
