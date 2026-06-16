package application

import (
	"github.com/fromiuan/router-api/internal/server/controller"
	"github.com/google/wire"
	"github.com/gotomicro/ego"
	"github.com/gotomicro/ego/server/egin"
	"github.com/gotomicro/ego/server/egovernor"
)

var ProviderSet = wire.NewSet(
	NewHttpServer,
	wire.Struct(new(Options), "*"),
)

type Options struct {
	Controller *controller.Options
}

type HttpServer struct {
	ginServer *egin.Component
}

func NewHttpServer(opts *controller.Options) *HttpServer {
	httpServer := egin.Load("server.http").Build()
	opts.MainHttp.Register(httpServer)
	return &HttpServer{ginServer: httpServer}
}

func initApp(app *ego.Ego, opts Options, httpServer *HttpServer) error {
	app.Serve(httpServer.ginServer)
	app.Serve(egovernor.Load("server.governor").Build())
	return nil
}
