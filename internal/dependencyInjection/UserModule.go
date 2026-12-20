package dependencyInjection

import (
	handler "VartalapService/internal/modules/user/handler-controller"
	"VartalapService/internal/modules/user/repository"
	"VartalapService/internal/modules/user/service"

	"gorm.io/gorm"
)

func InitializeUserModule(db *gorm.DB) *handler.UserHandler {
	userRepository := repository.NewUserRepository(db)
	userService := service.NewUserService(userRepository)
	userHandler := handler.NewUserHandler(userService)
	return userHandler
}
