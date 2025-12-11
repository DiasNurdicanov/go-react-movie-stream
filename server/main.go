package main

import (
	"context"
	"fmt"
	"go-movie-stream/controllers"
	"go-movie-stream/database"
	"go-movie-stream/routes"
	"log"
	"os"
	"strings"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

func main() {
	err := godotenv.Load(".env")
	if err != nil {
		log.Println("Warning: unable to fund .env")
	}

	router := gin.Default()

	allowedOrigins := os.Getenv("ALLOWED_ORIGINS")

	var origins []string
	if allowedOrigins != "" {
		origins = strings.Split(allowedOrigins, ",")
		for i := range origins {
			origins[i] = strings.TrimSpace(origins[i])
			log.Println("Allowed Origin:", origins[i])
		}
	} else {
		origins = []string{"http://localhost:5173"}
		log.Println("Allowed Origin: http://localhost:5173")
	}

	config := cors.Config{}
	config.AllowOrigins = origins
	config.AllowMethods = []string{"GET", "POST", "PATCH", "PUT", "DELETE", "OPTIONS"}
	//config.AllowHeaders = []string{"Origin", "Content-Type", "Accept", "Authorization"}
	config.AllowHeaders = []string{"Origin", "Content-Type", "Authorization"}
	config.ExposeHeaders = []string{"Content-Length"}
	config.AllowCredentials = true
	config.MaxAge = 12 * time.Hour

	router.Use(cors.New(config))
	router.Use(gin.Logger())

	db := database.Connect()

	if err := db.Ping(context.Background(), nil); err != nil {
		log.Fatalf("Failed to reach server: %v", err)
	}

	defer func() {
		err := db.Disconnect(context.Background())
		if err != nil {
			log.Fatalf("Failed to disconnected from MongoDB: %v", err)
		}
	}()

	controller := controllers.NewController(db)
	routes.SetupUnrotectedRoutes(router, *controller)
	routes.SetupProtectedRoutes(router, *controller)

	if err := router.Run(":8080"); err != err {
		fmt.Println("Failed to started server", err)
	}
}
