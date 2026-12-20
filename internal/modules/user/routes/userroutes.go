package routes

import (
	userHandler "VartalapService/internal/modules/user/handler-controller"

	"github.com/gin-gonic/gin"
)

func UserRoutes(router *gin.Engine, handler *userHandler.UserHandler) {
	userRout := router.Group("api/user")
	{
		userRout.POST("created", handler.CreateUser)
		userRout.GET("getAllUser", handler.GetAllUsers)
		userRout.GET("getUserbyid/:id", handler.GetUserByID)
		userRout.PUT("updateUser/:id", handler.UpdateUser)
		userRout.DELETE("deleteUser/:id", handler.DeleteUser)
	}
}
