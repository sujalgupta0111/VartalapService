package database

import (
	"VartalapService/internal/config"

	"gorm.io/gorm"
)

func LoadDatabase(cfg *config.Config) (*gorm.DB, error) {
	db, err := LoadMySqlDB(cfg)
	if err != nil {
		return nil, err
	}
	if err := RunMySqlMigration(db); err != nil {
		sqlDB, dbErr := db.DB()
		if dbErr == nil {
			_ = sqlDB.Close()
		}
		return nil, err
	}

	return db, nil
}
