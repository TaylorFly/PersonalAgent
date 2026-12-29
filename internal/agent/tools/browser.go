package tools

import (
	"context"

	"gin-learn/internal/agent/browser"
)

// RegisterBrowser 将浏览器工具注册到 reg。do 由 Worker 提供，接收页面操作、参数值和控件编号。
func RegisterBrowser(reg *Registry, do func(ctx context.Context, op browser.Action, value, ref string) (string, error)) {
	type open struct {
		URL string `json:"url"`
	}
	type target struct {
		Ref string `json:"ref"`
	}
	type input struct {
		Ref  string `json:"ref"`
		Text string `json:"text"`
	}
	type press struct {
		Ref string `json:"ref"`
		Key string `json:"key" jsonschema:"enum=Enter,enum=Tab,enum=Escape,enum=ArrowDown,enum=ArrowUp"`
	}
	type scroll struct {
		Direction string `json:"direction" jsonschema:"enum=up,enum=down"`
	}
	type wait struct {
		Text string `json:"text"`
	}

	reg.Add("browser_open", "打开 HTTP 或 HTTPS 网页，返回可见文字和控件编号。操作后使用新编号。", func(ctx context.Context, in open) (string, error) {
		return do(ctx, browser.ActionOpen, in.URL, "")
	})
	reg.Add("browser_follow", "按编号跟随网页链接。", func(ctx context.Context, in target) (string, error) {
		return do(ctx, browser.ActionFollow, "", in.Ref)
	})
	reg.Add("browser_click", "点击按钮或控件。涉及提交、购买和删除时请用户接管。", func(ctx context.Context, in target) (string, error) {
		return do(ctx, browser.ActionClick, "", in.Ref)
	})
	reg.Add("browser_fill", "填写普通输入框，禁止输入密码、验证码或其他凭据。", func(ctx context.Context, in input) (string, error) {
		return do(ctx, browser.ActionFill, in.Text, in.Ref)
	})
	reg.Add("browser_select", "按选项显示文字选择下拉项。", func(ctx context.Context, in input) (string, error) {
		return do(ctx, browser.ActionSelect, in.Text, in.Ref)
	})
	reg.Add("browser_press", "在指定控件上按键。", func(ctx context.Context, in press) (string, error) {
		return do(ctx, browser.ActionPress, in.Key, in.Ref)
	})
	reg.Add("browser_scroll", "向上或向下滚动一屏。", func(ctx context.Context, in scroll) (string, error) {
		return do(ctx, browser.ActionScroll, in.Direction, "")
	})
	reg.Add("browser_wait", "等待指定文字出现，最多五秒。", func(ctx context.Context, in wait) (string, error) {
		return do(ctx, browser.ActionWait, in.Text, "")
	})
	reg.Add("browser_back", "返回上一页。", func(ctx context.Context, _ struct{}) (string, error) {
		return do(ctx, browser.ActionBack, "", "")
	})
	reg.Add("browser_snapshot", "读取当前可见文字。用户已在侧栏打开页面时直接调用，无需 browser_open。", func(ctx context.Context, _ struct{}) (string, error) {
		return do(ctx, browser.ActionSnapshot, "", "")
	})
	reg.Add("browser_close", "释放当前浏览会话。共享页面仅在用户明确要求关闭时调用。", func(ctx context.Context, _ struct{}) (string, error) {
		return do(ctx, browser.ActionClose, "", "")
	})
}
