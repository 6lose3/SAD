# 前端目录

```text
src/
  app/                  # 应用入口、路由、全局配置及布局
    layout/             # 侧栏、顶栏及布局样式
  features/
    auth/               # 登录、认证接口和会话变更事件
    chat/               # 对话界面、会话查询、聊天控制和 SSE
    services/           # 服务目录及服务图标
    tasks/              # 定时任务
    notifications/      # 通知中心
    settings/           # 个人设置、模型配置和用量界面
    workspace/          # 工作空间加载与保存、跨业务操作、搜索和反馈
  shared/
    api/                # 通用 HTTP 请求及错误类型
    hooks/              # 通用 Hook
    styles/             # 全局基础样式和无障碍样式
    types/              # 跨模块共用的基础类型
    ui/                 # 通用界面组件及样式
  main.tsx              # 挂载 React 应用
```

页面、业务类型、接口和样式放在所属的 `features/<业务>/` 内。模块规模增加时，再在模块内部拆组件，不另建全站 `pages`、`hooks` 或 `types` 集合。

`app` 组装业务模块。`shared` 不依赖 `app` 或 `features`。工作空间负责组合跨业务状态；普通业务模块通过类型或明确的接口使用其他模块能力。

`shared/api/client.ts` 只处理请求传输，业务路径定义在各模块的 `api.ts` 中。聊天事件流及事件类型由 `chat` 模块维护。

`app/styles.css` 统一导入各模块样式，声明加载顺序；页面样式在模块内维护，通用组件样式放在 `shared/ui/styles.css`。

## 本地检查

开发目录：WSL `/home/dai/SAD/FE`。

```sh
npm ci
npm run dev
npm run build
npm run format:check
```

本地验证只使用虚构数据或本地假服务。向同济系统发送模拟请求前，必须获得用户明确同意。
