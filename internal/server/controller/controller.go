package controller

import (
	"github.com/fromiuan/router-api/internal/server/controller/http"
	"github.com/google/wire"
)

var ProviderSet = wire.NewSet(
	http.NewHandler,
	wire.Struct(new(Options), "*"),
)

type Options struct {
	MainHttp *http.Handler
}
