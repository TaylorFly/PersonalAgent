# Swift 单机部署

一台 Linux 服务器：Docker Compose 运行 MySQL、Redis 和 MinIO，systemd 运行 Go 后端，Nginx 提供前端静态文件并反代同源 API。推送到 `main` 且测试通过后，GitHub Actions 通过 SSH（默认 22 端口）执行 `deploy.sh` 自动更新。

## 1. 准备服务器

安装 Git、Go（版本见 `go.mod`）、Node.js 24、Docker Engine / Compose 和 Nginx。

文件沙箱固定使用 UID/GID `1000:1000`，如果服务器已有 UID 1000 的普通账号直接复用即可；否则创建 `swift` 账号：

```bash
sudo useradd --uid 1000 --user-group --create-home --shell /bin/bash swift
sudo usermod -aG docker swift
sudo install -d -o swift -g swift -m 755 /opt/swift
```

用该账号拉取代码并准备配置（`.env` 和 `data/` 放在 `repo/` 之外，发布不会覆盖）：

```bash
git clone git@github.com:YOUR_ACCOUNT/YOUR_REPO.git /opt/swift/repo
cp /opt/swift/repo/deploy/.env.example /opt/swift/.env
chmod 600 /opt/swift/.env
install -d -m 700 /opt/swift/data
```

编辑 `/opt/swift/.env`，填入模型配置、数据库与对象存储密码、`JWT_SECRET`（可用 `openssl rand -hex 32` 生成）。

## 2. 启动依赖并初始化数据库

```bash
docker compose --project-name swift \
  --env-file /opt/swift/.env \
  -f /opt/swift/repo/docker-compose.yml \
  -f /opt/swift/repo/deploy/compose.production.yml up -d --wait
```

新建空库时按顺序执行一次表结构迁移（后续新增迁移手动执行对应 SQL）：

```bash
cd /opt/swift/repo
for f in migrations/*.up.sql; do
  docker exec -i swift-mysql sh -c \
    'MYSQL_PWD="$MYSQL_PASSWORD" exec mysql --user="$MYSQL_USER" --database="$MYSQL_DATABASE"' < "$f"
done
```

## 3. 安装服务并首次部署

允许服务账号无密码重启 `swift.service`（`sudo visudo -f /etc/sudoers.d/swift-deploy`）：

```sudoers
swift ALL=(root) NOPASSWD: /usr/bin/systemctl restart swift.service
```

安装 systemd 服务并运行首次部署：

```bash
sudo install -m 644 /opt/swift/repo/deploy/swift.service /etc/systemd/system/swift.service
sudo systemctl daemon-reload
sudo systemctl enable swift.service
bash /opt/swift/repo/deploy.sh
```

需要回退到某个旧版本时，直接传入旧提交即可：

```bash
bash /opt/swift/repo/deploy.sh <commit-sha>
```

## 4. 配置 Nginx 与 HTTPS

把 `deploy/nginx.conf` 中的 `example.com` 改成你的域名：

```bash
sudo install -m 644 /opt/swift/repo/deploy/nginx.conf /etc/nginx/sites-available/swift
sudo ln -s /etc/nginx/sites-available/swift /etc/nginx/sites-enabled/swift
sudo nginx -t && sudo systemctl reload nginx
sudo certbot --nginx -d 你的域名 --redirect
```

安全组只开放 `22`、`80`、`443`，后端和数据库端口仅监听本机 `127.0.0.1`。

## 5. 配置 GitHub Actions

在仓库 Settings → Environments 新建 `production`，添加 4 个 Environment Secrets：

| Secret | 说明 |
| --- | --- |
| `DEPLOY_HOST` | 服务器 IP 或域名 |
| `DEPLOY_USER` | 服务器登录账号 |
| `DEPLOY_SSH_KEY` | 发布用 SSH 私钥（对应公钥放入服务器 `authorized_keys`） |
| `DEPLOY_KNOWN_HOSTS` | 服务器 SSH 主机公钥（`ssh-keyscan <host>` 核验后填入） |

之后每次推送到 `main`，CI 测试通过就会自动部署。注意定期备份数据库、`/opt/swift/.env` 和 `/opt/swift/data/browser-state.key`。
