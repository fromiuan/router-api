package dao

import (
	"errors"
	"github.com/fromiuan/router-api/internal/pkg/pgsql/option"
	"github.com/fromiuan/router-api/internal/pkg/pgsql/pgdb"
	"github.com/gotomicro/ego-component/egorm"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type RouteFilter struct {
	ServiceName string
	RouteLike   string
	Keyword     string
	RouteMethod string
	RouteType   string
	Page        int
	PageSize    int
}

type TaskFilter struct {
	ProjectName string
	Status      string
	Page        int
	PageSize    int
}

type Store interface {
	CreateTask(task pgdb.ScanTask) (pgdb.ScanTask, error)
	CreateTaskWithProject(task pgdb.ScanTask, project pgdb.ServiceProject) (pgdb.ScanTask, error)
	UpdateTask(task pgdb.ScanTask) error
	GetTask(id int64) (pgdb.ScanTask, error)
	ListTasks(filter TaskFilter) ([]pgdb.ScanTask, int)
	UpsertRoutes(task pgdb.ScanTask, routes []pgdb.RouteRecord) error
	ListRoutes(filter RouteFilter) ([]pgdb.RouteRecord, int)
	ListServiceNames() []string
	GetRoute(id int64) (pgdb.RouteRecord, error)
	CreateRoute(route pgdb.RouteRecord) (pgdb.RouteRecord, error)
	UpdateRoute(id int64, route pgdb.RouteRecord) (pgdb.RouteRecord, error)
}

type GormStore struct {
	*option.Option
}

func NewGormStore(option *option.Option) *GormStore {
	return &GormStore{
		Option: option,
	}
}

func (s *GormStore) GetDb() *egorm.Component {
	return s.RouterDB
}

func (s *GormStore) CreateTask(task pgdb.ScanTask) (pgdb.ScanTask, error) {
	now := time.Now()
	task.CreatedAt = now
	task.UpdatedAt = now
	if err := s.GetDb().Create(&task).Error; err != nil {
		return pgdb.ScanTask{}, err
	}
	return task, nil
}

func (s *GormStore) CreateTaskWithProject(task pgdb.ScanTask, project pgdb.ServiceProject) (pgdb.ScanTask, error) {
	now := time.Now()
	task.CreatedAt = now
	task.UpdatedAt = now
	project.CreatedAt = now
	project.UpdatedAt = now

	err := s.GetDb().Transaction(func(tx *gorm.DB) error {
		if project.ProjectName != "" && project.ProjectPath != "" {
			if err := tx.Clauses(clause.OnConflict{
				Columns: []clause.Column{{Name: "project_name"}},
				DoUpdates: clause.Assignments(map[string]any{
					"project_path": project.ProjectPath,
					"updated_at":   now,
				}),
			}).Create(&project).Error; err != nil {
				return err
			}
		}
		return tx.Create(&task).Error
	})
	if err != nil {
		return pgdb.ScanTask{}, err
	}
	return task, nil
}

func (s *GormStore) UpdateTask(task pgdb.ScanTask) error {
	task.UpdatedAt = time.Now()
	return s.GetDb().Save(&task).Error
}

func (s *GormStore) GetTask(id int64) (pgdb.ScanTask, error) {
	var task pgdb.ScanTask
	if err := s.GetDb().Where("id = ?", id).First(&task).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return pgdb.ScanTask{}, errors.New("task not found")
		}
		return pgdb.ScanTask{}, err
	}
	return task, nil
}

func (s *GormStore) ListTasks(filter TaskFilter) ([]pgdb.ScanTask, int) {
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.PageSize <= 0 {
		filter.PageSize = 10
	}
	if filter.PageSize > 100 {
		filter.PageSize = 100
	}

	q := s.GetDb().Model(&pgdb.ScanTask{})
	if filter.ProjectName != "" {
		q = q.Where("project_name = ?", filter.ProjectName)
	}
	if filter.Status != "" {
		q = q.Where("status = ?", strings.ToUpper(filter.Status))
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return []pgdb.ScanTask{}, 0
	}

	var list []pgdb.ScanTask
	err := q.Order("created_at DESC").
		Offset((filter.Page - 1) * filter.PageSize).
		Limit(filter.PageSize).
		Find(&list).Error
	if err != nil {
		return []pgdb.ScanTask{}, int(total)
	}
	return list, int(total)
}

func (s *GormStore) UpsertRoutes(task pgdb.ScanTask, routes []pgdb.RouteRecord) error {
	now := time.Now()
	seen := make([]string, 0, len(routes))

	return s.GetDb().Transaction(func(tx *gorm.DB) error {
		for _, route := range routes {
			route.CreatedAt = now
			route.UpdatedAt = now
			route.IsDeleted = false
			route.SourceType = "AUTO"
			seen = append(seen, routeKey(route))
			if err := tx.Clauses(clause.OnConflict{
				Columns: []clause.Column{
					{Name: "service_name"},
					{Name: "route"},
					{Name: "route_method"},
					{Name: "route_type"},
				},
				DoUpdates: clause.AssignmentColumns([]string{
					"service_key", "service_addr", "branch", "commit_id", "route_module",
					"route_request", "route_response", "title", "description", "importance_level", "source_file",
					"source_line", "parser_name", "parser_version", "source_type", "is_deleted", "extra", "updated_at",
				}),
				Where: clause.Where{Exprs: []clause.Expression{
					clause.Expr{SQL: "service_routes.source_type <> ?", Vars: []any{"MANUAL"}},
				}},
			}).Create(&route).Error; err != nil {
				return err
			}
		}

		q := tx.Model(&pgdb.RouteRecord{}).
			Where("service_name = ?", task.ProjectName).
			Where("is_deleted = ?", false).
			Where("source_type <> ?", "MANUAL")
		if len(seen) > 0 {
			q = q.Where("(service_name || '|' || route || '|' || route_method || '|' || route_type) NOT IN ?", seen)
		}
		return q.Updates(map[string]any{
			"is_deleted": true,
			"updated_at": now,
		}).Error
	})
}

