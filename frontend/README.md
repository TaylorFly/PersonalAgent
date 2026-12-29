# Agent 私有工作台

React 19 + Vite，使用 affectUI Clean 组件。进入 `frontend` 后执行 `npm ci` 和 `npm run dev`。默认地址为 http://127.0.0.1:5173，开发服务器将 `/api` 和浏览器 WebSocket 转发到本机 8080 端口。

- `npm test` 运行消息流、浏览器预览和输入队列测试。
- `npm run build` 更新 `dist/`。部署时将 `/login`、`/register` 和 `/chat` 回退到 `index.html`，保留同源 API 路径。详见[云浏览器配置](../docs/cloud-browser.md)。
