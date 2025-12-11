package controllers

import (
	"context"
	"errors"
	"go-movie-stream/database"
	"go-movie-stream/models"
	"go-movie-stream/utils"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/tmc/langchaingo/llms/openai"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

var validate = validator.New()

func (cfg Controller) GetMovies(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c, 100*time.Second)
	defer cancel()

	var movies []models.Movie

	movieCollection := database.OpenCollection("movies", cfg.DB)

	cursor, err := movieCollection.Find(ctx, bson.M{})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch movies"})
		return
	}
	defer cursor.Close(ctx)

	if err := cursor.All(ctx, &movies); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode movies"})
		return
	}

	c.JSON(http.StatusOK, movies)
}

func (cfg Controller) GetMovie(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c, 100*time.Second)
	defer cancel()

	movieID := c.Param("imdb_id")

	if movieID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "IMDB_ID is required"})
		return
	}

	var movie models.Movie
	movieCollection := database.OpenCollection("movies", cfg.DB)

	err := movieCollection.FindOne(ctx, bson.M{"imdb_id": movieID}).Decode(&movie)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Movie not found"})
		return
	}

	c.JSON(http.StatusOK, movie)
}

func (cfg Controller) AddMovie(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c, 100*time.Second)
	defer cancel()

	var movie models.Movie

	if err := c.ShouldBindJSON(&movie); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid input"})
		return
	}

	if err := validate.Struct(movie); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Validation failed", "details": err.Error()})
		return
	}

	movieCollection := database.OpenCollection("movies", cfg.DB)

	result, err := movieCollection.InsertOne(ctx, movie)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to add movie"})
		return
	}

	c.JSON(http.StatusCreated, result)
}

