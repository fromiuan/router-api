package config

import "github.com/gotomicro/ego/core/econf"

type Config struct {
	Scanner ScannerConfig
	Gitlab  GitlabConfig
	Export  ExportConfig
}

type ScannerConfig struct {
	Workspace    string
	MaxWorkers   int
	CloneTimeout string
	ParseTimeout string
}

type GitlabConfig struct {
	WebhookSecret string
	AllowProjects []string
}

type ExportConfig struct {
	MaxRows int
}

func Load() Config {
	cfg := Config{
		Scanner: ScannerConfig{
			Workspace:  "/tmp/router-scanner",
			MaxWorkers: 4,
		},
		Gitlab: GitlabConfig{WebhookSecret: "replace_me"},
		Export: ExportConfig{MaxRows: 20000},
	}
	_ = econf.UnmarshalKey("scanner", &cfg.Scanner)
	_ = econf.UnmarshalKey("gitlab", &cfg.Gitlab)
	_ = econf.UnmarshalKey("export", &cfg.Export)
	return cfg
}
