# 济事通

基于 React、Go、Eino ADK、PostgreSQL 和 Garage 的校园助手，使用 Docker Compose 构建和运行。

## 启动

在 WSL 中执行，需安装 Docker 和 Docker Compose：

```bash
cd /home/dai/SAD
cp -n .env.example .env
```

编辑 `.env`，填写以下配置：

| 配置 | 说明 |
| --- | --- |
| `S3_ACCESS_KEY` / `S3_SECRET_KEY` | Garage 的 S3 访问密钥；本地环境已生成随机密钥 |
| `GARAGE_RPC_SECRET` | Garage 节点 RPC 密钥，使用独立的 32 字节随机十六进制字符串 |
| `MCP_SERVICE_KEY` | BE 和 MCP 共用的服务 Key，至少 32 字符；MCP 启动时自动登记其哈希 |
| `MODEL_BASE_URL` | 支持 Responses API 和工具调用的模型服务地址，如 `https://agi.tongji.edu.cn/v1`，不含 `/responses` |
| `MODEL_API_KEY` | 模型 API 密钥 |
| `MODEL_NAME` | 模型名称 |
| `MODEL_CONTEXT_TOKENS` | 模型上下文窗口大小，默认 32768。Agent 会在估算输入接近预算时生成摘要 |

注册邮件还需要配置以下 SMTP 参数：

| 配置 | 说明 |
| --- | --- |
| `SMTP_URL` / `SMTP_PORT` | SMTP 服务器及端口，默认端口 587 |
| `SMTP_USER` / `SMTP_PASSWORD` | 发件账号及 SMTP 授权密码 |
| `SMTP_FROM` | 发件邮箱地址 |
| `SMTP_TLS` | `starttls`（默认，常用 587）或 `tls`（常用 465）；`none` 仅用于本地假邮件服务 |

未配置 SMTP 时，注册发信接口明确返回“注册邮件服务尚未配置”，不会生成假成功或返回验证码。其他配置沿用 `.env.example` 默认值。修改 `APP_PORT` 时，同步调整 `PUBLIC_ORIGIN`。

在 `.env` 中配置 `MCP_SERVICE_KEY`（可用 `openssl rand -hex 32` 生成），然后启动：

```bash
docker compose up --build -d
```

Compose 将同一个 Key 传给 BE 和 MCP。MCP 启动时自动在持久化 SQLite 中登记其 SHA-256 哈希，BE 等待 MCP 健康后启动，无需手动执行 `-key-create`。后续 `docker compose up -d` 或重启不会重复插入相同 Key，也不会恢复已撤销或已过期的 Key；此时需在 `.env` 中换用新 Key。修改配置后执行 `docker compose up -d` 使 BE 和 MCP 同时载入新值。

访问 <http://127.0.0.1:8080>，使用学号注册。验证码只发送到服务端生成的 `学号@tongji.edu.cn`，10 分钟有效，60 秒内不得重复发送，最多尝试 5 次，注册成功后立即失效。用户主键 `users.id` 就是学号；重复学号不能注册为第二个账号。

本站密码使用 bcrypt 哈希保存，与同济认证密码独立。需要查询个人校园数据时，在“个人设置 → 账号安全”中保存同济统一身份认证密码。按当前需求，同济认证密码明文保存在 `users.campus_password`，接口只返回是否已配置。实际调用需要同济认证的工具时才建立或复用校园连接，触发教务验证码时直接返回错误。更新密码后，下次调用需要同济认证的工具会用新密码建立连接。

“MCP 服务”页控制聊天助手可使用的工具，设置对下一条消息生效。纯文字聊天和公开要闻查询无需同济认证，关闭全部服务后仍可聊天。依赖安装和编译均在 Docker 内完成，本地无需安装 Go、Node.js 或前端依赖。

## 项目结构

- `FE/`：React 前端，使用 Nginx 提供页面并转发 API 请求。
- `BE/`：登录、业务接口和 Eino Agent。
- `MCP/`：教务查询工具服务。
- `DB/`：PostgreSQL 镜像与初始化 SQL。
- `garage.toml`：Garage 单节点对象存储配置。
- `compose.yaml`：统一管理五个服务。

BE、MCP 各自保留独立的 Go 模块和 Docker 构建上下文。单个服务直接从根目录 `main.go` 启动，`config.go` 读取配置，`server.go` 管理 HTTP 服务生命周期；构建命令统一为 `go build .`。

```text
BE/                         MCP/
├── main.go                 ├── main.go
├── config.go               ├── config.go
├── server.go               ├── server.go
└── internal/               └── internal/
    ├── api/                    ├── server/   # MCP、OAuth 和内部接口
    ├── agent/                  ├── auth/     # SQLite Key、OAuth 授权
    ├── account/                ├── campus/   # 工具、登录服务、连接管理
    ├── campus/                 ├── tongji/   # 上游协议客户端
    ├── store/                  └── httpx/    # HTTP 边界及响应类型
    └── httpx/
```

