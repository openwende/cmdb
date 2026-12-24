---
title: 角色与权限
sources:
  - server/internal/types/auth.go、internal/auth/scope.go、internal/auth/middleware.go（ProtectAPI、AccessScope、ScopeResolver）
  - server/internal/api/server/container.go、server.go（/auth/users 仅管理员、REST 与 /mcp 共用同一 ScopeResolver）
  - server/internal/core/auth/service.go（用户业务范围分配、管理员不能停用或降级自己）
  - server/internal/core/business/service.go（业务人员角色）
  - server/internal/mcpserver/server.go、query.go、tools.go（只读工具 + 业务级范围过滤）
  - web/src/pages/Admin/Users/index.tsx、web/src/store/AuthStore.ts、web/src/locales/zh-CN.json
---

# 角色与权限

## 系统角色与业务级隔离

CMDB 保留三种固定全局角色，并结合**业务级读写隔离**（`auth_user_businesses`，通过可插拔 `auth.ScopeResolver` 解析，便于未来对接统一权限平台）：

- **管理员（admin）**：拥有全局所有业务、资源池、动态模型与用户管理的读写权限。管理员不能停用自己，也不能取消自己的管理员角色。
- **编辑者（editor）**：
  - 可以创建和编辑动态模型定义（模型分组、模型、属性、关联定义、唯一规则）。
  - 对业务域数据（业务、集群、模块、主机、进程、模板、服务分类、动态分组、业务自定义字段、带 `business_id` 的动态模型实例与审计记录），**仅能查看和修改已授权业务**，越权读写返回 403。
  - **资源池策略**：已分配至少一个业务的编辑者可查看资源池目录与主机，并可将资源池主机分配到自己有权限的业务，或将自己有权限业务的主机回收到资源池；不能将主机分配到未授权业务或操作未授权业务的主机。
  - 不能管理用户账号。
- **只读用户（viewer）**：仅能查看已授权业务的数据，不能做任何修改；**不能查看资源池目录与主机**；界面上的修改按钮会被隐藏或置灰，提示"权限不足，无法操作"。
- **未分配业务的非管理员**：无任何业务与资源池可见范围（所有列表均为空，直接按 ID 访问业务/主机/审计返回 403）。

## 业务人员角色

业务人员角色和系统权限是两回事。业务人员（`business_personnel`）是登记在每个业务上的联系人，角色有四种：`sre`（运维）、`developer`（开发）、`tester`（测试）、`bizops`（业务运营）。它只用来记录"这个业务找谁"，**不控制任何访问权限**：登记为某业务的 `sre`，并不代表能访问或修改该业务，实际权限仅由系统角色与用户授权业务范围决定。`search_businesses` 的结果里 `contacts` 按"角色: 联系人"列出业务人员。

## 调查助手的权限

调查助手（AI）只能查询，不能修改任何数据：它能用的 CMDB 工具全部是只读的。助手转发提问者本人的 JWT 调用 `/mcp`，且 `/mcp` 与 REST API 复用同一个 `auth.ScopeResolver` 和 `AccessScope` 判定逻辑，因此助手看到的业务、拓扑、主机、资源池与审计范围和提问者本人在界面上能看到的完全一致——只读用户无法通过 AI 检索未授权业务或资源池。需要转移、回收、修改配置时，应由拥有对应业务编辑权限的人在 CMDB 界面上操作；助手可以说明应该怎么做和有什么风险，但不会替用户执行。

## 权限和审计的关系

只读用户不能修改数据，所以审计里任何变更记录的操作人，都只会是编辑者、管理员，或者没有登录用户的系统操作（记为 `system`）。非管理员查看审计记录时，同样受其授权业务范围过滤，不会看到未授权业务的变更历史。系统当前没有审批流程，拥有某业务编辑权限的人可直接对该业务的主机做分配、转移或回收，审计负责记录事后事实。
