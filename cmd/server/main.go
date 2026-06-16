package main

import (
	"github.com/fromiuan/router-api/internal/server/application"
	"github.com/gotomicro/ego"
	"github.com/gotomicro/ego/core/elog"
	"go.uber.org/zap"
)

func main() {
	egoApp := ego.New()
	if err := application.InitApp(egoApp); err != nil {
		elog.Panic("init app failed", zap.Error(err))
		return
	}
	if err := egoApp.Run(); err != nil {
		elog.Panic("run app failed", zap.Error(err))
	}
}
