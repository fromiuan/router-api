# router-api

服务接口查询与路由信息维护系统。项目通过 Go AST 扫描业务仓库中的 HTTP/TCP 路由，提取请求参数、返回参数、标题、描述等信息入库，并提供后端接口和 Vue 前端用于查询、维护、导出。

## 功能

- 路由扫描：支持 GitLab Webhook 触发异步扫描任务。
- HTTP 解析：支持 Gin controller 注册模式、inline Gin 路由注册模式。
- TCP 解析：支持 `mux.Add(message_id, request_proto, handler)` 模式，路由按 `message_id` 展示。
- 参数解析：请求参数和返回参数按 JSON schema 风格展开，支持 `object`、`array`、基础类型、字段标题和描述。
- 路由维护：支持手动新增、修改路由，手动路由不会被自动扫描覆盖或删除。
- 查询筛选：支持服务名、路由、标题/描述、方法、类型筛选。
- 服务下拉：提供去重服务名接口，前端搜索服务名使用下拉选择。
- 扫描任务：前端通过弹层查看扫描任务列表。
- 导出：支持 CSV 和 Markdown 导出。

## 启动

后端服务：

```bash
go run cmd/server/main.go --config=configs/server/config.toml
```

健康检查：

```bash
curl http://127.0.0.1:9988/healthz
```

前端开发服务：

```bash
cd web
npm install
npm run dev
```

前端构建：

```bash
cd web
npm run build
```

## 配置

默认配置文件：

```text
configs/server/config.toml
```

关键配置：

- `server.http.port`：HTTP 服务端口。
- `server.governor.port`：Ego governor 端口。
- `scanner.workspace`：远程仓库扫描时的临时工作目录。
- `scanner.maxWorkers`：扫描 worker 数量。
- `scanner.cloneTimeout`：克隆仓库超时时间。
- `gitlab.webhookSecret`：GitLab Webhook token。
- `gitlab.allowProjects`：允许扫描的项目名。
- `pgsql.routerdb.dsn`：PostgreSQL 连接串。

启动时需要确保 PostgreSQL 可连接，并先执行数据库 DDL：

```text
internal/repo/ddl.sql
```

## 接口

### 路由

- `GET /api/v1/routes`：查询路由列表。
- `POST /api/v1/routes`：手动新增路由。
- `GET /api/v1/routes/:id`：查询路由详情。
- `PUT /api/v1/routes/:id`：修改路由。
- `GET /api/v1/routes/export?format=csv|md`：导出路由。

常用查询参数：

- `service_name`：服务名。
- `route_like`：路由模糊搜索。
- `keyword`：标题或描述模糊搜索。
- `route_method`：方法，如 `GET`、`POST`、`MESSAGE_ID`。
- `route_type`：类型，如 `HTTP`、`TCP`。
- `page`、`page_size`：分页。

### 服务

- `GET /api/v1/services`：返回去重后的服务名列表。

### 扫描任务

- `GET /api/v1/scan-tasks`：查询扫描任务列表。
- `GET /api/v1/scan-tasks/:id`：查询扫描任务详情。

### Webhook

- `POST /api/v1/webhook/gitlab/merge`：创建扫描任务。

示例：

```bash
curl -X POST 'http://127.0.0.1:9988/api/v1/webhook/gitlab/merge' \
  -H 'Content-Type: application/json' \
  -H 'X-Gitlab-Token: replace_me' \
  -d '{
    "project_name": "userapisrv",
    "repo_url": "git@gitlab.example.com:qipai2/userapisrv.git",
    "branch": "master",
    "commit_id": "abc123",
    "root_dir": "/Users/zonst/program/go/src/userapisrv"
  }'
```

`root_dir` 可以是本地仓库路径；如果传入 Git 远程地址，则 scanner 会克隆到 `scanner.workspace` 后扫描。

## 扫描规则

### HTTP

支持以下常见形态：

```go
g.POST("/path", h.Handler) // 标题
router.GET("/path", Handler)
```

标题提取优先级：

1. 路由注册同一行注释。
2. 路由注册上一行注释。
3. Handler 函数文档注释。

### TCP

支持以下常见形态：

```go
// 获取用户信息
mux.Add(int32(messages.ProGetUserRequest_ID), &messages.ProGetUserRequest{}, c.OnGetUserRequest)
```

入库字段：

- `route_type`：`TCP`
- `route_method`：`MESSAGE_ID`
- `route`：`messages.ProGetUserRequest_ID`
- `route_request`：第二个参数对应的请求结构。

## 前端

前端位于 `web/`，基于 Vue 3 + Vite。

主要能力：

- 路由列表展示服务、类型、方法、路由、标题、重要等级。
- 服务名下拉筛选。
- 标题/描述搜索。
- 参数详情查看标题、描述、请求参数、返回参数。
- 新增/修改路由。
- 请求参数和返回参数使用树形 schema 编辑。
- 导入 JSON 使用弹层编辑器，支持格式化后导入。
- 保存成功或失败通过右侧 toast 提示。
- 扫描任务通过按钮打开弹层查看。

## 目录结构

```text
.
├── cmd/server                  # 服务启动入口
├── configs/server              # 服务配置文件
├── internal/config             # 业务配置结构和加载
├── internal/pkg/pgsql          # PostgreSQL 初始化、DAO、表模型
├── internal/repo               # 数据库 DDL
├── internal/server/application # Ego 应用装配和 HTTP server 初始化
├── internal/server/controller  # HTTP controller 注册
├── internal/server/service     # 业务服务层
├── internal/server/service/worker
│   ├── worker.go               # 扫描任务 worker
│   └── runer.go                # 仓库准备、路由扫描、入库
├── pkg/httproutedump           # Go AST 路由扫描器
│   ├── registered.go           # Gin controller 注册模式解析
│   ├── inline.go               # inline Gin 路由解析
│   ├── tcp.go                  # TCP mux message_id 路由解析
│   ├── structs.go              # Go struct 到 JSON schema
│   └── handler.go              # Handler 请求/响应推断
├── pkg/utils                   # 通用工具
└── web                         # Vue 前端
    ├── src/App.vue             # 主界面
    ├── src/style.css           # 样式
    └── vite.config.js          # Vite 配置
```

## 开发验证

后端测试：

```bash
GOCACHE=/private/tmp/router-api-gocache go test ./...
```

前端构建：

```bash
cd web
npm run build
```

## 常见问题

### 启动时报“获取配置文件失败”

请使用当前启动命令：

```bash
go run cmd/server/main.go --config=configs/server/config.toml
```

项目启动由 Ego 负责解析 `--config` 并加载配置。

### 数据库连接失败

检查 `configs/server/config.toml` 中 `pgsql.routerdb.dsn` 是否正确，并确认当前机器能访问 PostgreSQL 地址和端口。

### 扫描后没有路由

检查目标仓库是否属于当前支持的注册形态：

- HTTP：Gin `GET/POST/PUT/DELETE/PATCH/OPTIONS/HEAD/ANY`
- TCP：`mux.Add(message_id, request_proto, handler)`

同时确认 Webhook 传入的 `project_name`、`root_dir`、`repo_url`、`branch` 是否正确。
