package wiretest

import "fmt"

type Config struct {
	Prefix string
}

type Service struct {
	cfg Config
}

func NewConfig() Config {
	return Config{Prefix: "hello"}
}

func NewService(cfg Config) *Service {
	return &Service{cfg: cfg}
}

func (s *Service) Greet(name string) string {
	return fmt.Sprintf("%s %s", s.cfg.Prefix, name)
}
