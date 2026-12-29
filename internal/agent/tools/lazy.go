package tools

import (
	"context"
	"time"

	"gin-learn/internal/agent/sandbox"
)

// 一个任务内的工具串行执行，首次真正读写工作区时才申请沙箱。
type commandRunner interface {
	Exec(context.Context, string, time.Duration) (sandbox.Result, error)
	ExecWithStdin(context.Context, string, []byte, time.Duration) (sandbox.Result, error)
}

type lazySandbox struct {
	acquire func(context.Context) (*sandbox.Docker, error) // worker.go 中提供的获取沙箱的回调
	box     *sandbox.Docker
}

func NewLazySandboxRegistry(acquire func(context.Context) (*sandbox.Docker, error)) *Registry {
	return NewSandboxRegistry(&lazySandbox{acquire: acquire})
}

func (s *lazySandbox) Exec(ctx context.Context, script string, timeout time.Duration) (sandbox.Result, error) {
	return s.ExecWithStdin(ctx, script, nil, timeout)
}

func (s *lazySandbox) ExecWithStdin(ctx context.Context, script string, stdin []byte, timeout time.Duration) (sandbox.Result, error) {
	if s.box == nil {
		box, err := s.acquire(ctx)
		if err != nil {
			return sandbox.Result{}, err
		}
		s.box = box
	}
	return s.box.ExecWithStdin(ctx, script, stdin, timeout)
}
