package routes

import (
	"go-movie-stream/controllers"
	"go-movie-stream/middleware"

	"github.com/gin-gonic/gin"
)

func SetupProtectedRoutes(router *gin.Engine, controller controllers.Controller) {
	authGroup := router.Group("")
	authGroup.Use(middleware.AuthMiddleware)
	authGroup.GET("/movies/:imdb_id", controller.GetMovie)
	authGroup.POST("/movies", controller.AddMovie)
	authGroup.GET("/movies/recommended", controller.GetRecommendedMovies)
	authGroup.PATCH("/movies/:imdb_id/review", controller.UpdateMovieReview)
}
