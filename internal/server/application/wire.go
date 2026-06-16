//go:build wireinject
// +build wireinject

package application

import (
	"github.com/fromiuan/router-api/internal/config"
	"github.com/fromiuan/router-api/internal/pkg/pgsql"
	"github.com/fromiuan/router-api/internal/server/controller"
	"github.com/fromiuan/router-api/internal/server/service"
	"github.com/google/wire"
	"github.com/gotomicro/ego"
)

func InitApp(app *ego.Ego) error {
	panic(wire.Build(
		config.Load,
		pgsql.ProviderSet,
		service.ProviderSet,
		controller.ProviderSet,
		ProviderSet,
		initApp,
	))
}
