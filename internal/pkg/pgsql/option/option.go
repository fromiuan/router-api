package option

import (
	"github.com/gotomicro/ego-component/egorm"
)

type Option struct {
	RouterDB *egorm.Component
}

func NewOption() *Option {
	return &Option{
		RouterDB: egorm.Load("pgsql.routerdb").Build(),
	}
}
