package user

import (
	"context"
	"errors"

	"gin-learn/internal/exception"

	"gorm.io/gorm"
)

type UserRepository struct {
	db *gorm.DB
}

func NewUserRepository(db *gorm.DB) *UserRepository {
	return &UserRepository{db: db}
}

func (r *UserRepository) Create(
	ctx context.Context, user *User,
) error {
	return r.db.WithContext(ctx).Create(user).Error
}

func (r *UserRepository) GetByID(ctx context.Context, id int64) (User, error) {
	var user User
	err := r.db.WithContext(ctx).First(&user, id).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return user, exception.ErrUserNotFound
	}
	return user, err
}

func (r *UserRepository) GetByAccount(ctx context.Context, account string) (*User, error) {
	var user User
	err := r.db.WithContext(ctx).First(&user, "account = ?", account).Error
	return &user, err
}

func (r *UserRepository) GetAll(ctx context.Context) ([]User, error) {
	var users []User
	err := r.db.WithContext(ctx).Find(&users).Error
	return users, err
}
