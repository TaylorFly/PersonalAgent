package service

import (
	"context"
	"errors"
	"gin-learn/internal/exception"
	"gin-learn/internal/model"
	"gin-learn/internal/repository"
	"gin-learn/internal/util"

	"golang.org/x/crypto/bcrypt"
)

type UserService struct {
	r       *repository.UserRepository
	manager *util.Manager
}

func NewUserService(r *repository.UserRepository, manager *util.Manager) *UserService {
	return &UserService{r, manager}
}

func (s *UserService) GetByID(ctx context.Context, id int64) (model.User, error) {
	return s.r.GetByID(ctx, id)
}

func (s *UserService) GetAll(ctx context.Context) ([]model.User, error) {
	return s.r.GetAll(ctx)
}

func (s *UserService) Register(ctx context.Context, user *model.UserRegisterRequest) error {
	account := user.Account
	password := user.Password
	checkPassword := user.CheckPassword
	if password != checkPassword {
		return exception.ErrParamError
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(user.Password), bcrypt.DefaultCost)
	if err != nil {
		return exception.ErrInternalError
	}
	ret := model.User{
		Account:  account,
		Password: string(hash),
	}

	err = s.r.Create(ctx, &ret)
	return err
}

func (s *UserService) Login(ctx context.Context, userLoginReq *model.UserLoginRequest) (string, error) {
	user, err := s.r.GetByAccount(ctx, userLoginReq.Account)
	if err != nil || user == nil {
		return "", err
	}
	err = bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(userLoginReq.Password))
	if err != nil {
		return "", errors.New("wrong password")
	}

	token, _ := s.manager.Issue(user.ID)
	return token, nil
}
