package worker

import (
	"context"
	"fmt"
	"github.com/fromiuan/router-api/internal/pkg/pgsql/pgdb"
	"github.com/fromiuan/router-api/pkg/httproutedump"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type RunnerInterface interface {
	RunTask(taskID int64, rootDir string) error
}

type Runner struct {
	*Options
}

func NewRunner(options *Options) *Runner {
	return &Runner{Options: options}
}

func (s *Runner) RunTask(taskID int64, rootDir string) error {
	task, err := s.Store.GetTask(taskID)
	if err != nil {
		return err
	}
	now := time.Now()
	task.Status = "RUNNING"
	task.StartedAt = &now
	if err = s.Store.UpdateTask(task); err != nil {
		return err
	}

	projectRoot, cleanup, scanErr := s.prepareProjectRoot(rootDir, task.Branch)
	if cleanup != nil {
		defer cleanup()
	}
	if scanErr != nil {
		task.Status = "FAILED"
		task.ErrorMsg = scanErr.Error()
		finishedAt := time.Now()
		task.FinishedAt = &finishedAt
		_ = s.Store.UpdateTask(task)
		return scanErr
	}

	out, scanErr := httproutedump.Dump(projectRoot)
	if scanErr != nil {
		task.Status = "FAILED"
		task.ErrorMsg = scanErr.Error()
		finishedAt := time.Now()
		task.FinishedAt = &finishedAt
		_ = s.Store.UpdateTask(task)
		return scanErr
	}
	routes := buildRouteRecords(task, out)

	if err = s.Store.UpsertRoutes(task, routes); err != nil {
		task.Status = "FAILED"
		task.ErrorMsg = err.Error()
		finishedAt := time.Now()
		task.FinishedAt = &finishedAt
		_ = s.Store.UpdateTask(task)
		return err
	}
	task.Status = "SUCCESS"
	finishedAt := time.Now()
	task.FinishedAt = &finishedAt
	return s.Store.UpdateTask(task)
}

func (s *Runner) prepareProjectRoot(rootDir, branch string) (string, func(), error) {
	if !isGitRemote(rootDir) {
		return rootDir, nil, nil
	}

	workspace := s.Scanner.Workspace
	if workspace == "" {
		workspace = os.TempDir()
	}
	if err := os.MkdirAll(workspace, 0o755); err != nil {
		return "", nil, err
	}

	tmpDir, err := os.MkdirTemp(workspace, "router-scan-*")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() {
		_ = os.RemoveAll(tmpDir)
	}

	projectRoot := filepath.Join(tmpDir, repoBaseName(rootDir))
	if err := cloneRepo(rootDir, branch, projectRoot, s.Scanner.CloneTimeout); err != nil {
		cleanup()
		return "", nil, err
	}
	return projectRoot, cleanup, nil
}

func isGitRemote(path string) bool {
	if strings.HasPrefix(path, "git@") || strings.HasPrefix(path, "ssh://") {
		return true
	}
	u, err := url.Parse(path)
	if err != nil {
		return false
	}
	return u.Scheme == "http" || u.Scheme == "https" || u.Scheme == "git"
}

func repoBaseName(repoURL string) string {
	repoURL = strings.TrimSuffix(repoURL, "/")
	repoURL = strings.TrimSuffix(repoURL, ".git")
	base := filepath.Base(repoURL)
	if base == "." || base == "/" || base == "" {
		return "repo"
	}
	return base
}

func cloneRepo(repoURL, branch, target, timeout string) error {
	ctx := context.Background()
	if timeout != "" {
		if d, err := time.ParseDuration(timeout); err == nil && d > 0 {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, d)
			defer cancel()
		}
	}

	args := []string{"clone", "--depth", "1"}
	if branch != "" {
		args = append(args, "--branch", branch)
	}
	args = append(args, repoURL, target)
	cmd := exec.CommandContext(ctx, "git", args...)
	out, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}
	if branch == "" {
		return fmt.Errorf("git clone failed: %w: %s", err, strings.TrimSpace(string(out)))
	}

	cmd = exec.CommandContext(ctx, "git", "clone", "--depth", "1", repoURL, target)
	out, retryErr := cmd.CombinedOutput()
	if retryErr != nil {
		return fmt.Errorf("git clone failed: %w: %s", retryErr, strings.TrimSpace(string(out)))
	}
	return nil
}

func buildRouteRecords(task pgdb.ScanTask, out httproutedump.Output) []pgdb.RouteRecord {
	routes := make([]pgdb.RouteRecord, 0, len(out.Routes))
	for _, route := range out.Routes {
		routeType := route.Protocol
		if routeType == "" {
			routeType = "HTTP"
		}
		routes = append(routes, pgdb.RouteRecord{
			ServiceKey:    "http." + task.ProjectName,
			ServiceName:   task.ProjectName,
			ServiceAddr:   task.RepoURL,
			Branch:        task.Branch,
			CommitID:      task.CommitID,
			Route:         route.Path,
			RouteType:     routeType,
			RouteMethod:   route.Method,
			RouteModule:   firstModule(route.Path),
			RouteRequest:  typeOutputMap(route.Request),
			RouteResponse: responseOutputMap(route.Response),
			Title:         route.Title,
			SourceType:    "AUTO",
			SourceFile:    route.Handler,
			ParserName:    "httproutedump",
			ParserVersion: "v1",
			Extra: pgdb.JSONMap{
				"handler": route.Handler,
				"project": out.Project,
				"branch":  task.Branch,
				"commit":  task.CommitID,
			},
		})
	}
	return routes
}

func typeOutputMap(t httproutedump.TypeOutput) pgdb.JSONMap {
	if t.Schema == nil {
		return pgdb.JSONMap{}
	}
	return pgdb.JSONMap(t.Schema)
}

func responseOutputMap(responses []httproutedump.TypeOutput) pgdb.JSONMap {
	if len(responses) == 0 {
		return pgdb.JSONMap{}
	}
	if len(responses) == 1 {
		return typeOutputMap(responses[0])
	}
	oneOf := make([]any, 0, len(responses))
	for _, response := range responses {
		if response.Schema != nil {
			oneOf = append(oneOf, response.Schema)
		}
	}
	return pgdb.JSONMap{"oneOf": oneOf}
}

func firstModule(route string) string {
	for i := 1; i < len(route); i++ {
		if route[i] == '/' {
			return route[1:i]
		}
	}
	if len(route) > 1 && route[0] == '/' {
		return route[1:]
	}
	return ""
}
