package repository

import (
	"VartalapService/internal/model"

	"gorm.io/gorm"
)

type IUserRepository interface {
	CreateUser(user *model.User) error
	FindAllUsers() ([]model.User, error)
	FindByID(id uint) (*model.User, error)
	Update(user *model.User) error
	Delete(user *model.User) error
}
type UserRepository struct {
	db *gorm.DB
}

func NewUserRepository(db *gorm.DB) *UserRepository {
	return &UserRepository{
		db: db,
	}
}

func (userRepo *UserRepository) CreateUser(user *model.User) error {
	return userRepo.db.Create(user).Error
}

func (userRepo *UserRepository) FindAllUsers() ([]model.User, error) {
	var users []model.User
	err := userRepo.db.Find(&users).Error
	if err != nil {
		return nil, err
	}

	return users, nil
}
func (userRepo *UserRepository) FindByID(id uint) (*model.User, error) {

	var user model.User

	err := userRepo.db.First(&user, id).Error
	if err != nil {
		return nil, err
	}

	return &user, nil
}
func (r *UserRepository) Update(user *model.User) error {
	return r.db.Save(user).Error
}

func (r *UserRepository) Delete(user *model.User) error {
	return r.db.Delete(user).Error
}

// this line give error if interface signate not match with implementaon struct
var _ IUserRepository = (*UserRepository)(nil)
