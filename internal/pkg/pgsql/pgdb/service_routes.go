package pgdb

import (
	"database/sql/driver"
	"encoding/json"
	"time"
)

type JSONMap map[string]any

func (m JSONMap) Value() (driver.Value, error) {
	if m == nil {
		return []byte("{}"), nil
	}
	return json.Marshal(m)
}

func (m *JSONMap) Scan(value any) error {
	if value == nil {
		*m = JSONMap{}
		return nil
	}
	var data []byte
	switch v := value.(type) {
	case []byte:
		data = v
	case string:
		data = []byte(v)
	default:
		data, _ = json.Marshal(v)
	}
	if len(data) == 0 {
		*m = JSONMap{}
		return nil
	}
	return json.Unmarshal(data, m)
}

type RouteRecord struct {
	ID            int64     `json:"id" gorm:"column:id;primaryKey"`
	ServiceKey    string    `json:"service_key" gorm:"column:service_key"`
	ServiceName   string    `json:"service_name" gorm:"column:service_name"`
	ServiceAddr   string    `json:"service_addr" gorm:"column:service_addr"`
	Branch        string    `json:"branch" gorm:"column:branch"`
	CommitID      string    `json:"commit_id" gorm:"column:commit_id"`
	Route         string    `json:"route" gorm:"column:route"`
	RouteType     string    `json:"route_type" gorm:"column:route_type"`
	RouteMethod   string    `json:"route_method" gorm:"column:route_method"`
	RouteModule   string    `json:"route_module" gorm:"column:route_module"`
	RouteRequest  JSONMap   `json:"route_request" gorm:"column:route_request;type:jsonb"`
	RouteResponse JSONMap   `json:"route_response" gorm:"column:route_response;type:jsonb"`
	Title         string    `json:"title" gorm:"column:title"`
	Description   string    `json:"description" gorm:"column:description"`
	Importance    int       `json:"importance_level" gorm:"column:importance_level"`
	SourceType    string    `json:"source_type" gorm:"column:source_type"`
	SourceFile    string    `json:"source_file" gorm:"column:source_file"`
	SourceLine    int       `json:"source_line" gorm:"column:source_line"`
	ParserName    string    `json:"parser_name" gorm:"column:parser_name"`
	ParserVersion string    `json:"parser_version" gorm:"column:parser_version"`
	Extra         JSONMap   `json:"extra" gorm:"column:extra;type:jsonb"`
	IsDeleted     bool      `json:"is_deleted" gorm:"column:is_deleted"`
	CreatedAt     time.Time `json:"created_at" gorm:"column:created_at"`
	UpdatedAt     time.Time `json:"updated_at" gorm:"column:updated_at"`
}

func (RouteRecord) TableName() string {
	return "service_routes"
}
