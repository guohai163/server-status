# Docker 两文件部署

在装有 Docker Compose 的服务器上新建一个目录，进入后下载两个文件。

```bash
curl -fL -o docker-compose.yml https://github.com/guohai163/server-status/releases/download/v0.30.3/docker-compose.yml
curl -fL -o .env https://github.com/guohai163/server-status/releases/download/v0.30.3/server-status.env.example
chmod 600 .env
```

打开 `.env`，填写两个 PostgreSQL 密码和 Admin Token。对每个值分别运行一次 `openssl rand -hex 32`。如需登录看板，单独生成并填写 `SERVER_STATUS_WEB_ACCESS_KEY`。

```bash
docker compose up -d
```

Compose 会拉取应用和 PostgreSQL 两个镜像。首次启动会自动建表，升级时只执行缺少的迁移。数据库数据保存在 `postgres_data` 卷中。

在部署机上打开 `http://127.0.0.1:8080/`。配置了 `SERVER_STATUS_WEB_ACCESS_KEY` 时，用 `viewer` 和密钥登录。留空时允许匿名查看。公网访问时，将宿主机上的 HTTPS 反向代理指向 `127.0.0.1:8080`，浏览器和 Agent 使用 HTTPS 域名。PostgreSQL 只在 Compose 内部网络通信。

用 `docker compose ps` 查看两个容器的健康状态。更新看板密钥后，重新运行 `docker compose up -d`。PostgreSQL 管理密码在首次初始化时设置，使用已有数据卷时保留原值。
