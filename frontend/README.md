# Agent 前端

Vue 3 + Vite。登录 / 注册接 Go 后端（gin，`/api/user/*`），登录后是聊天界面。

## 跑

```bash
# 后端（仓库根目录，:8080）
go run .

# 前端（:5173，/api 由 vite 代理到 :8080）
cd frontend
npm install
npm run dev
```

`npm run build` 产物在 `dist/`；部署时把 `/api` 反代到 gin，前端路由回退到 `index.html`。

## 代码怎么读

按这个顺序看，加起来不到 700 行（不含样式）：

```
src/main.js            入口：挂路由
src/router.js          3 个路由 + 登录守卫（没 token → /login）
src/api.js             fetch 封装、token 存取、后端英文错误 → 中文
src/views/LoginView.vue        表单 + 提交
src/views/RegisterView.vue     同上，注册成功后自动登录
src/views/ChatView.vue         聊天页：消息、输入框、进入动画
src/components/AuthCard.vue    登录/注册的外壳（居中一张卡）
src/components/ChatSidebar.vue 会话列表，<1024 变抽屉
src/lib/chat.js        会话状态 + localStorage + 发消息
src/styles/base.css    设计令牌 + 按钮 / 输入 / 错误 + 动效
```

想改点什么，看这几处：

| 想改 | 改哪 |
|---|---|
| 接口地址、加新接口 | `src/api.js` 的 `request()` |
| 登录后跳哪 | `src/views/LoginView.vue` 的 `submit()` |
| 气泡样式 | `ChatView.vue` 里 `.msg--user` / `.msg--assistant` |
| 颜色、圆角、字号 | `styles/base.css` 顶部 `:root` |
| 空状态那几个建议 | `ChatView.vue` 的 `ideas` 数组 |

## 后端接口

| 前端 | 后端 | 状态 |
|---|---|---|
| `POST /api/user/register` | `{account, password, check_password}` | ✅ |
| `POST /api/user/login` | 返回 `{token}`，存 localStorage | ✅ |
| `POST /api/user/chat/sessions/:id/messages` | — | ❌ 还没实现 |

发消息时如果接口 404，会存本地并回一条标着「本地预览」的消息，不会假装是模型回答。
后端补上这个接口后，`src/lib/chat.js` 里不用改代码就会走真实回复。

## 约定

- 只有一个强调色（`--text` 暖白），没有紫色，没有渐变堆叠
- 所有交互元素 ≥44px 高，焦点环始终可见
- 动效只有"进场一次 + 悬停 1px"，`prefers-reduced-motion` 下全关
