package database

import (
	"VartalapService/internal/config"
	"VartalapService/internal/model"
	"context"
	"fmt"
	"log"
	"net"
	"strconv"
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func LoadMySqlDB(cfg *config.Config) (*gorm.DB, error) {
	if cfg.Database.Host == "" || cfg.Database.Port <= 0 ||
		cfg.Database.UserName == "" || cfg.Database.Name == "" {
		return nil, fmt.Errorf("incomplete database configuration: host, port, user, and name are required")
	}

	dsn := (&mysqlDriver.Config{
		User:      cfg.Database.UserName,
		Passwd:    cfg.Database.Password,
		Net:       "tcp",
		Addr:      net.JoinHostPort(cfg.Database.Host, strconv.Itoa(cfg.Database.Port)),
		DBName:    cfg.Database.Name,
		ParseTime: true,
		Loc:       time.Local,
		Params:    map[string]string{"charset": "utf8mb4"},
	}).FormatDSN()

	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		return nil, fmt.Errorf("failed to connect database: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("failed to get database connection: %w", err)
	}

	// Explicit pool limits prevent exhausting MySQL connections under high WebSocket load.
	sqlDB.SetMaxOpenConns(50)
	sqlDB.SetMaxIdleConns(25)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)
	sqlDB.SetConnMaxIdleTime(5 * time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("failed to connect to MySQL at %s: %w", net.JoinHostPort(cfg.Database.Host, strconv.Itoa(cfg.Database.Port)), err)
	}

	log.Printf("MySQL connected successfully (%s/%s)", net.JoinHostPort(cfg.Database.Host, strconv.Itoa(cfg.Database.Port)), cfg.Database.Name)
	return db, nil
}

func RunMySqlMigration(db *gorm.DB) error {
	err := db.AutoMigrate(model.Models...) //Add here to create models  in for large use Migration Queries
	if err != nil {
		return fmt.Errorf("migration failed: %w", err)
	}
	log.Println("Migration successfully")
	return nil
}
