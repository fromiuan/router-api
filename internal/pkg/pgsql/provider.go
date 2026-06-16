package pgsql

import (
	"github.com/fromiuan/router-api/internal/pkg/pgsql/dao"
	"github.com/fromiuan/router-api/internal/pkg/pgsql/option"
	"github.com/google/wire"
)

var ProviderSet = wire.NewSet(
	option.NewOption,
	dao.NewGormStore,
	wire.Bind(new(dao.Store), new(*dao.GormStore)),
)
