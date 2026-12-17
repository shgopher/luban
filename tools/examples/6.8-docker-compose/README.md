# 6.8 Docker Compose 示例区

对应正文：[6.8 Docker Compose：单机多容器](../../../v2/L0-运行时底座/6-容器技术/6.8-Docker-Compose.md)

## 前置

- Docker Desktop 或 Docker Engine，带 `docker compose` 子命令（本文实测 Docker 29.9.2 / Compose v5.6.1）。
- 本机 18080 端口空闲。

## 跑法

```bash
cd tools/examples/6.8-docker-compose
docker compose -p luban68 up -d
docker compose -p luban68 ps
curl -sS http://127.0.0.1:18080/
docker compose -p luban68 exec -T web getent hosts db
docker compose -p luban68 down        # 保留命名卷
docker volume ls --format '{{.Name}}' | grep luban68
docker compose -p luban68 down -v     # 连卷一起删
```

原始回显见 `raw-local-compose.txt`；端口冲突失败路径见 `raw-local-failure.txt`。

## 文件

- `compose.yaml`：正文原理/落地那一份，`web`（nginx，绑定挂载 `./html`）+ `db`（postgres，命名卷 + healthcheck）。
- `compose.prod.yaml`：生产版示例，`127.0.0.1` 端口、`restart`、日志轮转、`secrets`。
- `secrets/pg_password.txt`：演示用假密码，别用于真实环境；真实项目不要提交这个文件。

## 清理确认

```bash
docker rm -f luban68-web-1 luban68-db-1 2>/dev/null || true
docker volume rm luban68_luban68-pgdata 2>/dev/null || true
docker network rm luban68_default 2>/dev/null || true
```