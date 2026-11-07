package main

import (
	"gin-learn/internal/handler"
	"gin-learn/internal/model"
	"gin-learn/internal/repository"
	"gin-learn/internal/router"
	"gin-learn/internal/service"
	"gin-learn/internal/util"
	"log"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

const secret = "gin-learn-secret-fdkki89rqwehufuas69ry3gqsfd"

func main() {
	db, err := gorm.Open(sqlite.Open("demo.db"), &gorm.Config{})
	if err != nil {
		log.Fatal(err)
	}
	if err := db.AutoMigrate(&model.User{}); err != nil {
		log.Fatal(err)
	}
	manager, _ := util.NewManager(secret)

	repo := repository.NewUserRepository(db)
	userService := service.NewUserService(repo, manager)
	userHandler := handler.NewUserHandler(userService)

	r := router.NewRouter(userHandler, manager)

	log.Fatal(r.Run(":8080"))
}
