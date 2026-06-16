package pgdb

import "time"

type ServiceProject struct {
	ID          int64     `json:"id" gorm:"column:id;primaryKey"`
	ProjectName string    `json:"project_name" gorm:"column:project_name"`
	ProjectPath string    `json:"project_path" gorm:"column:project_path"`
	CreatedAt   time.Time `json:"created_at" gorm:"column:created_at"`
	UpdatedAt   time.Time `json:"updated_at" gorm:"column:updated_at"`
}

func (ServiceProject) TableName() string {
	return "service_projects"
}
