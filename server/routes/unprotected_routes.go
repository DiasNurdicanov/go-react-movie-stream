package routes

import (
	"go-movie-stream/controllers"

	"github.com/gin-gonic/gin"
)

func SetupUnrotectedRoutes(router *gin.Engine, controller controllers.Controller) {
	router.GET("/movies", controller.GetMovies)
	router.GET("/genres", controller.GetGenres)

	router.POST("/register", controller.RegisterUser)
	router.POST("/login", controller.LoginUser)
	router.POST("/logout", controller.LogoutHandler)
	router.POST("/refresh", controller.RefreshTokenHandler)
}
