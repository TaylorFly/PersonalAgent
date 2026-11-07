package model

type User struct {
	ID       int64  `gorm:"primaryKey" json:"id"`
	Account  string `json:"account"`
	Password string `json:"-"`
	Age      int    `gorm:"not null" json:"age"`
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
