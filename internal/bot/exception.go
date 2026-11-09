package bot

import "errors"

var ErrBotNotFound = errors.New("无法找到Bot")
var ErrRemoveFailed = errors.New("删除失败")
