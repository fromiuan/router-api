package service

import (
	"github.com/fromiuan/router-api/internal/server/service/worker"
	"github.com/google/wire"
)

var ProviderSet = wire.NewSet(
	NewService,
	wire.Struct(new(Options), "*"),
	worker.NewWorker,
)
