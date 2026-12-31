# Swift 单机部署

一台 Linux 服务器：Compose 运行 MySQL、Redis 和对象存储，systemd 运行 Go 后端，Nginx 提供前端和同源 API。GitHub Actions 测试通过后，通过 SSH 发布对应提交。更新会短暂停机并中断活动任务，选择任务空闲时发布。

## 审查入口

- `../deploy.sh`：归档指定提交、核对迁移记录、构建前后端与两个沙箱镜像，停止旧服务后切换版本。启动检查失败会尝试恢复旧版本及其镜像，流水线仍标记失败。
- `swift.service`、`nginx.conf`：服务器配置模板，首次手动安装；后续发布不会覆盖服务器上的配置。
- `compose.production.yml`、`.env.example`：复用开发 Compose，将依赖端口限制在回环地址，为 Redis 增加持久化，并要求填写生产凭证。
- `../.github/workflows/deploy.yml`：PR 只测试；推送 `main` 或在 `main` 手动运行时，测试通过后部署。

## 1. 准备服务器

安装 Git、Bash、curl、Go（版本见 `go.mod`）、Node.js 24 / npm、Docker Engine / Compose、Nginx。`flock` 来自 util-linux，`timeout`、`sha256sum` 来自 coreutils。生产覆盖文件使用 Compose 的 `!override`，需要支持该标签的 Compose 版本（2.24.4 或更新）。

以下以账号 `swift` 为例。现有文件沙箱固定使用 UID/GID `1000:1000`，所以该账号也应使用相同 UID/GID。若服务器已有 UID 1000 的普通账号，复用它，并替换服务文件的 `User` / `Group` 和下面命令中的账号名；项目路径、Compose 项目名和 systemd 服务名保持 `swift`。

管理员执行；创建账号的命令仅适用于 UID/GID 1000 尚未被占用的服务器：

```bash
sudo useradd --uid 1000 --user-group --create-home --shell /bin/bash swift
sudo usermod -aG docker swift
sudo install -d -o swift -g swift -m 755 /opt/swift
```

为该账号配置 SSH 公钥后重新登录，使 Docker 组权限生效。以下命令以该账号执行：

```bash
git clone git@github.com:YOUR_ACCOUNT/YOUR_REPO.git /opt/swift/repo
cp /opt/swift/repo/deploy/.env.example /opt/swift/.env
chmod 600 /opt/swift/.env
install -d -m 700 /opt/swift/data
```

私有仓库需在服务器配置只读 GitHub Deploy Key，并在服务器上核对 GitHub 的 SSH 主机密钥；它与 Actions 登录服务器使用的密钥分开配置。Go、Node 和 Docker 必须能在非交互 SSH 会话的 `PATH` 中找到；使用 nvm 时尤其需要检查。

编辑 `/opt/swift/.env`，填写模型配置、数据库和对象存储密码、JWT 密钥。`MYSQL_PASSWORD` 与 `DATABASE_URL` 中的密码必须一致。可用 `openssl rand -hex 32` 生成随机密码和 JWT 密钥。保留示例中的 HTTP 地址、端口和沙箱镜像标签，以与服务和发布脚本一致。

## 2. 启动依赖并初始化数据库

```bash
docker compose --project-name swift \
  --env-file /opt/swift/.env \
  -f /opt/swift/repo/docker-compose.yml \
  -f /opt/swift/repo/deploy/compose.production.yml up -d --wait
```

以下 SQL 循环**仅在新建空库时执行一次**。已有数据库应根据已经执行的版本，仅执行缺少的迁移，不要重复运行全部 SQL。任一迁移失败后先修复，不要生成迁移记录。

```bash
(
  set -e
  cd /opt/swift/repo
  for migration in migrations/*.up.sql; do
    echo "应用 $migration"
    docker exec -i swift-mysql sh -c \
      'MYSQL_PWD="$MYSQL_PASSWORD" exec mysql --user="$MYSQL_USER" --database="$MYSQL_DATABASE"' < "$migration"
  done
  sha256sum migrations/*.up.sql > /opt/swift/migrations.applied
)
```

`migrations.applied` 记录人工确认已经执行的迁移内容；发布脚本只核对，不会自动修改数据库。

## 3. 安装服务并首次发布

管理员安装服务，并通过 `sudo visudo -f /etc/sudoers.d/swift-deploy` 配置以下授权。先用 `command -v systemctl` 确认路径，必要时调整 `/usr/bin/systemctl`：

