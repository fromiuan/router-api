package pgdb

import "time"

type ScanTask struct {
	ID          int64      `json:"id" gorm:"column:id;primaryKey"`
	ProjectName string     `json:"project_name" gorm:"column:project_name"`
	RepoURL     string     `json:"repo_url" gorm:"column:repo_url"`
	Branch      string     `json:"branch" gorm:"column:branch"`
	CommitID    string     `json:"commit_id" gorm:"column:commit_id"`
	Status      string     `json:"status" gorm:"column:status"`
	TriggerType string     `json:"trigger_type" gorm:"column:trigger_type"`
	ErrorMsg    string     `json:"error_msg" gorm:"column:error_msg"`
	StartedAt   *time.Time `json:"started_at" gorm:"column:started_at"`
	FinishedAt  *time.Time `json:"finished_at" gorm:"column:finished_at"`
	CreatedAt   time.Time  `json:"created_at" gorm:"column:created_at"`
	UpdatedAt   time.Time  `json:"updated_at" gorm:"column:updated_at"`
}

func (ScanTask) TableName() string {
	return "scan_tasks"
}
