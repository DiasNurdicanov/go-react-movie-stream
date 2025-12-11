package controllers

import (
	"context"
	"fmt"
	"go-movie-stream/database"
	"go-movie-stream/models"
	"go-movie-stream/utils"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"golang.org/x/crypto/bcrypt"
)

func HashPassword(password string) (string, error) {
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}

	return string(hashedPassword), nil
}

func (cfg Controller) RegisterUser(c *gin.Context) {
	var user models.User

	if err := c.ShouldBindJSON(&user); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid input"})
		return
	}

	validate := validator.New()
	if err := validate.Struct(user); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Validation failed", "details": err.Error()})
		return
	}

	hashedPassword, err := HashPassword(user.Password)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to hash password"})
		return
	}

	ctx, cancel := context.WithTimeout(c, 100*time.Second)
	defer cancel()

	usersCollection := database.OpenCollection("users", cfg.DB)

	count, err := usersCollection.CountDocuments(ctx, bson.M{"email": user.Email})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to check existing user"})
		return
	}
	if count > 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "User already exists"})
		return
	}

	user.UserID = bson.NewObjectID().Hex()
	user.CreatedAt = time.Now()
	user.UpdatedAt = time.Now()
	user.Password = hashedPassword

	result, err := usersCollection.InsertOne(ctx, user)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save user"})
		return
	}

	c.JSON(http.StatusCreated, result)
}

func (cfg Controller) LoginUser(c *gin.Context) {
	var userLogin models.UserLogin

	if err := c.ShouldBindJSON(&userLogin); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid input data"})
		return
	}

	ctx, cancel := context.WithTimeout(c, 100*time.Second)
	defer cancel()

	usersCollection := database.OpenCollection("users", cfg.DB)

	var foundUser models.User

	err := usersCollection.FindOne(ctx, bson.M{"email": userLogin.Email}).Decode(&foundUser)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid credentials"})
		return
	}

	err = bcrypt.CompareHashAndPassword([]byte(foundUser.Password), []byte(userLogin.Password))
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid credentials"})
		return
	}

	token, refreshToken, err := utils.GenerateAllTokens(
		foundUser.UserID,
		foundUser.FirstName,
		foundUser.LastName,
		foundUser.Email,
		foundUser.Role,
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate tokens"})
		return
	}

	err = utils.UpdateAllTokens(foundUser.UserID, token, refreshToken, cfg.DB, c)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update user tokens"})
		return
	}

	http.SetCookie(c.Writer, &http.Cookie{
		Name:     "access_token",
		Value:    token,
		Path:     "/",
		MaxAge:   86400,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteNoneMode,
	})

	http.SetCookie(c.Writer, &http.Cookie{
		Name:     "refresh_token",
		Value:    refreshToken,
		Path:     "/",
		MaxAge:   604800,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteNoneMode,
	})

	c.JSON(http.StatusOK, models.UserResponse{
		UserID:    foundUser.UserID,
		FirstName: foundUser.FirstName,
		LastName:  foundUser.LastName,
		Email:     foundUser.Email,
		Role:      foundUser.Role,
		// Token:          token,
		// RefreshToken:   refreshToken,
		FavoriteGenres: foundUser.FavoriteGenres,
	})
}

func (cfg *Controller) LogoutHandler(c *gin.Context) {

	// Clear the access_token cookie

	var UserLogout struct {
		UserId string `json:"user_id"`
	}

	err := c.ShouldBindJSON(&UserLogout)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request payload"})
		return
	}

	fmt.Println("User ID from Logout request:", UserLogout.UserId)

	err = utils.UpdateAllTokens(UserLogout.UserId, "", "", cfg.DB, c) // Clear tokens in the database
	// Optionally, you can also remove the user session from the database if needed

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error logging out"})
		return
	}
	// c.SetCookie(
	// 	"access_token",
	// 	"",
	// 	-1, // MaxAge negative → delete immediately
	// 	"/",
	// 	"localhost", // Adjust to your domain
	// 	true,        // Use true in production with HTTPS
	// 	true,        // HttpOnly
	// )
	http.SetCookie(c.Writer, &http.Cookie{
		Name:  "access_token",
		Value: "",
		Path:  "/",
		// Domain:   "localhost",
		MaxAge:   -1,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteNoneMode,
	})

	// // Clear the refresh_token cookie
	// c.SetCookie(
	// 	"refresh_token",
	// 	"",
	// 	-1,
	// 	"/",
	// 	"localhost",
	// 	true,
	// 	true,
	// )
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     "refresh_token",
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteNoneMode,
	})

	c.JSON(http.StatusOK, gin.H{"message": "Logged out successfully"})

}

func (cfg *Controller) RefreshTokenHandler(c *gin.Context) {
	var ctx, cancel = context.WithTimeout(c, 100*time.Second)
	defer cancel()

	refreshToken, err := c.Cookie("refresh_token")

	if err != nil {
		fmt.Println("error", err.Error())
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unable to retrieve refresh token from cookie"})
		return
	}

	claim, err := utils.ValidateRefreshToken(refreshToken)
	if err != nil || claim == nil {
		fmt.Println("error", err.Error())
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid or expired refresh token"})
		return
	}

	var userCollection *mongo.Collection = database.OpenCollection("users", cfg.DB)

	var user models.User
	err = userCollection.FindOne(ctx, bson.D{{Key: "user_id", Value: claim.UserID}}).Decode(&user)

	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not found"})
		return
	}

	newToken, newRefreshToken, _ := utils.GenerateAllTokens(user.Email, user.FirstName, user.LastName, user.Role, user.UserID)
	err = utils.UpdateAllTokens(user.UserID, newToken, newRefreshToken, cfg.DB, c)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error updating tokens"})
		return
	}

	c.SetCookie("access_token", newToken, 86400, "/", "localhost", true, true)          // expires in 24 hours
	c.SetCookie("refresh_token", newRefreshToken, 604800, "/", "localhost", true, true) //expires in 1 week

	c.JSON(http.StatusOK, gin.H{"message": "Tokens refreshed"})
}