BE 的 `api` 处理业务接口，`agent` 运行 Eino，`account` 管理账号、邮件与本站会话，`campus` 负责 MCP 客户端和工具契约，`store` 集中管理数据库、对话、工作空间与图片存储。测试与被测代码放在同一目录。

个人设置通过独立接口保存昵称、院系、年级、通知偏好和预警阈值，页面收到服务端成功响应后才提示已保存；后台工作空间保存不会覆盖这些设置。通知偏好和阈值目前仅保存配置，邮件推送和真实模型用量统计尚未接入。模型配置仍由 BE 环境变量管理。

头像通过 `POST /api/settings/avatar` 上传，支持 2 MB 以内、宽高不超过 4096 像素的 JPG、PNG 和 WebP。图片内容进入 Garage 私有桶，用户资料仅保存 `/api/images/...` 地址；读取需要本站登录，账号之间无法读取对方图片。Garage 使用现成镜像 `dxflrs/garage:v2.5.0`，单节点运行，启动时创建由 `S3_BUCKET` 指定的桶并配置访问密钥。数据和元数据均保存在 `garage-data` 数据卷，S3/RPC 接口仅在容器网络内开放。配置文件为 `garage.toml`。当前单节点部署不提供冗余备份。

新环境填写 `S3_ACCESS_KEY`（例如 `GK` 加 32 位随机十六进制字符串）、`S3_SECRET_KEY` 和 `GARAGE_RPC_SECRET`。后两项分别使用 `openssl rand -hex 32` 生成。Garage S3 签名区域固定为 `garage`，BE 通过 `S3_ENDPOINT=garage:3900` 访问。

业务数据保存在 `postgres-data` 数据卷，`DB/init.sql` 仅在数据库首次初始化时执行。本站会话保存在 BE 内存中；教务 Session、密码副本和用户连接令牌哈希由 MCP 在内存管理，连接固定 8 小时有效。内部 API Key、OAuth 客户端及访问令牌哈希存放在 `mcp-auth` 数据卷的 SQLite 中。BE/MCP 重启后由 BE 在下次使用时按 [MCP 约定](docs/mcp.md) 自动建立连接，数据库保存的同济密码不受影响。

新数据库使用 `DB/init.sql` 初始化。BE 启动时会为已有数据库补建对话摘要表，已有对话会在达到摘要阈值时按需生成摘要。

## 常用命令

```bash
docker compose up --build -d  # 更新并启动
docker compose ps            # 查看状态
docker compose logs -f       # 查看日志
docker compose down          # 停止并移除容器，保留数据卷
```

## 验证

后端注册、独立登录、密码保存、验证码过期/限流/单次使用以及教务验证码直接失败流程使用隔离数据库和手写假邮件、假教务服务测试。设置 `SAD_TEST_DATABASE_URL` 指向已执行 `DB/init.sql` 的专用测试数据库，再运行 `go test -race ./...`。测试会清空该测试数据库的数据，不能指向实际业务库。不配置该变量时，仅跳过数据库集成测试。

跨 BE/MCP 的握手和对话生成回归测试还需 `SAD_TEST_MCP_BINARY`：先在 `MCP/` 编译 `go build -o /tmp/sad-test-mcp .`，再在 `BE/` 设置 `SAD_TEST_MCP_BINARY=/tmp/sad-test-mcp` 与测试数据库变量运行测试。该测试启动真实 MCP 进程，使用虚构账号和本地假模型，验证 OAuth 注册、S256 PKCE、授权兑换、MCP 握手、工具列表及对话完成状态；不访问同济或真实模型服务。MCP 模块的 `go test -race ./...` 还覆盖 Key 持久化/撤销、连接隔离/过期/清理、OAuth 单次使用与权限隔离、验证码终止及实际 MCP 工具调用。会话的 `mode=live` 表示教务数据来源，与是否连接教务、是否登录本站无关。

设置回归测试还覆盖独立保存、过期工作空间写入不覆盖设置、非法输入、账号隔离以及图片上传失败。真实 S3 图片往返测试需另外设置 `SAD_TEST_S3_ENDPOINT`（`主机:端口`）、`SAD_TEST_S3_ACCESS_KEY`、`SAD_TEST_S3_SECRET_KEY`、`SAD_TEST_S3_BUCKET`；务必指向专用测试 Garage 及预先创建的测试桶。通过 Nginx 验证头像上传时，使用大于 64 KB 的虚构 PNG，确认图片存储、登录后读取和重新登录后显示。

## 设计规范

- [MCP 鉴权与教务会话管理](docs/mcp.md)：API Key 的 SQLite 存储、OAuth 接入、密码传递、教务 Session 管理及重启后的行为；已实现。
