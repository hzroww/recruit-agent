package model

import (
	"time"

	"gorm.io/datatypes"
)

// CandidateModel — MySQL candidates 表
type CandidateModel struct {
	ID           uint           `gorm:"primaryKey" json:"id"`
	JobID        uint           `gorm:"index;not null" json:"job_id"`
	Name         string         `gorm:"size:128;not null" json:"name"`
	ResumeText   string         `gorm:"type:mediumtext;not null" json:"-"`
	FileName     string         `gorm:"size:255" json:"file_name"`
	Status       string         `gorm:"size:16;default:pending" json:"status"`
	OverallScore *int           `json:"overall_score"`
	Tier         string         `gorm:"size:16" json:"tier"`
	Assessment   datatypes.JSON `gorm:"type:json" json:"assessment"`
	Decision     datatypes.JSON `gorm:"type:json" json:"decision"`
	ErrorMessage string         `gorm:"type:text" json:"-"`
	CreatedAt    time.Time      `json:"uploaded_at"`
	UpdatedAt    time.Time      `json:"-"`
}

func (CandidateModel) TableName() string { return "candidates" }

// CreateCandidateRequest 提交候选人请求
type CreateCandidateRequest struct {
	Name       string `json:"name"`
	ResumeText string `json:"resume_text"`
}
