# MCP 鉴权与教务会话管理

状态：已实现，按单个 MCP 实例部署。本文假定 MCP 是可信服务。

## 部署与分工

- BE 和 MCP 分别运行在不同容器中，后续可部署到不同服务器；跨服务器通信使用 HTTPS。
- BE 负责本站登录、用户权限、同济学号密码的持久保存及连接失败等页面交互。本站登录 Session 留在 BE。
- MCP 负责 API Key 与 OAuth 认证、教务登录、连接令牌签发，以及教务 Session 的获取和重新获取。

## 三类凭证

| 凭证 | 使用方 | 用途与存储 |
| --- | --- | --- |
| 内部 API Key | BE | 认证连接、管理接口的调用方；MCP 在 SQLite 保存 Key 哈希 |
| 用户连接令牌 | BE | 调用对应用户的教务工具；MCP 在内存保存令牌哈希与连接记录 |
| OAuth 访问令牌 | 用户自己的客户端 | 按用户授权调用 MCP；MCP 在 SQLite 保存令牌哈希及授权信息 |

内部 API Key 识别可信调用服务，不能直接当作平台用户身份。OAuth 访问令牌与用户连接令牌分别管理；外部客户端调用时携带 OAuth 访问令牌，无需持有内部 API Key。

## API Key 的 SQLite 存储

- 由 MCP 的本地管理入口初始化、生成和撤销内部 API Key。使用密码学安全随机源生成至少 32 字节的秘密值，原文仅在生成时交付一次，由 BE 保存到服务配置。
- SQLite 的 `api_keys` 表保存 `id`、`name`、`key_hash`、`created_at`、`expires_at`、`revoked_at`。`key_hash` 为完整 Key 的 SHA-256 哈希，建立唯一索引，不保存 Key 原文。
- 内部 API Key 默认长期有效，支持主动撤销、轮换。连接接口通过 `X-SAD-Service-Key` 接收 Key，并查询 SQLite 检查有效性。
- SQLite 数据文件挂载到 MCP 的持久化卷，重启保留 Key 记录。BE 持有的 Key 原文也需保留，不能依赖进程内存。

## 建立教务连接

1. 用户在平台点击“连接教务”，BE 确认用户身份及权限。
2. BE 使用内部 API Key 调用 MCP 的专门连接接口，通过请求体提交已确认的用户身份、学号和密码。
3. MCP 完成教务登录，并确认登录返回的学号与本次授权账号一致。触发验证码时立即返回 `409 CAPTCHA_REQUIRED`，不获取图片、不提交验证码、不签发连接令牌。
4. 仅在登录成功后，MCP 使用密码学安全随机源生成 32 字节的用户连接令牌，向 BE 返回令牌及固定到期时间；密码和教务 Session 不回传。
5. MCP 在内存中保存令牌哈希对应的用户身份、学号密码、教务 Session 和到期时间。不同用户的记录分别保存。

密码只通过专门连接接口传递，不进入令牌、URL、工具参数、模型提示词、日志或浏览器本地存储。

## 站内调用与 OAuth 接入

- BE 调用工具时，通过 `Authorization: Bearer <用户连接令牌>` 携带凭证，不重复传学号密码。
- 外部客户端通过 MCP 提供的 OAuth 授权码流程与 S256 PKCE 获取访问令牌。授权时复用平台登录，由 BE 通过受认证的内部流程向 MCP 确认用户身份及授权范围，不能直接信任浏览器提交的用户 ID。
- 外部客户端通过 `Authorization: Bearer <OAuth访问令牌>` 调用。MCP 将令牌关联到稳定的平台用户 ID 和授权范围，再查找该用户当前有效的教务连接；不把令牌字符串本身当作用户 ID。
- MCP 在每次请求入口检查令牌有效期、撤销状态和操作权限。工具参数仅包含学期等业务信息，用户身份从已验证的凭证记录取得。
- 访问令牌有效但教务连接不存在或已到期时，返回需要连接教务的状态，由用户通过平台完成连接。

### OAuth 在 SQLite 保存什么

| 记录 | 内容 | 生命周期 |
| --- | --- | --- |
| 客户端注册信息 | 客户端 ID、名称、允许的回调地址、客户端认证方式；如有客户端秘密，仅保存哈希 | 持久保存，可注销 |
| 临时授权请求与授权码 | 用户授权范围、目标 MCP、客户端、回调地址、PKCE 校验信息及有效期 | 短期保存；授权码只能兑换一次，消费后删除 |
| 访问令牌授权记录 | 令牌哈希、平台用户 ID、客户端 ID、目标 MCP、允许的操作、到期时间及撤销状态 | 按有效期校验，可撤销；重启后保留有效记录 |

例如，一条访问令牌记录表达的是“这个令牌属于用户张三，供客户端 A 使用，允许查询成绩，明天到期，尚未撤销”。这些记录不保存教务密码或教务 Session。

第一版 OAuth 不签发刷新令牌，访问令牌到期后重新授权。OAuth 到期或撤销只终止对应客户端的访问，不延长教务连接的有效期，也不删除其他调用方仍在使用的有效教务连接。

## 教务 Session 过期与清理

