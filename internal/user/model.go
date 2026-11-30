// Package user 提供注册、登录和当前用户信息查询。
//
// 按 handler / service / repository / model 四层组织：handler 只做参数绑定和响应，
// service 负责密码哈希与 JWT 签发，repository 负责 SQL，model 与 users 表一一对应。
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
