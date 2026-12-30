# 用 Podman Desktop 学 Docker · FantasyHub 实操指南

在 Mac 上用 Podman Desktop 跑起 FantasyHub 的三个依赖，学会看状态、追日志、进容器和判断数据会不会被删。项目的一键配置在 [deploy/compose.yaml](../deploy/compose.yaml)，完整的前后端启动步骤见 [Mac 部署说明](../deploy/README.md)。

## 1. 先认识这几个东西

| 概念 | 在 FantasyHub 里是什么 |
| --- | --- |
| Podman Desktop | 图形界面，用来查看和管理容器、镜像、数据卷和虚拟机 |
| Podman / Podman Machine | `podman` 是操作容器的命令行。在 macOS 上，容器引擎运行在 Podman Machine 提供的 Linux 虚拟机里 |
| 镜像（image） | 启动容器的模板。例如 `docker.io/library/redis:7-alpine`，`docker.io` 是仓库，`7-alpine` 是标签 |
| 容器（container） | 由镜像创建的实例，实际在里面运行 Redis、PostgreSQL 等进程。同一个镜像可以创建多个容器 |
| Compose（`compose.yaml`） | 描述一组服务如何一起运行，包括镜像、端口、环境变量、数据卷和健康检查。这里的项目名是 `fantasyhub` |
| Dockerfile / Containerfile | 构建自定义镜像的配方，常用 `podman build` 读取。这个项目的 Compose 用 `image:` 引用现成镜像，启动时无需本地构建 |
| 卷（volume） | 由 Podman 管理的持久存储。项目用命名卷保存数据库、缓存和消息队列的数据 |

