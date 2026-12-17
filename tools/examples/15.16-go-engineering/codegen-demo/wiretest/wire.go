//go:build wireinject

package wiretest

import "github.com/google/wire"

func InitService() *Service {
	wire.Build(NewConfig, NewService)
	return nil
}
