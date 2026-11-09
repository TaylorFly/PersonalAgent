package user

import "time"

type User struct {
	ID        int64     `gorm:"primaryKey" json:"id"`
	Account   string    `gorm:"size:64;uniqueIndex:uk_users_account" json:"account"`
	Password  string    `gorm:"size:100" json:"-"`
	Age       int       `gorm:"not null" json:"age"`
	CreatedAt time.Time `json:"created_at"`
}

type UserRegisterRequest struct {
	Account       string `json:"account"`
	Password      string `json:"password"`
	CheckPassword string `json:"check_password"`
}

type UserLoginRequest struct {
	Account  string `json:"account"`
	Password string `json:"password"`
}