Docker 教程里的 `docker ps`、`docker logs`、`docker exec` 等常用命令，在这里用 `podman ps`、`podman logs`、`podman exec`。一组服务用 `podman compose` 管理。它会调用本机的 Compose provider，例如 `docker-compose` 或 `podman-compose`，由 Podman 运行容器。看到调用外部 provider 的提示是正常的。版本和部分参数以当前 provider 为准。 [Podman Compose 官方说明](https://docs.podman.io/en/stable/markdown/podman-compose.1.html)

## 2. 第一次启动

以下 Compose 命令都在仓库根目录执行，也就是同时能看到 `.env.example` 和 `deploy/` 的目录。

1. 打开 Podman Desktop，在 **Settings → Resources** 查看 Podman Machine。已有机器就复用。首次使用时可按引导创建。 [Podman Desktop macOS 安装与引导](https://podman-desktop.io/docs/installation/macos-install)
2. 用下面的命令检查环境。若机器已启动，跳过 `machine start`。若 `compose version` 提示缺 provider，可在 **Settings → Resources** 的 **Compose** 卡片点击 **Setup**。 [Compose 安装说明](https://podman-desktop.io/docs/compose/setting-up-compose)

   ```sh
   podman --version
   podman machine list
   # 如果机器已停止，取消下一行的注释并填入 list 显示的名称
   # podman machine start '机器名'
   po dman info
   podman compose version
   ```

3. 如果根目录还没有 `.env`，从模板创建。新环境可先修改示例密码。已经在用的环境应使用与现有服务一致的账号密码。

   ```sh
   test -f .env || cp .env.example .env
   ```

4. 检查配置、在后台启动、查看状态。首次启动可能先拉镜像，然后服务才会从 `starting` 变成 `healthy`。

   ```sh
   podman compose --env-file .env -f deploy/compose.yaml config --quiet
   podman compose --env-file .env -f deploy/compose.yaml up -d
   podman compose --env-file .env -f deploy/compose.yaml ps
   ```

`--env-file .env` 指定变量来源，`-f deploy/compose.yaml` 指定配置文件，`-d` 让容器在后台运行。项目用 `environment:` 将所需变量传给各服务。`DB_PASSWORD` 和 `RABBITMQ_PASSWORD` 必填，`REDIS_PASSWORD` 可以留空。用 `config --quiet` 做检查，以免完整渲染的配置把密码显示到终端。

### 在 Podman Desktop 里看什么

- **Containers** 里找到 `fantasyhub` 的 Compose 分组，点开服务查看状态和日志。进入容器详情的 Terminal 可在容器内运行命令。
- **Images** 里看已下载的镜像及标签，**Volumes** 里看持久数据卷。切换 Podman 连接时，应确认终端和界面正在看同一台机器、同一种连接。
- 在 Mac 浏览器打开 `http://localhost:15672`（默认端口），用 `.env` 的 `RABBITMQ_USER` 和 `RABBITMQ_PASSWORD` 登录。这里可以查看队列、交换机和消息数。 [Podman Desktop 的 Compose 分组说明](https://podman-desktop.io/docs/compose/running-compose)

## 3. 读懂项目的端口和卷

| Compose 服务 | 用途 | Mac 上的默认地址 | 数据卷 |
| --- | --- | --- | --- |
| `postgres` | PostgreSQL 16 + pgvector，存业务数据和文档向量 | `127.0.0.1:5432` | `postgres_data` → `/var/lib/postgresql/data` |
| `redis` | Redis 7，缓存等用途，配置启用了 AOF 持久化 | `127.0.0.1:6379` | `redis_data` → `/data` |
| `rabbitmq` | 后台任务消息队列 | AMQP `127.0.0.1:5672`，管理页面 `http://localhost:15672` | `rabbitmq_data` → `/var/lib/rabbitmq` |

**端口映射。** `127.0.0.1:${DB_PORT:-5432}:5432` 从左到右是绑定地址、Mac 上的端口、容器内的端口。当前 Go 后端运行在 Mac 上，走 `127.0.0.1:5432`。如果把应用放入同一个 Compose 网络，它应通过服务名和容器端口连接，如 `postgres:5432`、`redis:6379`，因为容器里的 `localhost` 指向容器自己。默认绑定 `127.0.0.1`，供本机开发。 [Compose 网络与服务名](https://docs.docker.com/compose/how-tos/networking/)

**命名卷和文件挂载。** `postgres_data:/var/lib/postgresql/data` 把数据库目录挂到命名卷。`./postgres/init.sql:/docker-entrypoint-initdb.d/10-fantasy-hub.sql:ro` 把仓库里的一份文件只读挂进容器。左边的相对路径以 `deploy/compose.yaml` 所在目录为基准，因此实际文件是 [deploy/postgres/init.sql](../deploy/postgres/init.sql)。首次用空数据目录初始化 PostgreSQL 时，镜像执行该 SQL，安装 `vector`、`pg_trgm`、`pgcrypto` 并创建业务表。已有数据库的结构变更应走迁移。 [PostgreSQL 镜像初始化规则](https://hub.docker.com/_/postgres)

**健康检查。** `running` 说明进程启动了，`healthy` 说明通过了配置里的探测。这里 PostgreSQL 会检查 `job_runs` 表，Redis 检查 `PING` 是否返回 `PONG`，RabbitMQ 检查监听端口。三个服务健康后，再按部署说明启动 Mac 上的 Go、Vite 和 Ollama。`restart: unless-stopped` 是容器重启策略，仍需确保 Podman Machine 在运行。

## 4. 日常命令速查

项目级命令都带 `--env-file .env -f deploy/compose.yaml`。服务名用 `postgres`、`redis`、`rabbitmq`。

| 要做什么 | 命令 |
| --- | --- |
| 启动项目，或在改完 Compose 配置后应用变更 | `podman compose --env-file .env -f deploy/compose.yaml up -d` |
| 查看项目状态 | `podman compose --env-file .env -f deploy/compose.yaml ps` |
| 只看 PostgreSQL 最近 100 行日志 | `podman compose --env-file .env -f deploy/compose.yaml logs --tail=100 postgres` |
| 追踪 RabbitMQ 日志，按 Ctrl+C 退出查看 | `podman compose --env-file .env -f deploy/compose.yaml logs -f rabbitmq` |
| 进 Redis 容器的 shell，输入 `exit` 退出 | `podman compose --env-file .env -f deploy/compose.yaml exec redis sh` |
| 用当前配置重启 Redis | `podman compose --env-file .env -f deploy/compose.yaml restart redis` |
| 暂停使用，保留容器 | `podman compose --env-file .env -f deploy/compose.yaml stop` |
| 恢复被 `stop` 停掉的容器 | `podman compose --env-file .env -f deploy/compose.yaml start` |
| 停掉项目并移除容器，命名卷保留 | `podman compose --env-file .env -f deploy/compose.yaml down` |
| 下载配置引用的镜像 | `podman compose --env-file .env -f deploy/compose.yaml pull` |
| 查看当前连接里的所有容器，包括已停止的 | `podman ps -a` |
| 查看本地镜像、数据卷或网络 | `podman images`、`podman volume ls`、`podman network ls` |
| 查看指定容器的细节或映射端口 | `podman inspect <容器名或ID>`、`podman port <容器名或ID>` |
| 查看运行中容器的 CPU 和内存占用 | `podman stats` |

`podman run` 会新建并启动一个容器，`podman start` 启动已有容器，`podman exec` 在运行中的容器里执行额外命令。单容器命令通常用 `podman ps` 列出的容器名或 ID，Compose 命令则用服务名。改完配置用 `up -d`，因为 `restart` 只是重启已有容器。

想单独练一次 `run`，可以用项目里的 Redis 镜像打印版本。下面的临时容器退出后会自动删除，镜像可供下次使用。

```sh
podman run --rm docker.io/library/redis:7-alpine redis-server --version
```

### 用只读命令练手

下面直接使用镜像里的客户端。单引号让 `$POSTGRES_USER` 等变量在容器内展开。

```sh
# 查看 PostgreSQL 扩展和业务表
podman compose --env-file .env -f deploy/compose.yaml exec -T postgres \
  sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "\dx" -c "\dt"'

# Redis 预期返回 PONG，兼容有密码和无密码的配置
podman compose --env-file .env -f deploy/compose.yaml exec -T redis \
  sh -c 'if [ -n "$REDIS_PASSWORD" ]; then export REDISCLI_AUTH="$REDIS_PASSWORD"; fi; redis-cli ping'

# RabbitMQ 检查监听端口
podman compose --env-file .env -f deploy/compose.yaml exec -T rabbitmq \
  rabbitmq-diagnostics -q check_port_connectivity
```

## 5. 常见问题和注意事项

| 现象 | 怎么查 |
| --- | --- |
| `Cannot connect to Podman` | 先看 `podman machine list`，启动已有机器，再跑 `podman info`。若机器已运行，检查 `podman system connection list` 里的默认连接 |
| 找不到 Compose provider | 到 Desktop 的 **Settings → Resources → Compose** 安装，再执行 `podman compose version` |
| `address already in use` | 先用 `lsof -nP -iTCP:5432 -sTCP:LISTEN` 检查端口占用，按报错换成实际端口。改 `.env` 中的 `DB_PORT`、`REDIS_PORT`、`RABBITMQ_PORT` 或 `RABBITMQ_MANAGEMENT_PORT`，再 `up -d`。改 Redis 端口时同步更新 `REDIS_ADDR`，改 AMQP 端口时同步更新 `RABBITMQ_URL`。Go 后端已运行时重启后端以重新读取配置 |
| 容器启动后退出，或一直不健康 | 用 `podman ps -a` 找到容器，再看 `logs --tail=100 <服务名>`。PostgreSQL 如果已启动但缺 `job_runs`，先用 `\dt` 确认目标数据库和表，再检查旧卷或迁移记录 |
| 改了密码但登录失败 | PostgreSQL 和 RabbitMQ 的初始化账号变量不会直接修改已有数据卷中的账号。应使用服务自身的改密命令，并同步客户端配置。RabbitMQ 用户名和密码有 URL 保留字符时，在 `RABBITMQ_URL` 中做百分号编码 |
| 拉取镜像失败 | 先确认报错是网络、仓库认证、镜像标签还是架构问题。Apple Silicon 上选支持 `linux/arm64` 的镜像，项目配置优先沿用已有标签 |

- **保护命名卷。** 暂时不用执行 `stop`，重新创建容器可用 `down` 后再 `up -d`。`down -v` 会删除这三个项目命名卷，清掉数据库、Redis 持久化数据和 RabbitMQ 持久化数据。删除 Podman Machine 也会移除那台虚拟机里的本地容器存储。执行清理前，先确认目标并备份要保留的数据。 [Compose down 的选项说明](https://docs.docker.com/reference/cli/docker/compose/down/)
- **区分镜像和备份。** `pull` 下载镜像。更新镜像后还要通过 `up -d` 应用，再检查健康状态。标签可能指向更新的构建，数据库大版本升级应先备份并规划迁移。要保存 FantasyHub 的业务数据，数据库用 `pg_dump` 做逻辑备份，Mac 上 `server/data/uploads` 的上传文件也要单独备份。
- **保护本地配置。** 根目录 `.env` 存放密码和 API Key。分享故障信息前先检查日志、`inspect` 和 `config` 输出，移除凭据。提交配置范例用 `.env.example`。日常本机开发保留 `127.0.0.1` 端口绑定。

初学时可以照着做一遍 `up -d` → `ps` → `logs` → `exec` → `stop` → `start`。能看到三个服务健康，查到 PostgreSQL 业务表，并用 Redis 得到 `PONG`，就走通了这套项目的容器工作流。