- 用户连接令牌的有效期、OAuth 访问令牌的有效期、教务 Session 的有效期分别管理。
- 在教务连接有效且用户授权仍成立时，MCP 可使用内存中的密码重新获取教务 Session。触发验证码时直接返回 `409 CAPTCHA_REQUIRED`；获取失败明确返回错误。
- 查询过程中才发现 Session 失效时，标记会话失效并返回需要重新连接的状态，不在内部自动重试已失败的业务请求。
- 教务连接采用固定有效期，在建立时确定并返回，普通调用和 OAuth 重新授权均不自动延长。
- 用户连接令牌到期或被撤销后，拒绝使用该连接，并删除 MCP 内存中的密码、Session 和整条连接记录。每次调用检查有效期，同时定时清理过期记录。
- BE 中按现有要求持久保存的密码不受 MCP 内存清理影响；需要再次连接时，由 BE 重新提交。

## 重启后的行为

- SQLite 持久化的 API Key、OAuth 客户端及有效访问令牌记录保留。
- 内存中的教务连接记录丢失，旧的用户连接令牌失效；OAuth 访问令牌即使仍有效，也需要重新建立教务连接才能查询。
- BE 使用保留的内部 API Key 和已保存的学号密码重新发起连接；MCP 登录成功后返回新的用户连接令牌。触发验证码时直接连接失败。

第一版按单个 MCP 实例设计。多个服务器上的 MCP 副本不会自动共享本地 SQLite 或内存；以后需要多副本时，再引入统一状态存储或固定路由。


## 当前接口与配置

- MCP 使用 `MCP_AUTH_DB`（默认 `/data/auth.db`）保存 SQLite，Compose 将 `/data` 挂载到 `mcp-auth` 数据卷。MCP 不再读取环境变量中的服务 Key 原文。
- BE 使用 `MCP_URL` 访问 MCP，使用 `MCP_SERVICE_KEY` 调用内部管理接口。跨服务器部署时将地址改为 HTTPS。本站 Session 仅由 BE 管理。
- `POST /internal/connections`：使用服务 Key，接收 `userId`、`studentId`、`password`，返回 `token`、`connected` 和 `expiresAt`。教务连接固定有效期为 8 小时。
- `POST /internal/connections/status`、`POST /internal/connections/revoke`：使用服务 Key，接收 `userId`；状态接口不返回令牌或密码。更新密码前 BE 撤销该用户的教务连接。
- `POST /internal/tools/{name}` 与 `/mcp`：使用 Bearer 用户连接令牌或 OAuth 访问令牌；服务 Key 不能代替用户凭证。
- 浏览器使用 `GET/PUT /api/campus/credentials` 保存密码、查询状态，使用 `POST /api/campus/connect`（空 JSON 对象）主动连接。BE 不向浏览器返回连接令牌。
- 发现教务 Session 失效的查询立即失败，不重试该业务请求。在连接仍有效的前提下，后续调用可以重新获取教务 Session；重新获取时仍受验证码失败规则约束。
- MCP 每分钟清理过期连接、临时授权请求和授权码，同时在使用时检查有效期。

### 本地管理

```bash
# 首次生成服务 Key；将输出的 key 保存为 BE 的 MCP_SERVICE_KEY，保留 id 以便撤销
# 此命令使用与 MCP 服务相同的 SQLite 数据卷，不访问同济
docker compose run --rm --no-deps mcp -key-create be
# 可选：生成有固定期限的 Key
docker compose run --rm --no-deps mcp -key-create be -key-ttl 720h
# 轮换时先生成新 Key，更新 BE 配置并重启 BE，再撤销旧 Key
docker compose run --rm --no-deps mcp -key-revoke <id>
# 注销外部客户端，同时撤销其全部授权
docker compose run --rm --no-deps mcp -oauth-client-revoke <client_id>
```

### OAuth 授权流程

1. 客户端通过 `/.well-known/oauth-protected-resource` 和 `/.well-known/oauth-authorization-server` 发现端点。支持 `/mcp` 后缀的发现路径。
2. `POST /oauth/register` 注册公共客户端，提交 `client_name`、`redirect_uris`；客户端认证方式为 `none`，不生成客户端秘密。回调地址允许 HTTPS，或本机回调的 HTTP；授权时必须与注册地址完全相同。
3. 浏览器访问 `GET /oauth/authorize`，传入 `response_type=code`、`client_id`、`redirect_uri`、`code_challenge_method=S256`、`code_challenge`、`resource=<公开来源>/mcp`、可选 `scope` 和 `state`。`scope` 使用工具名，以空格分隔；省略时申请全部工具。
4. MCP 创建 5 分钟有效的授权请求并跳转平台。本站登录后展示客户端、权限和回调地址，用户明确同意或拒绝。BE 的 `/api/oauth/request` 与 `/api/oauth/authorize` 使用已登录身份，浏览器不能指定授权用户。MCP 通过服务 Key 验证 BE 的身份确认。
5. 同意后签发 1 分钟有效、只能使用一次的授权码。客户端向 `POST /oauth/token` 提交表单 `grant_type=authorization_code`、`client_id`、`redirect_uri`、`code`、`code_verifier` 和 `resource`，换取 8 小时访问令牌，不签发刷新令牌。
6. `POST /oauth/revoke` 接收表单 `token`、`client_id` 撤销访问令牌。撤销 OAuth 不影响教务连接。客户端注销使用本地管理命令。

MCP 重启后，旧用户连接令牌失效；有效 OAuth 仍可完成 MCP 握手及列举工具，调用教务工具会返回 `CAMPUS_NOT_CONNECTED`。用户在设置中点击连接后，BE 用保存的密码重新建立连接，外部客户端原有的有效 OAuth 授权即可继续查询。BE 重启会清空本站 Session 和其持有的连接令牌；重新登录后可主动连接。任何重启或普通查询均不会延长连接有效期。
