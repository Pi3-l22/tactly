# 自托管指南 / Self-hosting

`tactly-server` 把 Tactly 作为 Web 应用运行，适合部署在 NAS、家用服务器或 VPS 上，然后在手机和电脑浏览器中使用。它是一个纯 Go、无 CGO 的单文件程序，内置了前端。

> 自托管版是**单用户**的：所有登录的人看到同一份数据。请为每个人单独部署一个实例。

## Docker（推荐）

```bash
docker run -d --name tactly --restart unless-stopped \
  -p 8080:8080 -v tactly-data:/data \
  ghcr.io/pi3-l22/tactly:latest

docker logs tactly          # 首次启动会打印随机密码
```

或使用 [`deploy/docker-compose.yml`](../deploy/docker-compose.yml)：

```bash
cd deploy && docker compose up -d && docker compose logs tactly
```

镜像基于 `distroless/static`，以非 root 用户运行，内置健康检查。数据全部位于 `/data` 卷中。

## 二进制 + systemd

从 Releases 下载 `tactly-server-<版本>-linux-amd64.tar.gz`，然后参考 [`deploy/tactly.service`](../deploy/tactly.service)：

```bash
sudo useradd --system --home /var/lib/tactly tactly
sudo install -m 0755 tactly-server /usr/local/bin/
sudo cp deploy/tactly.service /etc/systemd/system/
sudo systemctl enable --now tactly
sudo journalctl -u tactly | grep -A3 password
```

## 配置

所有参数都可以用命令行或环境变量设置：

| 环境变量 | 参数 | 默认值 | 说明 |
|---|---|---|---|
| `TACTLY_ADDR` | `-addr` | `:8080` | 监听地址 |
| `TACTLY_DATA_DIR` | `-data` | `./data`（Docker 中为 `/data`） | 数据目录 |
| `TACTLY_PASSWORD` | `-password` | 首次启动随机生成 | 登录密码（至少 8 位），设置后会覆盖已保存的密码 |
| `TACTLY_NO_AUTH` | `-no-auth` | 关闭 | 关闭登录，仅在前置了认证代理或完全可信的网络中使用 |
| `TACTLY_TRUST_PROXY` | `-trust-proxy` | 关闭 | 信任反向代理的 `X-Forwarded-For/Proto`（用于登录限流与 Secure Cookie） |
| `TACTLY_SECRET_KEY` | — | 数据目录中的 `secret.key` | 加密 API Key 的口令。设置后迁移数据时无需携带 key 文件 |
| `TACTLY_LOG_LEVEL` | `-log-level` | `info` | `debug` / `info` / `warn` / `error` |

修改密码：

```bash
docker exec -it tactly tactly-server reset-password     # Docker
tactly-server reset-password -data /var/lib/tactly      # 二进制
```

## HTTPS 与反向代理

在局域网之外访问时**务必使用 HTTPS**。示例 [`deploy/Caddyfile.example`](../deploy/Caddyfile.example)：

```caddy
tactly.example.com {
	reverse_proxy 127.0.0.1:8080 {
		flush_interval -1   # 流式输出需要立即刷新
	}
}
```

Nginx 需要关闭缓冲以支持 Server-Sent Events：

```nginx
location / {
    proxy_pass http://127.0.0.1:8080;
    proxy_http_version 1.1;
    proxy_buffering off;
    proxy_read_timeout 300s;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
}
```

并以 `TACTLY_TRUST_PROXY=1` 启动 Tactly。

## 安装到手机桌面（PWA）

用手机浏览器打开 Tactly：iOS Safari 点「分享 → 添加到主屏幕」，Android Chrome 点「安装应用」。PWA 需要 HTTPS（或 localhost）。

## 备份与迁移

- **应用内备份**：设置 → 数据与备份 → 导出备份（推荐，可加密、可选包含 API Key）。
- **整目录备份**：停止服务后复制数据目录（`tactly.db*` 与 `secret.key`）。如果设置了 `TACTLY_SECRET_KEY`，迁移时保持相同的口令即可；否则必须同时复制 `secret.key`，否则已保存的 API Key 需要重新填写。

## 升级

```bash
docker pull ghcr.io/pi3-l22/tactly:latest && docker compose up -d
```

数据库会在启动时自动迁移。降级到旧版本不受支持，升级前建议先导出备份。