func (cfg Controller) UpdateMovieReview(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c, 100*time.Second)
	defer cancel()

	role, err := utils.GetUserRoleFromContext(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Role not found in context"})
		return
	}

	if role != "ADMIN" {
		c.JSON(http.StatusForbidden, gin.H{"error": "User must be part of the ADMIN group"})
		return
	}

	movieId := c.Param("imdb_id")
	if movieId == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Movie ID is required"})
		return
	}

	var req struct {
		AdminReview string `json:"admin_review"`
	}

	var res struct {
		RankingName string `json:"ranking_name"`
		AdminReview string `json:"admin_review"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	sentiment, rankVal, err := GetReviewRanking(req.AdminReview, cfg.DB, c)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	filter := bson.M{"imdb_id": movieId}

	update := bson.M{
		"$set": bson.M{
			"admin_review": req.AdminReview,
			"ranking": bson.M{
				"ranking_value": rankVal,
				"ranking_name":  sentiment,
			},
		},
	}

	movieCollection := database.OpenCollection("movies", cfg.DB)

	result, err := movieCollection.UpdateOne(ctx, filter, update)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update movie"})
		return
	}

	if result.MatchedCount == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "Movie not found"})
		return
	}

	res.AdminReview = req.AdminReview
	res.RankingName = sentiment

	c.JSON(http.StatusOK, res)
}

func GetReviewRanking(adminReview string, client *mongo.Client, c *gin.Context) (string, int, error) {
	rankings, err := GetRankings(adminReview, client, c)
	if err != nil {
		return "", 0, err
	}

	sentimentDelimited := ""

	for _, rarking := range rankings {
		if rarking.RankingValue != 999 {
			sentimentDelimited += rarking.RankingName + ","
		}
	}

	sentimentDelimited = strings.Trim(sentimentDelimited, ",")

	basePromptTemplate := os.Getenv("BASE_PROMPT_TEMPLATE")
	openaiApiKey := os.Getenv("OPENAI_API_KEY")

	if openaiApiKey == "" {
		return "", 0, errors.New("could not read OPENAI_API_KEY")
	}

	llm, err := openai.New(openai.WithToken(openaiApiKey))
	if err != nil {
		return "", 0, err
	}

	basePrompt := strings.Replace(basePromptTemplate, "{rankings}", sentimentDelimited, 1)

	response, err := llm.Call(context.Background(), basePrompt+adminReview)
	if err != nil {
		return "", 0, err
	}

	rankVal := 0
	for _, ranking := range rankings {
		if ranking.RankingName == response {
			rankVal = ranking.RankingValue
			break
		}
	}

	return response, rankVal, nil
}

func GetRankings(adminReview string, client *mongo.Client, c *gin.Context) ([]models.Ranking, error) {
	ctx, cancel := context.WithTimeout(c, 100*time.Second)
	defer cancel()

	var rankings []models.Ranking

	rankingsCollection := database.OpenCollection("rankings", client)
	cursor, err := rankingsCollection.Find(ctx, bson.M{})
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	if err := cursor.All(ctx, &rankings); err != nil {
		return nil, err
	}

	return rankings, nil
}

func (cfg *Controller) GetRecommendedMovies(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c, 100*time.Second)
	defer cancel()

	userId, err := utils.GetUserIdFromContext(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "UserID not found"})
		return
	}

	favoriteGenres, err := GetUsersFavoriteGenres(userId, cfg.DB, c)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	var recommendedMovieLimitVal int64 = 5
	recommendedMovieLimitStr := os.Getenv("RECOMMENDED_MOVIE_LIMIT")

	if recommendedMovieLimitStr != "" {
		recommendedMovieLimitVal, _ = strconv.ParseInt(recommendedMovieLimitStr, 10, 64)
	}

	findOptions := options.Find()
	findOptions.SetSort(bson.D{{Key: "ranking.ranking_value", Value: 1}})
	findOptions.SetLimit(recommendedMovieLimitVal)

	filter := bson.M{"genre.genre_name": bson.M{"$in": favoriteGenres}}

	movieCollection := database.OpenCollection("movies", cfg.DB)

	cursor, err := movieCollection.Find(ctx, filter, findOptions)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch recommended movies"})
		return
	}
	defer cursor.Close(ctx)

	var recommendedMovies []models.Movie
	if err := cursor.All(ctx, &recommendedMovies); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode recommended movies"})
		return
	}

	c.JSON(http.StatusOK, recommendedMovies)
}

func GetUsersFavoriteGenres(userId string, client *mongo.Client, c *gin.Context) ([]string, error) {
	ctx, cancel := context.WithTimeout(c, 100*time.Second)
	defer cancel()

	filter := bson.M{"user_id": userId}
	projection := bson.M{
		"favorite_genres.genre_name": 1,
		"_id":                        0,
	}

	opts := options.FindOne().SetProjection(projection)
	userCollection := database.OpenCollection("users", client)

	var result bson.M

	err := userCollection.FindOne(ctx, filter, opts).Decode(&result)
	if err != nil {
		if err == mongo.ErrNoDocuments {
			return []string{}, nil
		}
		return nil, err
	}

	favGenresArray, ok := result["favorite_genres"].(bson.A)
	if !ok {
		return []string{}, errors.New("unable to retrieve favorite genres for user")
	}

	var genreNames []string

	for _, item := range favGenresArray {
		if genreMap, ok := item.(bson.D); ok {
			for _, elem := range genreMap {
				if elem.Key == "genre_name" {
					if name, ok := elem.Value.(string); ok {
						genreNames = append(genreNames, name)
					}
				}
			}
		}
	}

	return genreNames, nil
}

func (cfg *Controller) GetGenres(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c, 100*time.Second)
	defer cancel()

	genreCollection := database.OpenCollection("genres", cfg.DB)

	cursor, err := genreCollection.Find(ctx, bson.M{})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch genres"})
		return
	}
	defer cursor.Close(ctx)

	var genres []models.Genre
	if err := cursor.All(ctx, &genres); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode genres"})
		return
	}

	c.JSON(http.StatusOK, genres)
}
