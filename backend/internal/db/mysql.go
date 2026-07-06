package db

import (
	"log"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"muilAgent/internal/config"
	backendmodel "muilAgent/backend/internal/model"
)

// NewMySQL 创建 GORM 数据库连接并执行 AutoMigrate。
func NewMySQL(cfg *config.Config) (*gorm.DB, error) {
	db, err := gorm.Open(mysql.Open(cfg.DatabaseURL), &gorm.Config{})
	if err != nil {
		return nil, err
	}

	// AutoMigrate 自动建表
	if err := db.AutoMigrate(
		&backendmodel.User{},
		&backendmodel.JobModel{},
		&backendmodel.CandidateModel{},
	); err != nil {
		return nil, err
	}

	log.Println("database migrated successfully")
	return db, nil
}
