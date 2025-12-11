package controllers

import "go.mongodb.org/mongo-driver/v2/mongo"

type Controller struct {
	DB *mongo.Client
}

func NewController(db *mongo.Client) *Controller {
	return &Controller{
		DB: db,
	}
}
