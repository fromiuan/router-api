package worker

import (
	"github.com/fromiuan/router-api/internal/config"
	store "github.com/fromiuan/router-api/internal/pkg/pgsql/dao"
)

type Options struct {
	Store   store.Store
	Scanner config.ScannerConfig
}
