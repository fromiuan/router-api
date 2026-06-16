package service

import (
	"errors"
	"github.com/fromiuan/router-api/internal/config"
	store "github.com/fromiuan/router-api/internal/pkg/pgsql/dao"
	"github.com/fromiuan/router-api/internal/pkg/pgsql/pgdb"
	"github.com/fromiuan/router-api/internal/server/service/worker"
)

type Options struct {
	Store  store.Store
	Worker *worker.Worker
	Config config.Config
}

type Service struct {
	*Options
}

func NewService(option *Options) *Service {
	return &Service{Options: option}
}

type WebhookPayload struct {
	ProjectName string `json:"project_name"`
	RepoURL     string `json:"repo_url"`
	Branch      string `json:"branch"`
	CommitID    string `json:"commit_id"`
	RootDir     string `json:"root_dir"`
}

func (s *Service) CreateTask(payload WebhookPayload) (pgdb.ScanTask, error) {
	if payload.ProjectName == "" || payload.RootDir == "" {
		return pgdb.ScanTask{}, errors.New("project_name and root_dir are required")
	}
	task := pgdb.ScanTask{
		ProjectName: payload.ProjectName,
		RepoURL:     payload.RepoURL,
		Branch:      payload.Branch,
		CommitID:    payload.CommitID,
		Status:      "PENDING",
		TriggerType: "WEBHOOK",
	}
	scanTask, err := s.Store.CreateTaskWithProject(task, pgdb.ServiceProject{
		ProjectName: payload.ProjectName,
		ProjectPath: payload.RootDir,
	})
	if err != nil {
		return pgdb.ScanTask{}, err
	}
	// 加入任务
	job := worker.Job{
		TaskID:  scanTask.ID,
		RootDir: payload.RootDir,
		Runner: worker.NewRunner(&worker.Options{
			Store:   s.Store,
			Scanner: s.Config.Scanner,
		}),
	}
	s.Worker.Submit(job)
	return scanTask, nil
}

func (s *Service) GetTask(id int64) (pgdb.ScanTask, error) {
	return s.Store.GetTask(id)
}

func (s *Service) ListTasks(filter store.TaskFilter) ([]pgdb.ScanTask, int) {
	return s.Store.ListTasks(filter)
}

func (s *Service) ListRoutes(filter store.RouteFilter) ([]pgdb.RouteRecord, int) {
	return s.Store.ListRoutes(filter)
}

func (s *Service) ListServiceNames() []string {
	return s.Store.ListServiceNames()
}

func (s *Service) GetRoute(id int64) (pgdb.RouteRecord, error) {
	return s.Store.GetRoute(id)
}

func (s *Service) CreateRoute(route pgdb.RouteRecord) (pgdb.RouteRecord, error) {
	if route.ServiceName == "" || route.Route == "" || route.RouteType == "" || route.RouteMethod == "" {
		return pgdb.RouteRecord{}, errors.New("service_name, route, route_type and route_method are required")
	}
	if route.ParserName == "" {
		route.ParserName = "manual"
	}
	if route.ParserVersion == "" {
		route.ParserVersion = "manual"
	}
	return s.Store.CreateRoute(route)
}

func (s *Service) UpdateRoute(id int64, route pgdb.RouteRecord) (pgdb.RouteRecord, error) {
	if route.ServiceName == "" || route.Route == "" || route.RouteType == "" || route.RouteMethod == "" {
		return pgdb.RouteRecord{}, errors.New("service_name, route, route_type and route_method are required")
	}
	return s.Store.UpdateRoute(id, route)
}