```sudoers
swift ALL=(root) NOPASSWD: /usr/bin/systemctl stop swift.service, /usr/bin/systemctl start swift.service
```

```bash
sudo install -m 644 /opt/swift/repo/deploy/swift.service /etc/systemd/system/swift.service
sudo systemctl daemon-reload
sudo systemctl enable swift.service
bash /opt/swift/repo/deploy.sh
```

脚本创建以下结构；服务的工作目录固定为 `/opt/swift`，所以发布不会替换 `.env`、`data/` 或浏览器状态密钥：

```text
/opt/swift/
  .env
  data/
  migrations.applied
  repo/
  releases/<commit>.<随机后缀>/
  current -> releases/当前版本
  previous -> releases/上一版本
```

`/api/healthz` 确认 HTTP 服务已启动，不检查完整的模型调用或持续探测外部依赖。启动等待默认 60 秒，避免异常服务一直占住发布锁；后端现有 Redis、对象存储和浏览器初始化分别有 5、10、20 秒超时。慢机器可用 `DEPLOY_HEALTH_TIMEOUT=120s bash /opt/swift/repo/deploy.sh` 调整。

## 4. 配置域名和 HTTPS

将域名解析到服务器，编辑模板中的 `example.com`。以下以 Debian/Ubuntu 的 Nginx 目录为例：

```bash
sudo install -m 644 /opt/swift/repo/deploy/nginx.conf /etc/nginx/sites-available/swift
sudo ln -s /etc/nginx/sites-available/swift /etc/nginx/sites-enabled/swift
sudo nginx -t
sudo systemctl reload nginx
```

模板先监听 HTTP，便于申请证书。安装 Certbot 及其 Nginx 插件后，执行 `sudo certbot --nginx -d 你的域名 --redirect` 配置 HTTPS 和 HTTP 跳转，并确认自动续期可用。完成 HTTPS 后再对外使用登录和浏览器接管。安全组开放 SSH、80、443；后端和数据库等端口保留在本机。

## 5. 配置 GitHub Actions

在仓库 Settings → Environments 创建 `production`。审查和首次部署完成后，再添加以下 environment secrets：

| Secret | 内容 |
| --- | --- |
| `DEPLOY_HOST` | 服务器地址 |
| `DEPLOY_USER` | 上面的服务账号 |
| `DEPLOY_PORT` | SSH 端口，可省略，默认 22 |
| `DEPLOY_SSH_KEY` | 专用于发布的 SSH 私钥，公钥放到服务器该账号的 `authorized_keys` |
| `DEPLOY_KNOWN_HOSTS` | 已核验的服务器 SSH 主机公钥，使用 known_hosts 格式；非 22 端口需包含 `[主机]:端口` |

通过服务器控制台核对 SSH 主机密钥指纹后再保存 `DEPLOY_KNOWN_HOSTS`；流水线使用严格主机校验。生产 `.env` 留在服务器，不需要上传到 GitHub。

之后推送到 `main`，或在 Actions 页面选择 `main` 手动运行。服务器收到的是通过测试的提交 SHA，不会把构建过程中出现的新提交一并发布。当前 CI 运行 Go 和前端单元测试、构建检查及发布脚本测试；真实 Chromium / MySQL 集成测试仍按 `docs/cloud-browser.md` 手动运行。

## 数据库升级、回退和备份

迁移内容变化时，自动发布会在停止旧服务前拒绝发布。表结构升级安排在维护时段：先备份数据库，停止服务，再将 `repo/` 更新到要发布的准确提交，仅执行新增 SQL；全部成功后，在该提交的仓库目录重新执行 `sha256sum migrations/*.up.sql > /opt/swift/migrations.applied`，最后用 `bash /opt/swift/repo/deploy.sh 提交SHA` 发布。失败时不要把未执行完的迁移登记为成功。

无表结构变化的版本可以直接回退：

```bash
bash /opt/swift/repo/deploy.sh rollback
```

回退复用上一版的程序、前端和沙箱镜像。若表结构不同，脚本会拒绝切换，需要先评估对应 down 迁移或备份恢复；应用回退不会撤销业务数据或已经发送的外部请求。若自动恢复失败，服务保持停止状态，使用 `sudo journalctl -u swift.service -n 100` 排查。

定期备份数据库、对象存储、`.env` 和 `data/browser-state.key`；浏览器密钥不能在发布时重新生成。旧 release 和镜像不自动清理，人工确认不再需要回退后再清理。可按 `docs/cloud-browser.md` 为现有 `browser-service/reap.sh` 配置宿主机定时任务。
