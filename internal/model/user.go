package model

import (
	"time"
)

type User struct {
	UserID    uint   `gorm:"primaryKey;autoIncrement" json:"userid"`
	Name      string `gorm:"size:100;not null" json:"name"`
	Email     string `gorm:"size:150;uniqueIndex;not null" json:"email"`
	Password  string `gorm:"size:255;not null"`
	CreatedAt time.Time
	UpdatedAt time.Time

	//gorm.Model use this this contain 4 field for db  name  created at updated ar

}
