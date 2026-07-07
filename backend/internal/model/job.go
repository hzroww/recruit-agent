package model

import (
	"time"

	"gorm.io/datatypes"
)

// JobModel — MySQL jobs 表
type JobModel struct {
	ID               uint           `gorm:"primaryKey" json:"id"`
	UserID           uint           `gorm:"index;not null" json:"user_id"`
	Title            string         `gorm:"size:255;not null" json:"title"`
	Type             string         `gorm:"size:16;not null" json:"type"` // "tech" | "non-tech"
	Description      string         `gorm:"type:text;not null" json:"description"`
	Requirements     string         `gorm:"type:text" json:"requirements,omitempty"`
	Responsibilities string         `gorm:"type:text" json:"responsibilities,omitempty"`
	ScoringConfig    datatypes.JSON `gorm:"type:json" json:"scoring_config"`
	ScoringReady     bool           `gorm:"default:false" json:"scoring_ready"`
	CreatedAt        time.Time      `json:"created_at"`
	CandidateCount   int            `gorm:"-" json:"candidate_count"` // 查询时计算
}

func (JobModel) TableName() string { return "jobs" }

// CreateJobRequest 创建岗位请求
type CreateJobRequest struct {
	Title            string `json:"title"`
	Type             string `json:"type"`
	Description      string `json:"description"`
	Requirements     string `json:"requirements,omitempty"`
	Responsibilities string `json:"responsibilities,omitempty"`
}
