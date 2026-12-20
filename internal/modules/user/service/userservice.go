package service

import (
	"VartalapService/internal/model"
	"VartalapService/internal/modules/dtos/request"
	"VartalapService/internal/modules/user/repository"
	"fmt"
)

type UserService struct {
	userrepo repository.IUserRepository
}

func NewUserService(userr repository.IUserRepository) *UserService {
	return &UserService{
		userrepo: userr,
	}
}

func (userservice *UserService) CreateUser(user *request.CreateUserRequest) (*model.User, error) {

	newUser := model.User{
		Name:  user.Name,
		Email: user.Email,
	}
	err := userservice.userrepo.CreateUser(&newUser)

	if err != nil {
		return nil, fmt.Errorf("error while creating user: %w", err)
	}
	return &newUser, nil

}
func (userservice *UserService) GetAllUsers() ([]model.User, error) {

	users, err := userservice.userrepo.FindAllUsers()
	if err != nil {
		return nil, err
	}

	return users, nil
}
func (s *UserService) GetUserByID(id uint) (*model.User, error) {

	user, err := s.userrepo.FindByID(id)
	if err != nil {
		return nil, err
	}

	return user, nil
}

func (s *UserService) UpdateUser(id uint, req request.CreateUserRequest) (*model.User, error) {

	user, err := s.userrepo.FindByID(id)
	if err != nil {
		return nil, err
	}

	user.Name = req.Name
	user.Email = req.Email

	err = s.userrepo.Update(user)
	if err != nil {
		return nil, err
	}

	return user, nil
}

func (s *UserService) DeleteUser(id uint) error {

	user, err := s.userrepo.FindByID(id)
	if err != nil {
		return err
	}

	err = s.userrepo.Delete(user)
	if err != nil {
		return err
	}

	return nil
}
