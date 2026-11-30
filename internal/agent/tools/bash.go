package tools

import (
	"context"
	"time"

	"gin-learn/internal/agent/sandbox"
)

type BashArgs struct {
	Command    string `json:"command" jsonschema:"required" jsonschema_description:"要执行的 shell 命令（/bin/bash -lc），支持管道、重定向、&&"`
	TimeoutSec int    `json:"timeout_sec,omitempty" jsonschema_description:"超时秒数，默认 60"`
}

func newBashTool(box *sandbox.Docker) func(context.Context, BashArgs) (string, error) {
	return func(ctx context.Context, in BashArgs) (string, error) {
		res, err := box.Exec(ctx, in.Command, time.Duration(in.TimeoutSec)*time.Second)
		if err != nil {
			return "", err
		}
		return res.Text(), nil
	}
}
