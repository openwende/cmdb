# Wende CMDB API 参考

> 路由事实来源为 [`internal/api/server/`](../internal/api/server/)。响应格式统一约定见 [API_RESPONSE_STANDARD.md](./API_RESPONSE_STANDARD.md)。
>
> 除 `GET /health` 与 `POST /api/v1/auth/login` 外，所有 `/api/v1/*` 与 `/mcp` 请求均需携带 `Authorization: Bearer <JWT>`。写操作（`POST`/`PUT`/`PATCH`/`DELETE`）需要 `admin` 或 `editor` 角色；`/api/v1/auth/users*` 仅限 `admin`。

## 健康检查与认证

- `GET /health` — 服务与数据库连接状态
- `POST /api/v1/auth/login` — 用户名/密码登录，返回 JWT
- `GET /api/v1/auth/me` — 当前登录用户信息与角色
- `GET /api/v1/auth/user-options` — 活跃用户目录（仅 `id`/`username`/`display_name`，已登录角色均可调用）
- `GET|POST /api/v1/auth/users`、`PUT /api/v1/auth/users/:id`、`PUT /api/v1/auth/users/:id/password` — 管理员用户管理

## 业务与业务集

- `GET|POST /api/v1/businesses`、`GET|PUT|DELETE /api/v1/businesses/:id`
- `GET|POST /api/v1/business-sets`、`GET|PUT|DELETE /api/v1/business-sets/:id`
- `GET|POST /api/v1/business-sets/:id/members`、`DELETE /api/v1/business-sets/:id/members/:business_id`
- `GET|POST /api/v1/businesses/:id/custom-fields`、`PUT|DELETE /api/v1/businesses/:id/custom-fields/:field_id`、`GET /api/v1/businesses/:id/form-schema`
- `GET|POST /api/v1/businesses/:id/dynamic-groups`、`GET /api/v1/businesses/:id/dynamic-groups/meta`、`GET|PUT|DELETE /api/v1/dynamic-groups/:id`、`POST /api/v1/dynamic-groups/:id/preview`

## 业务拓扑与主线模型

- `GET /api/v1/topology/tree`、`GET /api/v1/topology/nodes/:node_id`、`GET /api/v1/topology/nodes/:node_id/hosts`
- `POST /api/v1/topology/businesses/:id/initialize`
- `GET|POST /api/v1/topology/sets`、`GET|PUT|DELETE /api/v1/topology/sets/:id`
- `GET|POST /api/v1/topology/modules`、`GET|PUT|DELETE /api/v1/topology/modules/:id`
- `POST /api/v1/topology/hosts/transfer`、`POST /api/v1/topology/hosts/transfer-to-pool`
- `GET|POST /api/v1/mainline/models`、`PUT /api/v1/mainline/models/:id`、`GET /api/v1/mainline/tree`、`GET /api/v1/mainline/settings`
- `POST /api/v1/mainline/nodes`、`PUT|DELETE /api/v1/mainline/nodes/:id`、`POST /api/v1/mainline/nodes/:id/move`

## 主机、云区域与资源池

- `GET|POST /api/v1/hosts`、`POST /api/v1/hosts/batch`、`GET /api/v1/hosts/statistics`、`GET /api/v1/hosts/display/:display_id`、`GET|PUT|DELETE /api/v1/hosts/:id`、`PUT /api/v1/hosts/:id/custom-fields`
- `GET|POST /api/v1/cloud-areas`、`GET /api/v1/cloud-areas/default`、`GET|PUT|DELETE /api/v1/cloud-areas/:id`
- `GET|POST /api/v1/resource-pool/directories`、`GET /api/v1/resource-pool/directories/tree`、`GET|PUT|DELETE /api/v1/resource-pool/directories/:id`、`POST /api/v1/resource-pool/directories/:id/move`
- `GET /api/v1/resource-pool/hosts`、`GET /api/v1/resource-pool/hosts/:id/lifecycle`、`POST /api/v1/resource-pool/hosts/{import,move,allocate,reclaim}`、`GET /api/v1/resource-pool/statistics`

## 动态模型、关联与实例（统一 B 套）

- `GET|POST /api/v1/model-groups`
- `GET|POST /api/v1/dynamic-models`、`GET|PUT|DELETE /api/v1/dynamic-models/:uid`
- `GET|POST /api/v1/dynamic-models/:uid/attributes`、`PUT|DELETE /api/v1/dynamic-models/:uid/attributes/:field_uid`、`GET /api/v1/dynamic-models/:uid/{schema,form-schema}`
- `GET|POST /api/v1/dynamic-models/:uid/associations`、`PUT|DELETE /api/v1/dynamic-models/:uid/associations/:id`、`GET /api/v1/dynamic-models/:uid/{available-relations,relation-capabilities}`
- `GET|POST /api/v1/dynamic-models/:uid/unique-rules`、`PUT|DELETE /api/v1/dynamic-models/:uid/unique-rules/:id`、`POST /api/v1/dynamic-models/:uid/validate-unique`
- `GET|POST /api/v1/dynamic-models/:uid/instances`、`GET|DELETE /api/v1/dynamic-models/:uid/instances/:id`、`GET /api/v1/dynamic-models/:uid/instances/:id/{relation-capabilities,relations,topology,history}`
- `GET|POST /api/v1/association-types`、`PUT|DELETE /api/v1/association-types/:uid`、`POST /api/v1/dynamic-models/relations`、`DELETE /api/v1/dynamic-models/relations/:id`
- `GET /api/v1/instances`、`GET /api/v1/instances/statistics`、`GET /api/v1/instances/:instance_key`、`GET /api/v1/instances/:instance_key/relation-capabilities`
- `GET /api/v1/hosts/import/template`、`POST /api/v1/import-export/*`（详见 [`routes_import_export.go`](../internal/api/server/routes_import_export.go)）

## 进程、模板、服务分类与审计

- `GET|POST /api/v1/process-templates`、`GET|PUT|DELETE /api/v1/process-templates/:id`
- `GET|POST /api/v1/processes`、`POST /api/v1/processes/batch`、`GET|PUT|DELETE /api/v1/processes/:id`、`POST /api/v1/processes/:id/status`
- `GET /api/v1/hosts/:id/processes`、`GET /api/v1/modules/:id/process-summary`
- `GET|POST /api/v1/service-templates`、`GET|PUT|DELETE /api/v1/service-templates/:id`、`POST|DELETE /api/v1/service-templates/:id/process-templates`、`POST /api/v1/service-templates/:id/{create-module,sync}`
- `GET|POST /api/v1/set-templates`、`GET|DELETE /api/v1/set-templates/:id`、`POST /api/v1/set-templates/:id/create-set`
- `GET|POST /api/v1/service-categories`、`PUT|DELETE /api/v1/service-categories/:id`
- `GET /api/v1/audit`、`GET /api/v1/audit/:id`

## MCP Agent 工具

- `ANY /mcp` — Streamable HTTP MCP 服务端点（需携带用户 JWT，只读工具：`search_businesses`、`get_business_topology`、`search_hosts`、`get_host`、`query_host_changes`、`list_pool_directories`）
