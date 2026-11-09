package main

import (
	"gin-learn/internal/router"
	"gin-learn/internal/user"
	"gin-learn/internal/util"
	"log"
	"os"

	"github.com/joho/godotenv"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

const secret = "gin-learn-secret-fdkki89rqwehufuas69ry3gqsfd"

func main() {
	_ = godotenv.Load() // 没 .env 就用已有环境变量
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal("缺少环境变量 DATABASE_URL")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatal(err)
	}
	manager, _ := util.NewManager(secret)

	repo := user.NewUserRepository(db)
	userService := user.NewUserService(repo, manager)
	userHandler := user.NewUserHandler(userService)

	r := router.NewRouter(userHandler, manager)

	log.Fatal(r.Run(":8080"))
}
