package bot

import "errors"

var ErrBotNotFound = errors.New("无法找到Bot")
var ErrRemoveFailed = errors.New("删除失败")
var ErrAppendChatHistory = errors.New("添加对话历史失败")
var ErrJobLeaseLost = errors.New("任务租约已失效")
