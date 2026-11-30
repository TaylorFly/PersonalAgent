package user

import (
	"context"
	"errors"
	"log/slog"

	"gin-learn/internal/util"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type UserService struct {
	r       *UserRepository
	manager *util.Manager
}

func NewUserService(r *UserRepository, manager *util.Manager) *UserService {
	return &UserService{r, manager}
}

func (s *UserService) GetByID(ctx context.Context, id int64) (User, error) {
	user, err := s.r.GetByID(ctx, id)
	if err != nil && !errors.Is(err, ErrUserNotFound) {
		slog.Error("查询用户失败", "userID", id, "err", err)
	}
	return user, err
}

func (s *UserService) Register(ctx context.Context, user *UserRegisterRequest) error {
	account := user.Account
	password := user.Password
	checkPassword := user.CheckPassword
	if password != checkPassword {
		slog.Debug("注册密码确认不一致", "err", ErrParamError)
		return ErrParamError
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(user.Password), bcrypt.DefaultCost)
	if err != nil {
		slog.Error("生成密码哈希失败", "err", err)
		return ErrInternalError
	}
	ret := User{
		Account:  account,
		Password: string(hash),
	}

	err = s.r.Create(ctx, &ret)
	if err != nil {
		slog.Warn("用户注册失败", "err", err)
	} else {
		slog.Info("用户注册成功", "userID", ret.ID)
	}
	return err
}

func (s *UserService) Login(ctx context.Context, userLoginReq *UserLoginRequest) (string, error) {
	user, err := s.r.GetByAccount(ctx, userLoginReq.Account)
	if err != nil || user == nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			slog.Info("登录账号不存在", "err", err)
		} else {
			slog.Error("查询登录用户失败", "err", err)
		}
		return "", err
	}
	err = bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(userLoginReq.Password))
	if err != nil {
		if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
			slog.Info("用户登录失败", "userID", user.ID, "err", err)
		} else {
			slog.Error("校验密码哈希失败", "userID", user.ID, "err", err)
		}
		return "", errors.New("wrong password")
	}

	token, err := s.manager.Issue(user.ID)
	if err != nil {
		slog.Error("签发登录凭证失败", "userID", user.ID, "err", err)
		return "", err
	}
	slog.Info("用户登录成功", "userID", user.ID)
	return token, nil
}
