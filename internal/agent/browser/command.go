package browser

import (
	"encoding/json"
	"errors"
	"fmt"
)

var (
	// ErrBusy 表示当前无法取得浏览器资源或页面控制权。
	ErrBusy = errors.New("BROWSER_BUSY：浏览器繁忙，请稍后再试，本轮不要重试")
	// ErrUserRequired 表示当前步骤需要用户接管，调用方应保留页面供用户操作。
	ErrUserRequired = errors.New("USER_REQUIRED，请交给用户操作")
)

// MaxStateBytes 是单个用户的网站状态 JSON 允许占用的最大字节数。
const MaxStateBytes = 2 << 20

// Action 是 Agent 可以请求的页面操作。工具名由 browser_ 和操作名组成。
type Action string

const (
	ActionOpen     Action = "open"
	ActionFollow   Action = "follow"
	ActionClick    Action = "click"
	ActionFill     Action = "fill"
	ActionSelect   Action = "select"
	ActionPress    Action = "press"
	ActionScroll   Action = "scroll"
	ActionWait     Action = "wait"
	ActionBack     Action = "back"
	ActionSnapshot Action = "snapshot"
	ActionClose    Action = "close" // 关闭当前标签页
)

// Snapshot 是一次 Agent 页面操作的结果。
// MarkedImage 供模型识别控件，PreviewImage 供上层推送前端预览（可能为空）。
type Snapshot struct {
	Text         string
	MarkedImage  string // Base64 JPEG
	PreviewImage []byte // 原始 JPEG 字节
}

// commandOp 将服务管理命令与 Agent 可调用的页面操作分开。
type commandOp string

const (
	opStartSession commandOp = "start"
	opRenewSession commandOp = "renew"
	opNewPage      commandOp = "newPage"
	opDropPage     commandOp = "drop"
	opCheckpoint   commandOp = "checkpoint"
	opManual       commandOp = "manual"
	opComplete     commandOp = "complete"
	opRead         commandOp = "read"
)

// pageCommand 只转换可以直接转发的网页操作。ActionClose 由 Tab 在本地处理。
func (a Action) pageCommand(value, ref string) (command, error) {
	switch a {
	case ActionScroll:
		if value != "down" && value != "up" {
			return command{}, errors.New("滚动方向应为 up 或 down")
		}
	case ActionOpen, ActionFollow, ActionClick, ActionFill, ActionSelect,
		ActionPress, ActionWait, ActionBack, ActionSnapshot:
	default:
		return command{}, fmt.Errorf("未知浏览器操作 %q", a)
	}
	return command{Op: commandOp(a), Value: value, Ref: ref}, nil
}

// command 是发给浏览器服务的请求。会话管理命令只需定位到 ID，页面操作还需指定 Tab。
type command struct {
	Tab   string          `json:"tab,omitempty"`   // 当前会话中的标签页 ID
	Input *Input          `json:"input,omitempty"` // manual 命令携带的侧栏操作
	Ref   string          `json:"ref,omitempty"`   // 网页快照中的控件编号
	State json.RawMessage `json:"state,omitempty"` // start 时恢复的网站状态
	Op    commandOp       `json:"op"`              // 浏览器服务识别的命令名
	ID    string          `json:"id"`              // userSession.id
	Value string          `json:"value,omitempty"` // 操作参数
}

// response 是浏览器服务的命令结果。Error 表示操作失败，Warning 表示操作可继续但有提示。
type response struct {
	Warning     string          `json:"warning"`
	Origin      string          `json:"origin"`
	State       json.RawMessage `json:"state"`
	Text        string          `json:"text"`
	Image       []byte          `json:"image"`
	MarkedImage string          `json:"markedImage"`
	Error       string          `json:"error"`
}
