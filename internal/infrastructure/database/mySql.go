package database

import (
	"VartalapService/internal/config"
	"VartalapService/internal/entities"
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
	if cfg.Database.DB_Host == "" || cfg.Database.DB_Port <= 0 ||
		cfg.Database.DB_UserName == "" || cfg.Database.DB_Name == "" {
		return nil, fmt.Errorf("incomplete database configuration: host, port, user, and name are required")
	}
	fmt.Println("========== DATABASE CONFIG ==========")
	fmt.Println("DB Host:", cfg.Database.DB_Host)
	fmt.Println("DB Port:", cfg.Database.DB_Port)
	fmt.Println("DB Name:", cfg.Database.DB_Name)
	fmt.Println("DB User:", cfg.Database.DB_UserName)
	fmt.Println("=====================================")
	dsn := (&mysqlDriver.Config{
		User:      cfg.Database.DB_UserName,
		Passwd:    cfg.Database.DB_Password,
		Net:       "tcp",
		Addr:      net.JoinHostPort(cfg.Database.DB_Host, strconv.Itoa(cfg.Database.DB_Port)),
		DBName:    cfg.Database.DB_Name,
		ParseTime: true,
		Loc:       time.Local,
		Params:    map[string]string{"charset": "utf8mb4"},
	}).FormatDSN()
	log.Println(dsn)
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		return nil, fmt.Errorf("failed to connect database: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("failed to get database connection: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("failed to connect to MySQL at %s: %w", net.JoinHostPort(cfg.Database.DB_Host, strconv.Itoa(cfg.Database.DB_Port)), err)
	}

	log.Println("MySQL connected successfully")
	return db, nil
}

func RunMySqlMigration(db *gorm.DB) error {
	err := db.AutoMigrate(&entities.User{})
	if err != nil {
		return fmt.Errorf("migration failed: %w", err)
	}
	log.Println("Migration successfully")
	return nil
}