func (s *GormStore) ListRoutes(filter RouteFilter) ([]pgdb.RouteRecord, int) {
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.PageSize <= 0 {
		filter.PageSize = 20
	}
	if filter.PageSize > 200 {
		filter.PageSize = 200
	}

	q := s.GetDb().Model(&pgdb.RouteRecord{}).Where("is_deleted = ?", false)
	q = applyRouteFilter(q, filter)

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return []pgdb.RouteRecord{}, 0
	}

	var list []pgdb.RouteRecord
	err := q.Order("importance_level DESC, updated_at DESC").
		Offset((filter.Page - 1) * filter.PageSize).
		Limit(filter.PageSize).
		Find(&list).Error
	if err != nil {
		return []pgdb.RouteRecord{}, int(total)
	}
	return list, int(total)
}

func (s *GormStore) ListServiceNames() []string {
	var names []string
	err := s.GetDb().Model(&pgdb.ServiceProject{}).
		Where("project_name <> ?", "").
		Distinct("project_name").
		Order("project_name ASC").
		Pluck("project_name", &names).Error
	if err != nil {
		return []string{}
	}
	return names
}

func (s *GormStore) GetRoute(id int64) (pgdb.RouteRecord, error) {
	var route pgdb.RouteRecord
	err := s.GetDb().Where("id = ? AND is_deleted = ?", id, false).First(&route).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return pgdb.RouteRecord{}, errors.New("route not found")
		}
		return pgdb.RouteRecord{}, err
	}
	return route, nil
}

func (s *GormStore) CreateRoute(route pgdb.RouteRecord) (pgdb.RouteRecord, error) {
	now := time.Now()
	route.RouteType = strings.ToUpper(route.RouteType)
	route.RouteMethod = strings.ToUpper(route.RouteMethod)
	route.Importance = normalizeImportance(route.Importance)
	route.SourceType = "MANUAL"
	route.IsDeleted = false
	route.CreatedAt = now
	route.UpdatedAt = now
	if route.RouteRequest == nil {
		route.RouteRequest = pgdb.JSONMap{}
	}
	if route.RouteResponse == nil {
		route.RouteResponse = pgdb.JSONMap{}
	}
	if route.Extra == nil {
		route.Extra = pgdb.JSONMap{}
	}
	if err := s.GetDb().Create(&route).Error; err != nil {
		return pgdb.RouteRecord{}, err
	}
	return route, nil
}

func (s *GormStore) UpdateRoute(id int64, route pgdb.RouteRecord) (pgdb.RouteRecord, error) {
	updates := map[string]any{
		"service_key":    route.ServiceKey,
		"service_name":   route.ServiceName,
		"service_addr":   route.ServiceAddr,
		"branch":         route.Branch,
		"commit_id":      route.CommitID,
		"route":          route.Route,
		"route_type":     strings.ToUpper(route.RouteType),
		"route_method":   strings.ToUpper(route.RouteMethod),
		"route_module":   route.RouteModule,
		"route_request":  route.RouteRequest,
		"route_response": route.RouteResponse,
		"title":          route.Title,
		"description":    route.Description,
		"importance_level": normalizeImportance(
			route.Importance,
		),
		"source_file":    route.SourceFile,
		"source_line":    route.SourceLine,
		"parser_name":    route.ParserName,
		"parser_version": route.ParserVersion,
		"extra":          route.Extra,
		"updated_at":     time.Now(),
	}
	res := s.GetDb().Model(&pgdb.RouteRecord{}).
		Where("id = ? AND is_deleted = ?", id, false).
		Updates(updates)
	if res.Error != nil {
		return pgdb.RouteRecord{}, res.Error
	}
	if res.RowsAffected == 0 {
		return pgdb.RouteRecord{}, errors.New("route not found")
	}
	return s.GetRoute(id)
}

func applyRouteFilter(q *gorm.DB, filter RouteFilter) *gorm.DB {
	if filter.ServiceName != "" {
		q = q.Where("service_name = ?", filter.ServiceName)
	}
	if filter.RouteLike != "" {
		q = q.Where("route ILIKE ?", "%"+filter.RouteLike+"%")
	}
	if filter.Keyword != "" {
		like := "%" + filter.Keyword + "%"
		q = q.Where("(title ILIKE ? OR description ILIKE ?)", like, like)
	}
	if filter.RouteMethod != "" {
		q = q.Where("route_method = ?", strings.ToUpper(filter.RouteMethod))
	}
	if filter.RouteType != "" {
		q = q.Where("route_type = ?", strings.ToUpper(filter.RouteType))
	}
	return q
}

func routeKey(r pgdb.RouteRecord) string {
	return strings.Join([]string{r.ServiceName, r.Route, r.RouteMethod, r.RouteType}, "|")
}

func normalizeImportance(level int) int {
	if level < 0 {
		return 0
	}
	if level > 5 {
		return 5
	}
	return level
}
