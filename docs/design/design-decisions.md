# 设计决策与细节讨论

> 本文档记录架构设计中各决策点的推理过程、方案对比和细节讨论。
> 架构层面的结论见 [architecture.md](./architecture.md)，本文档聚焦"为什么这么选"和"细节怎么处理"。
>
> **阅读口径（2026-11-08 校准）**：本文是有日期的决策日志，不是逐节都代表当前实现的规格书。§1–19 主要保存 2026-08 方案推理；旧文中的「当前」「Phase 2 微服务化」按当时语境阅读，不能仅改阶段编号就当作现行排期。部署与权限边界看 §25/26，工单自研恢复看 §29，完整状态看 [总控](../review/11-project-control.md)、[路线图](../roadmap.md) 与对应模块。§27/28 的立项量级、字段和零实现判断也是各自登记日快照；后续状态以 Phase 5/6 入口为准。
> **三个易混点**：当前请求认证依赖 Redis 四键检查（§2.4）；utils 已抽取，resource 留本仓（§4）；内部 IAM/工单未按旧 gRPC 蓝图拆服务（§13/25/26）。文中伪代码说明取舍，不作为现行可复制实现。

> **2026-11-15权限模型后继**：[当前模型与引擎复评](authorization-model-and-engine-choice.md)按实际代码和官方资料重核RBAC/ABAC/ReBAC/PBAC。首版继续Casbin＋领域策略，但退役§12/25/26中“不演进/集中PDP不可能/换实现零成本/服务数决定终态”的绝对论证。下面保留有日期的选型史，不能仅据旧评分快照否决后继方案；真实权限缺陷未因此修复。

## 目录

- [1. JWT 无状态策略与权限缓存](#1-jwt-无状态策略与权限缓存)
- [2. Redis 重启与数据恢复](#2-redis-重启与数据恢复)
- [3. 三层鉴权拆分理由](#3-三层鉴权拆分理由)
- [4. 通用工具包是否独立项目](#4-通用工具包是否独立项目)
- [5. 资源级鉴权架构：Gateway 下放 vs 集中](#5-资源级鉴权架构gateway-下放-vs-集中)
- [6. 资源抽象与自注册机制](#6-资源抽象与自注册机制)
- [7. 系统重启与数据初始化幂等性](#7-系统重启与数据初始化幂等性)
- [8. Casbin 策略爆炸：每资源独立 Enforcer](#8-casbin-策略爆炸每资源独立-enforcer)
- [9. JWT 签名算法：HS256 → RS256 演进](#9-jwt-签名算法hs256--rs256-演进)
- [10. Casbin PostgreSQL Adapter 选型](#10-casbin-postgresql-adapter-选型)
- [11. 数据库高可用：PostgreSQL Cluster vs MongoDB 副本集](#11-数据库高可用postgresql-cluster-vs-mongodb-副本集)
- [12. ReBAC 引擎选型：自研 vs OpenFGA vs SpiceDB](#12-rebac-引擎选型自研-vs-openfga-vs-spicedb)
- [13. 微服务通信协议：gRPC 内部 + REST 外部](#13-微服务通信协议grpc-内部--rest-外部)
- [14. 待讨论事项](#14-待讨论事项)
- [15. 工单系统选型：自研 vs 现成产品](#15-工单系统选型自研-vs-现成产品)
- [16. 事件驱动方案：Outbox + Asynq](#16-事件驱动方案outbox--asynq)
- [17. 参考项目借鉴清单](#17-参考项目借鉴清单)
- [18. 部署与代码解耦：一套代码多种部署](#18-部署与代码解耦一套代码多种部署)
- [19. RBAC 继承与级联（业界参考）](#19-rbac-继承与级联业界参考)
- [20. 职责分离（SoD）延后决策](#20-职责分离sod延后决策)
- [21. 软删组织与遗留工单的委托语义](#21-软删组织与遗留工单的委托语义)
- [22. Phase 3 执行结构修订（2026-09-02 所有者拍板）](#22-phase-3-执行结构修订2026-09-02-所有者拍板)
- [23. Phase 3 重定位：工单自研暂缓（内部引擎优先，自研兜底），通用能力 + 内网迁移主线（2026-09-02 所有者拍板）](#23-phase-3-重定位工单自研暂缓内部引擎优先自研兜底通用能力--内网迁移主线2026-09-02-所有者拍板)
- [24. 公司SSO与企业权限治理修订](#24-公司-sso-对接授权码方向与企业权限治理修订)
- [25. 权限架构定版：PDP/PEP 分工、统一网关边界与平台策略库（2026-09-03 讨论定稿）](#25-权限架构定版pdppep-分工统一网关边界与平台策略库2026-09-03-讨论定稿)
- [26. IAM 演进路径、注册原则与支撑边界（2026-09-08 评估；三步走与四墙为助手建议，待所有者确认）](#26-iam-演进路径注册原则与支撑边界2026-09-08-评估三步走与四墙为助手建议待所有者确认)
- [27. Phase 5 立项登记：前端可视化配置线（2026-10-08 所有者指示，规划草案）](#27-phase-5-立项登记前端可视化配置线2026-10-08-所有者指示规划草案)
- [28. Phase 6 立项登记：风险管理模块（2026-10-08 所有者提出；已立项转执行态 2026-10-27/28——六组拍板闭环、00/06 号批准，SSOT = phase6/README·05 §6·07 号，本条存立项时点史实）](#28-phase-6-立项登记风险管理模块2026-10-08-所有者提出已立项转执行态-2026-10-2728六组拍板闭环0006-号批准ssot--phase6readme05-607-号本条存立项时点史实)
- [29. §23 翻案：工单自研恢复为主线（2026-10-09 所有者拍板）](#29-23-翻案工单自研恢复为主线2026-10-09-所有者拍板)
- [30. M-UAA立项与接入要求重核](#30-m-uaa立项与2026-11-12接入要求重核)
- [31. 「找上级/找责任人」来源通则：人工指定为基线，HR 直属上级为进阶（2026-10-24 所有者拍板）](#31-找上级找责任人来源通则人工指定为基线hr-直属上级为进阶2026-10-24-所有者拍板)

---

## 1. JWT 无状态策略与权限缓存

### 1.1 问题背景

JWT 签发后不可变，如果把角色、权限信息塞进 payload，管理员修改用户权限后无法实时生效——必须等 AT 过期或客户端主动 refresh。这对企业内部系统是不可接受的。

### 1.2 方案对比

| 方案 | JWT 内容 | 权限来源 | 实时性 | 性能 | 复杂度 |
|------|---------|---------|--------|------|--------|
| 权限入 JWT | user_id + role + org_id | JWT payload | 最差（等 AT 过期） | 最好（零查询） | 最低 |
| 每次查 DB | user_id | DB | 最好 | 最差（每请求一次 DB） | 低 |
| Redis 缓存（Phase 3 目标） | user_id | Redis（miss 时查 DB） | 好（主动失效） | 好（~0.1ms） | 中 |

### 1.3 目标架构（Phase 3 / 按需）

> **Phase 1 实际做法见 §1.6。** 以下为引入 Redis 权限缓存后的目标形态。

JWT 只存身份标识，权限信息走 Redis 缓存：

```
JWT payload（早期 Phase 1 示意，现行含 typ/pwe 等字段见 modules/auth）:
{
  "uid": 1,
  "username": "admin",
  "jti": "xxx",
  "mcp": false,
  "exp": xxx
}

Redis 缓存（Phase 3）:
perm:user:{userId} → {
  "roles": ["admin", "operator"],
  "org_id": "1",
  "permissions": ["user:create", "article:read", ...]
}
TTL: 30min
```

### 1.4 权限变更实时生效（Phase 3 缓存启用后）

管理员修改用户角色时：
1. DB 事务提交（改 user_roles / role_menus）
2. `DEL perm:user:{userId}` 主动失效缓存
3. （多实例时）Pub/Sub 广播 `cache:invalidate:perm:user:{userId}`

该用户下次请求时 cache miss，从 DB 重新加载最新权限。延迟：下一次请求即生效。

**Phase 1**：无 Redis 权限缓存，Casbin 中间件每次查 `user_roles`，角色变更后**下一次请求即生效**。

### 1.5 Phase 3 缓存方案的额外优势

- **权限不入 JWT**：payload 不含 roles/permissions，变更不必等 AT 过期
- **权限缓存 miss 时查 DB**：仅适用于 **Phase 3 权限缓存**路径；**鉴权链路**（黑名单、`user:disabled`、登录限流）Redis 故障仍 **fail-close 503**
- **多角色支持自然**：Redis 存数组，不需要在 JWT 里设计序列化格式

### 1.6 实施阶段

**Phase 1 原始实现**：JWT 不携带角色/权限，直接角色由 `RoleFetcher` 每请求查库；角色绑定变更不需等 AT 过期。**当前已扩至 BFS 三源角色合并**（直接角色、直接所属组织角色、角色父链），仍无 `perm:user` 权限缓存；菜单/策略变更按现有策略重载流程生效。现行签发与四键检查见 [认证模块](../modules/auth.md)，角色边界见 [鉴权模块](../modules/authz.md)。

**Phase 2b**：扩展 BFS 三源角色合并（组织角色、继承）。

**Phase 3 / 按需**：引入 `perm:user:{userId}` Redis 缓存 + Pub/Sub 失效（多实例、热点优化）。权限仍不入 JWT。

---

## 2. Redis 重启与数据恢复

### 2.1 问题背景

当前 Redis 存储 RT、AT 黑名单、禁用/改密吊销状态与登录限流等；下文设备列表、权限缓存为早期预案，未作为当前已实现能力。Redis 重启后这些数据是否丢失？用户是否需要重新登录？

### 2.2 持久化策略

| 策略 | 机制 | 重启后数据 | 数据丢失窗口 |
|------|------|-----------|-------------|
| RDB（默认） | 定时快照到磁盘 | 恢复到最近一次快照 | 最后一次快照后的数据丢失 |
| AOF | 每条写命令追加到日志 | 几乎全部恢复 | 最多丢 1 秒（`everysec`） |
| RDB + AOF（推荐） | 混合持久化 | 全部恢复 | 最多丢 1 秒 |

**推荐生产环境配置**：

```conf
save 900 1
save 300 10
save 60 10000
appendonly yes
appendfsync everysec
aof-use-rdb-preamble yes
```

### 2.3 各类数据重启后的影响

| 数据 | 丢失影响 | 严重程度 |
|------|---------|---------|
| RT 存储 `refresh:{userId}:{deviceId}` | 丢失窗口内的 RT 失效，对应用户刷新失败需重新登录 | 中（极少数用户） |
| AT 黑名单 `blacklist:at:{jti}` | 已登出的 AT 短暂可用（最多到 AT 过期 **30min**） | 低 |
| 设备列表 `devices:{userId}` | 多设备管理暂时不可用，重新登录后重建 | 低 |
| 权限缓存 `perm:user:{userId}` | **无影响**，cache miss 自动查 DB 回填 | 无 |
| 登录限流 `lock:login:{employee_no}` | 计数/锁丢失会削弱原有限流，不能理解为继续锁定 | 按恢复窗口评估 |

### 2.4 是否所有用户需要重新登录

**不能仅按 JWT 尚未过期来判断。** `internal/middleware/jwt.go` 的 `JWT` 在签名、类型、过期校验后，逐请求检查 `blacklist:at:{jti}`、`user:disabled:{uid}`、`user:at_min_iat:{uid}`、`user:pw_epoch:{uid}`；Redis 命令异常返回 503，采用 fail-close。密码纪元还与 token 的 `pwe` 比较，防止重新登录清禁用键后旧 AT 复活。

Redis 恢复且吊销状态完整时，仍有效的会话可以按原规则继续；RT 丢失会使刷新失败。若持久化恢复丢了黑名单/密码纪元等安全状态，不能只用“缓存 miss 查 DB”解释，也不能推断只影响刷新用户。实际恢复与会话处置须核对丢失的数据类型，见 [认证模块](../modules/auth.md) 与 [运行手册](../ops/runbook.md)。

<details>
<summary>早期估算（已被上述实现校正，不作为恢复承诺）</summary>

**不需要。** AT 是无状态 JWT，校验只依赖签名和过期时间，不依赖 Redis。

- 持有有效 AT 的用户 → 正常访问（权限缓存 miss，多一次 DB 查询）
- AT 过期需要刷新的用户 → RT 可能丢失 → 刷新失败 → 需重新登录

**受影响比例估算**：假设 1000 在线用户，AT 有效期 **30min**，Redis 重启 30 秒：
- 这 30 秒内 AT 过期需刷新的用户 ≈ 1000 × (30s / 30min) ≈ **17 人**
- 仅这 17 人中 RT 在丢失窗口内的才需要重新登录

</details>

### 2.5 Redis 降级策略

**鉴权链路（JWT 黑名单、`user:disabled`、登录限流）采用 fail-close**：Redis 查询失败返回 **503**，禁止 fail-open 放行。

| 功能 | Redis 不可用时的行为 | 策略 |
|------|---------------------|------|
| AT 签名校验 | 正常（不依赖 Redis） | — |
| 黑名单 / `user:disabled` / `user:at_min_iat` / `user:pw_epoch` | **503**（Redis 命令异常） | fail-close；缺键另按纪元兼容规则判定 |
| 登录限流 | **503** 或拒绝登录 | fail-close |
| 权限缓存（Phase 3） | 降级为查 DB | 功能正常，性能下降 |
| RT 刷新 | 失败，需重新登录 | 无法降级 |

---

## 3. 三层鉴权拆分理由

### 3.1 问题背景

架构中将鉴权分为三层：路由级 RBAC（Casbin）、资源级组织关系查询（ltree）、资源属主判断（ABAC）。为什么第二层和第三层要拆开，而不是统一处理？

### 3.2 第二层 vs 第三层的区别

| 维度 | 第二层：组织关系查询 | 第三层：资源属主判断 |
|------|---------------------|---------------------|
| 判断内容 | 用户与资源是否有**组织关系链**（如：所属组织的项目） | 资源的 **owner_id** 是否等于当前用户 |
| 数据来源 | ltree 路径遍历（org → project → resource） | 资源记录的 owner 字段 |
| 性能 | 需要 SQL 递归查询或路径遍历 | 单行比较，O(1) |
| 适用场景 | "我所在组织的项目我能不能看" | "这篇文章是不是我写的" |
| 实现方式 | 独立 SQL 查询 | 代码内联判断（加载资源后比较 owner_id） |

### 3.3 为什么不统一到 ReBAC

如果把属主判断也塞进 ReBAC：
- 每次都需要查关系表，即使判断逻辑只是简单的 `owner_id == userId`
- ReBAC 的关系遍历有性能开销，属主判断本应是 O(1)
- 语义上，"我是资源主人"和"我通过组织关系能访问资源"是两种不同的权限模型

### 3.4 执行顺序

```
请求 → 第一层 RBAC（路由级，Casbin 快速过滤）
     → 第二层 可见性（资源级，ltree 组织关系 / assigned scope）
     → 第三层 canOperate（动作权，属主判断作为输入而非短路层）
```

三层是**合取**关系（Allow ⟺ L1 ∧ L2 ∧ canOperate）：前一层拒绝则直接返回，不进入下一层。大多数请求在第一层就被拦截。

> **决策（路径 A，2026-08-26 拍板）**：L2 可见性在前，属主判断不短路 L2。属主是可见性集合的一个特例（assigned scope = 仅属主可见），不是独立短路层。详见 [phase2/11-authz-architecture-review §2](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase2/11-authz-architecture-review.md#2-q1l2l3-执行顺序已拍板l2-可见性在前路径-a)。

---

## 4. 通用工具包是否独立项目

> **现行状态**：本节保留最初“先内置”的推理；随后已完成独立 `zhuzhao-utils` 抽取，各仓按各自 `go.mod` 固定版本消费，不以库 HEAD 代替版本证明。`internal/pkg/resource` 绑定本仓身份与业务数据，按 §25.3 留在 zhuzhao；早期临时 `replace` 不是现行交付要求。


### 4.1 问题背景

logger、crypto、errcode、response 等工具包在后续多个微服务中都会用到。是现在就提取到独立项目，还是先放当前项目内？

### 4.2 建议

**先放当前项目内，后续按需提取。**

### 4.3 理由

| 阶段 | 策略 | 理由 |
|------|------|------|
| 当前（单服务） | 放 `internal/pkg/` 下 | 接口还在变，提前抽象会增加修改成本 |
| 2-3 个服务时 | 提取到独立 Go module | 接口趋于稳定，通过 `go.mod` replace 引用 |
| 多服务成熟后 | 独立仓库 + 语义化版本 | 正式发布，各服务按需升级 |

### 4.4 预留点

当前 `internal/pkg/` 下的包设计时注意：
- 不依赖业务 model 和 config 结构（或通过接口解耦）
- logger 已通过 `config.LogConfig` 耦合了配置结构，提取时需要改为传参
- crypto、errcode、response 无业务依赖，提取成本最低

---

## 5. 资源级鉴权架构：Gateway 下放 vs 集中

### 5.1 问题背景

最初设想：所有鉴权（路由级 + 资源级）全部在本项目（Gateway/底座）做。深入思考后提出：资源级鉴权是否应该下放到下游业务服务？API Gateway 只负责路由级校验？业界标准做法是什么？

### 5.2 业界标准：分层鉴权 + PEP/PDP 模式

OWASP、NIST SP 800-204B、Cerbos、AuthZed 一致推荐的模式：

```
请求 → API Gateway（PEP-1：粗粒度）
     │  认证：验证 JWT，提取用户身份
     │  路由级鉴权：这个用户能访问这个接口吗？（角色/scope 检查）
     │  限流、CORS、安全头
     │
     → Microservice（PEP-2：细粒度）
        资源级鉴权：这个用户能操作这条具体数据吗？
        │
        ├─ 方式 A：代码内联判断（简单场景）
        ├─ 方式 B：调用 PDP 服务（复杂场景）
        └─ 方式 C：嵌入式策略库（折中）
```

**NIST 三角色模型**：
- **PAP**（Policy Administration Point）：管理员配置策略
- **PDP**（Policy Decision Point）：评估策略，返回 allow/deny
- **PEP**（Policy Enforcement Point）：执行决策（Gateway 或 Service 代码）

### 5.3 为什么 Gateway 不做资源级鉴权

OWASP 明确指出：

> "Gateway-only authorization cannot safely handle object-level decisions, internal east-west traffic, or service-specific business logic."

原因：**Gateway 没有业务数据**。

```
POST /api/v1/users/delete  (body: {id: "U001"})

Gateway 层：
  - 能判断：用户是否有 "user:delete" 权限 → ✅
  - 不能判断：用户是否是 U001 的组织管理员 → ❌（需要查 DB）
  - 不能判断：U001 是否是系统用户 → ❌（需要查 DB）
  - 不能判断：U001 是否在删除者的子组织中 → ❌（需要查组织树）
```

如果硬要把资源级鉴权放到 Gateway，Gateway 就需要访问所有业务数据库，变成一个超级单体——违背微服务的初衷。

### 5.4 各方案对比

| 方案 | 新依赖 | Phase 1 适用 | 可配置 | 社区 | 决策 |
|------|--------|-------------|--------|------|------|
| Casbin ABAC | 无 | 部分适用（属主） | 部分 | 大 | 不单独用 |
| SpiceDB（Zanzibar） | 独立服务 | 过重 | 完全 | 大 | Phase 2 评估 |
| Warden | 嵌入库 | 可用 | 完全 | 小 | 不采用 |
| 自研 ConditionType | 无 | 可用 | 完全 | 无 | 不采用 |
| **代码内联 + SQL** | **无** | **适用** | **否** | **大(Casbin)** | **Phase 1 采用** |

### 5.5 采用方案：分层 + 分阶段

**Phase 1（当前，单体底座）**：

```
本项目（单体底座）:
  ├─ 中间件层：认证（JWT）+ 路由级鉴权（Casbin）
  └─ Service/Handler 层：资源级鉴权（代码内联判断）
      ├─ 属主判断：if userId == resource.CreatedBy
      ├─ 组织关系：SQL ltree 查询
      └─ 超管 bypass：if hasRole(roles, "ROLE_ADMIN")
```

- 路由级：Casbin RBAC（已用 Casbin）
- 资源级：代码内联 + PostgreSQL ltree SQL 查询
- 列表过滤：SQL WHERE 子句内联
- 零新依赖，代码分层上明确隔离 Gateway 逻辑和 Service 逻辑

**Phase 2（未来微服务化时）**：

```
API Gateway:
  - 认证 + Casbin 路由级鉴权
  - 传递 user_id + roles 到下游（通过 JWT 或 header）

各微服务:
  - 接收 user_id + roles
  - 自己做资源级鉴权
  - 可选：调用 PDP 服务（如果策略复杂）

可选 PDP:
  - SpiceDB（ReBAC 场景复杂时）
  - 或继续用代码内联（如果逻辑简单）
```

### 5.6 不采用自研 ConditionType 引擎的理由

现有系统 zhuzhao 的 9 种 ConditionType 设计虽然完整，但新框架不采用：

- **使用者少、无社区**：出了问题只能自己查
- **Phase 1 场景简单**：代码内联足够，不需要引擎
- **PostgreSQL ltree** 让组织关系查询变成一条 SQL，不需要引擎
- **未来需要策略可配置时**：可引入 JSONB 策略表 + evaluator 或 PDP 服务

### 5.7 关键原则

1. **Gateway 只做认证 + 路由级鉴权**——不做资源级判断
2. **资源级鉴权在 Service 层**——代码内联，逻辑清晰
3. **代码分层隔离**——为未来微服务化做准备
4. **不过度设计**——Phase 1 不引入 PDP，Phase 2 按需评估

---

## 6. 资源抽象与自注册机制

> **实现边界**：接口/Registry 已落地，生产中自注册的业务 Resource 是工单；下列 User/Role/Org/MenuResource 属原设计示例，不代表都已注册。当前 `Filter` 还包含显式 `Unscoped`，空过滤不得默认为全量；单对象判定遵循 L1 ∧ L2 ∧ L3，不能把示例中的属主判断当作任意写操作放行。源码锚点：`internal/pkg/resource/registry.go` 的 `Resource`/`Filter`，`internal/service/ticket/service.go` 的 `NewTicketService` 与 `resource.go` 的 `Authorize`/`canOperate`。


### 6.1 问题背景

用户、组织、角色、菜单、Casbin 策略，以及工单等业务服务，都需要资源级鉴权。如果每种资源的鉴权逻辑散落在各处，维护成本高且容易遗漏。借鉴现有系统 zhuzhao 的 `ResourceService` 自注册机制，将每种资源抽象为统一接口，各自实现鉴权策略并统一注册。

同时，这些服务自身也有对外管理接口（如管理员管理用户、角色、组织、菜单），这些接口也需要路由级 + 资源级鉴权——形成"鉴权服务自身也需要鉴权"的场景。这引出服务部署和依赖关系的设计问题。

### 6.2 核心场景

**目标系统**：通用办公管理后台。

- 每个部门/虚拟组织有对应权限
- 权限管理达到资源级检查
- 每种服务（用户、组织、角色、Casbin 策略、工单等）看作一种"资源"
- 每种资源的通用能力抽象为接口，各自实现并统一注册

### 6.3 资源接口抽象

```go
// Resource 接口：每种资源类型实现此接口
type Resource interface {
    // 元数据
    Code() string              // "user", "role", "ticket"
    Name() string              // "用户", "角色", "工单"
    Actions() []string         // ["create", "read", "update", "delete"]

    // 资源级鉴权（PEP-2）
    Authorize(ctx context.Context, req AuthorizeRequest) (bool, error)

    // 列表过滤（数据级权限）
    GetFilter(ctx context.Context, userID int64, action string) (Filter, error)
}

// AuthorizeRequest 统一鉴权请求
type AuthorizeRequest struct {
    UserID     int64
    Roles      []string
    Action     string          // "create", "read", "update", "delete"
    ResourceID string          // 具体资源 ID（create 时为空；业务 ID 也可用 int64）
    Context    map[string]any  // 扩展上下文
}

// ResourceRegistry 资源注册表
type ResourceRegistry interface {
    Register(res Resource)
    Get(code string) (Resource, bool)
    List() []Resource
    Authorize(ctx context.Context, resourceCode string, req AuthorizeRequest) (bool, error)
}
```

### 6.4 自注册机制

每个 Service 在构造函数中注册自己的资源定义，借鉴现有系统的模式：

```go
// internal/service/user/service.go
func NewUserService(repo repository.UserRepo, registry resource.Registry) *UserService {
    s := &UserService{repo: repo}

    // 自注册资源
    registry.Register(&UserResource{service: s})
    return s
}

// internal/service/user/resource.go
type UserResource struct {
    service *UserService
}

func (r *UserResource) Code() string { return "user" }
func (r *UserResource) Actions() []string { return []string{"create", "read", "update", "delete"} }

func (r *UserResource) Authorize(ctx context.Context, req resource.AuthorizeRequest) (bool, error) {
    // 超管 bypass
    if hasRole(req.Roles, "admin") {
        return true, nil
    }
    // 属主判断
    user, err := r.service.GetByID(ctx, req.ResourceID)
    if err != nil {
        return false, err
    }
    return user.CreatedBy == req.UserID, nil
}
```

### 6.5 资源注册表与鉴权链路

```
请求 → JWT 中间件（认证）
     → Casbin 中间件（路由级鉴权）
     → Handler
        → registry.Authorize(ctx, "user", req)
           → UserResource.Authorize(ctx, req)
              ├─ 超管 bypass
              ├─ 属主判断
              └─ 组织关系判断（SQL ltree）
```

### 6.6 "鉴权服务自身也需要鉴权"问题

用户/角色/组织/菜单等管理接口本身也是 HTTP 路由，经过同一套 Casbin 中间件做路由级鉴权。这不是循环依赖，而是**分层执行**：

```
1. JWT 中间件：验证 token → 提取 user_id（不依赖任何业务数据）
2. Casbin 中间件：路由级鉴权（查 Casbin 策略表，不依赖业务 Service）
3. Handler → Service：资源级鉴权（查业务数据）
```

Casbin 策略表是独立的数据源（`casbin_rule` 表），不依赖 User/Org Service。中间件层和 Service 层是**串行但解耦**的：中间件层只读 Casbin 策略表，Service 层读业务表。

### 6.7 服务部署策略

**Phase 1（单体底座，当前）**：所有服务在一个进程内，通过 Wire DI 注入。资源注册表是内存级别的单例，启动时各 Service 构造函数自注册。

```
单体进程：
  ├─ middleware（JWT + Casbin）
  ├─ ResourceRegistry（内存注册表）
  ├─ UserService → 注册 UserResource
  ├─ RoleService → 注册 RoleResource
  ├─ OrgService → 注册 OrgResource
  ├─ MenuService → 注册 MenuResource
  └─ TicketService → 注册 TicketResource
```

**Phase 2（微服务化时）**：有两种演进路径：

| 路径 | 描述 | 优点 | 缺点 |
|------|------|------|------|
| A：Auth 底座独立部署 | 用户/角色/组织/菜单/Casbin 作为一个 IAM 服务部署，业务服务（工单等）独立部署 | IAM 职责清晰，业务服务解耦 | 业务服务仍需调用 IAM 获取用户/组织信息 |
| B：全部拆分 | 每个服务独立部署 | 完全解耦 | 服务间调用复杂，需要 PDP 或数据复制 |

**推荐路径 A**：IAM 底座作为共享服务，提供用户/组织/角色/菜单的管理和查询能力。业务服务通过 API 或 gRPC 调用 IAM 获取身份信息，自己做资源级鉴权。

### 6.8 关键设计原则

1. **资源接口统一**：所有需要资源级鉴权的 Service 实现 `Resource` 接口
2. **自注册**：Service 构造函数注册资源定义，不改注册中心代码（开闭原则）
3. **注册表是内存态**：Phase 1 不持久化资源定义到 DB（代码即定义），Phase 2 按需评估
4. **管理接口走同一套中间件**：用户/角色/组织的管理接口和业务接口一样过 JWT + Casbin
5. **Casbin 策略表独立**：中间件层只读 `casbin_rule` 表，不依赖业务 Service，无循环依赖

---

## 7. 系统重启与数据初始化幂等性

### 7.1 问题背景

现有系统 zhuzhao 存在一个问题：每次重启时执行初始化逻辑（如创建 admin 用户），会导致 admin 用户的 `created_by`、`created_at` 等时间戳被更新，覆盖原始创建信息。这类"初始化不幂等"的问题需要在新框架中规避。

### 7.2 问题根因

现有系统的 `App.Run()` 在启动时执行 `normal.Sync()` + `httpSvcs.Sync()` 预加载元数据。如果初始化逻辑用"先删后建"或"无条件 upsert"，就会覆盖已有数据。

### 7.3 幂等性原则

**初始化操作必须是幂等的**：无论执行多少次，结果一致。已有数据不被修改。

| 操作类型 | 幂等做法 | 非幂等做法（避免） |
|---------|---------|-------------------|
| 创建 admin 用户 | `INSERT ... ON CONFLICT DO NOTHING` | 先 DELETE 再 INSERT |
| 创建 admin 角色 | 查询不存在才插入 | 无条件 upsert（覆盖时间戳） |
| 创建初始菜单 | 按 code 查询，不存在才插入 | 每次 upsert 全量覆盖 |
| Casbin 策略同步 | `INSERT ... ON CONFLICT DO NOTHING` | 先清空再批量插入 |

### 7.4 初始化分层

初始化分为三个层次，职责和执行时机不同：

```
层次 1：Schema 迁移（golang-migrate，显式执行）
  ├─ 建表、索引、外键
  └─ 时机：部署前手动执行或 CI/CD 自动执行
  └─ 幂等性：golang-migrate 自身保证（版本号追踪）

层次 2：种子数据（migration 文件，随 Schema 一起执行）
  ├─ 4 系统角色、admin 用户（绑定 superadmin）、初始菜单、初始组织
  └─ 时机：migration 执行时
  └─ 幂等性：INSERT ... ON CONFLICT DO NOTHING

层次 3：运行时 Sync（应用启动时，可选）
  ├─ Casbin 策略同步（从角色-菜单关系生成 API 策略）
  ├─ 系统资源保护标记（is_system）
  └─ 时机：App.Run() 启动时
  └─ 幂等性：desired-state sync（更新已存在、删除孤立，但保留 created_at/created_by）
```

### 7.5 种子数据 migration 设计

种子数据放在独立 migration 文件中，用 `ON CONFLICT DO NOTHING` 保证幂等。完整示例见 [data-init.md](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/proposal/data-init.md) §4.2。

```sql
-- migrations/000002_seed.up.sql（节选）

-- 角色（已存在则跳过，不覆盖；主键 BIGSERIAL 自增）
INSERT INTO roles (code, name, description, is_system) VALUES
  ('superadmin', '超级管理员', '系统最高权限', true),
  ('admin', '管理员', '系统管理员', true)
ON CONFLICT (code) DO NOTHING;

-- admin 用户（已存在则跳过；登录用工号 E000001）
INSERT INTO users (username, employee_no, password, real_name, status, is_system, tenant_id)
SELECT 'admin', 'E000001', '$2a$12$xxxxx', '系统管理员', 1, true, 1
WHERE NOT EXISTS (
  SELECT 1 FROM users WHERE employee_no = 'E000001'
);

-- admin 用户关联 superadmin 角色（用 code/username 解析 id，避免硬编码 UUID）
INSERT INTO user_roles (user_id, role_id)
SELECT u.id, r.id FROM users u, roles r
WHERE u.username = 'admin' AND r.code = 'superadmin'
ON CONFLICT (user_id, role_id) DO NOTHING;
```

### 7.6 运行时 Sync 的安全规则

对于应用启动时需要同步的数据（如 Casbin 策略），遵循以下规则：

1. **保留审计字段**：`created_at`、`created_by` 永远不覆盖。upsert 只更新业务字段。
2. **desired-state 模式**：对比期望状态与实际状态，只更新差异部分。
3. **系统资源标记**：`is_system = true` 的记录在 Sync 中受保护，不被删除。
4. **按安全级别决定失败行为**：一般非安全性刷新可 Warn；权限目录与绑定完整性失败必须阻止启动。当前 `internal/app/app.go` 的 `NewApp` 执行 `AuditRouteCatalog` 与 `AuditPageWriteBindings`，查询失败或发现缺口均返回错误。不得用本节早期 Role Sync 伪代码绕过这些守卫。

```go
// 伪代码：安全的 Sync 实现
func (s *RoleService) Sync(ctx context.Context) error {
    desired := s.getDesiredRoles() // 代码中定义的系统角色
    actual, err := s.repo.FindSystemRoles(ctx)
    if err != nil {
        return err
    }

    for _, d := range desired {
        a, exists := findByCode(actual, d.Code)
        if !exists {
            // 不存在 → 插入
            s.repo.Insert(ctx, d)
        } else {
            // 已存在 → 只更新 name/description，不碰 created_at/created_by
            s.repo.UpdateSystemFields(ctx, a.ID, d.Name, d.Description)
        }
    }
    // 孤立的系统角色（is_system=true 但 desired 中没有）→ 保留不删（安全策略）
    return nil
}
```

### 7.7 关键原则

1. **Schema 迁移和种子数据分离**：建表和初始数据是不同的 migration 文件
2. **种子数据用 `ON CONFLICT DO NOTHING`**：不覆盖已有记录
3. **运行时 Sync 保留审计字段**：`created_at`/`created_by` 永远不覆盖
4. **系统资源不删除**：`is_system = true` 的记录在 Sync 中不被清理
5. **安全目录校验 fail-fast**：非安全刷新才可按既有策略 Warn；迁移与种子仍显式执行，不由 App 启动代办

---

## 8. Casbin 策略爆炸：每资源独立 Enforcer

> **效力限定**：本节为备选机制，不是已建的多 Enforcer 架构。当前工单仍用领域代码 + SQL，ReBAC/PBAC 的演进触发按 §25.4；“需要可配置策略”只是评估输入，不自动批准新增引擎或表。§8.6 的独立表与 §10.4 的共表过滤是当时两种候选，不是同时存在的当前 schema。


### 8.1 问题背景

现有系统使用 Restrict 的一个重要原因就是避免 Casbin 策略爆炸。如果所有资源级权限都塞进 Casbin，策略量 = 角色数 × 资源数 × 动作数，可能达到数万甚至数十万条。

用户提出：可以接受每个资源有自己的 enforcer，即每个资源类型一个独立的 Casbin enforcer 实例，各自管理自己的策略空间。

### 8.2 策略爆炸的根因

```
单个 Casbin enforcer 的策略量：
  = 角色数 × 资源类型数 × 每种资源的实例数 × 动作数

例如：10 角色 × 5 资源类型 × 1000 资源实例 × 4 动作 = 200,000 条策略
```

即使只做路由级 RBAC（角色 × API 路径 × 方法），策略量可控（~1000 条）。但一旦要做资源级，策略量爆炸。

### 8.3 方案：每资源独立 Enforcer

将 Casbin 的使用分为两层：

```
路由级 Enforcer（全局唯一）：
  策略：角色 × API 路径 × HTTP 方法
  量级：~1,000 条
  模型：RBAC，sub=角色，obj=路径，act=方法

资源级 Enforcer（每资源类型一个）：
  策略：角色 × 资源ID × 动作  或  角色 × 条件 × 动作
  量级：每类资源独立，互不影响
  模型：ABAC 或 RBAC + 条件
```

### 8.4 每资源 Enforcer 的适用场景

| 场景 | 是否需要独立 enforcer | 原因 |
|------|---------------------|------|
| 路由级 RBAC | 不需要，全局唯一 | 策略量可控 |
| 资源属主判断 | 不需要 | 代码内联 `owner_id == userId`，O(1) |
| 组织关系判断 | 不需要 | SQL ltree 查询，一条 SQL 解决 |
| 可配置的资源策略 | **需要** | 管理员要能配置"编辑只能读本组文章"，且策略可变 |
| 复杂 ReBAC（多级关系链） | **需要** | 策略复杂度高，隔离避免互相影响 |

### 8.5 与资源抽象的关系

每资源 Enforcer 与第 6 节的资源抽象机制结合：每个 `Resource` 实现可以选择是否使用 Casbin enforcer。

```go
type Resource interface {
    Code() string
    Actions() []string
    Authorize(ctx context.Context, req AuthorizeRequest) (bool, error)
}

// 简单资源：代码内联判断，不需要 Casbin
type UserResource struct { ... }
func (r *UserResource) Authorize(ctx, req) (bool, error) {
    if hasRole(req.Roles, "admin") { return true, nil }
    user, _ := r.service.GetByID(ctx, req.ResourceID)
    return user.CreatedBy == req.UserID, nil
}

// 复杂资源：使用独立 Casbin enforcer
type TicketResource struct {
    enforcer *casbin.SyncedEnforcer // Ticket 专属 enforcer
    ...
}
func (r *TicketResource) Authorize(ctx, req) (bool, error) {
    if hasRole(req.Roles, "admin") { return true, nil }
    // 查 Ticket 专属策略
    return r.enforcer.Enforce(req.UserID, req.ResourceID, req.Action)
}
```

### 8.6 策略存储

每资源 enforcer 的策略存储方案：

```
方案 A：共享 casbin_rule 表 + ptype 字段区分
  casbin_rule 表增加 ptype 字段（"route" / "ticket" / "doc"）
  每个 enforcer 查询时过滤 ptype
  优点：一张表管理
  缺点：大表索引压力

方案 B：每资源独立表
  casbin_rule_route    （路由级策略）
  casbin_rule_ticket   （工单策略）
  casbin_rule_doc      （文档策略）
  每个 enforcer 对应一张表
  优点：隔离性好，单表数据量小
  缺点：表数多，管理稍复杂
```

**推荐方案 B**：每资源独立表。路由级策略量小且稳定（~1000 条），资源级策略可能增长，隔离存储避免互相影响。

### 8.7 Phase 1 vs Phase 2

**Phase 1**：大部分资源用代码内联判断（属主、组织关系），不引入资源级 Casbin enforcer。只有当某类资源的策略需要管理员可配置时，才为其创建独立 enforcer。

**Phase 2**：按需为复杂资源引入独立 enforcer，或引入 PDP 服务（SpiceDB / Cerbos）统一管理。

### 8.8 关键原则

1. **路由级 Casbin 全局唯一**——所有 API 路由鉴权共用一个 enforcer
2. **资源级按需引入**——简单资源用代码内联，复杂资源用独立 enforcer
3. **每资源 enforcer 独立存储**——避免策略表互相影响
4. **资源接口统一**——无论用 Casbin 还是代码内联，对外都实现 `Resource` 接口
5. **避免策略爆炸**——不在单个 enforcer 中塞所有资源级策略

---

<a id="9-jwt-签名算法hs256-rs256-演进"></a>

## 9. JWT 签名算法：HS256 → RS256 演进

### 9.1 问题背景

旧系统用 RSA 4096 非对称签名。新框架选 HS256 还是 RS256？

### 9.2 业界共识（2026）

| 算法 | 类型 | 适用场景 | 验签方能否伪造 Token |
|------|------|---------|-------------------|
| HS256 | 对称（共享 secret） | 单体/同一信任域 | **能**（持有 secret 即可签发） |
| RS256 | 非对称（RSA 私钥签发/公钥验签） | 微服务/跨信任域 | **不能**（公钥只能验签） |
| ES256 | 非对称（ECDSA） | 现代项目 | **不能**（更小更快） |

业界一致结论：**单体用 HS256，微服务用 RS256/ES256**。

### 9.3 决策

**Phase 1（单体底座）：HS256**

- 签发和验签在同一个进程内，不存在 secret 分发问题
- 实现最简单，配置一个 secret 即可
- 性能最好（HMAC 微秒级 vs RSA 毫秒级）

**Phase 3（拆服务时）：切换 RS256**

- Auth 服务持有私钥签发 Token
- 业务服务通过 JWKS endpoint 获取公钥验签
- 业务服务被攻破也不能伪造 Token（blast radius 小）
- 密钥轮换通过 JWKS overlap window 实现

### 9.4 代码预留

> ⚠ 2026-09-22 虚标审计勘误（**曾被 25bda2e 误回退，本轮恢复——见 phase4/02 §5.5 行 25**）：算法切换构造器（NewHS256Manager/NewRS256Manager/method 字段）未落码——实况=utils jwt.Manager 仅 HS256 硬编码；**pin 算法防 key-confusion 属实**（验签强制 HMAC）。RS256/JWKS 维持 roadmap 预留条件触发。

JWT Manager 接口设计支持算法切换：

```go
type JWTManager struct {
    method jwt.SigningMethod // Phase 1: HS256; Phase 3 拆服务: RS256
    key    interface{}       // Phase 1: []byte; Phase 2: *rsa.PrivateKey
}

// Phase 1: HS256
func NewHS256Manager(secret string) *JWTManager {
    return &JWTManager{
        method: jwt.SigningMethodHS256,
        key:    []byte(secret),
    }
}

// Phase 3: RS256（拆 IAM 时）
func NewRS256Manager(privateKey *rsa.PrivateKey) *JWTManager {
    return &JWTManager{
        method: jwt.SigningMethodRS256,
        key:    privateKey,
    }
}
```

**安全要求**：验签时必须显式 pin 算法，防止 key-confusion 攻击（攻击者用 HS256 算法 + RSA 公钥伪造 Token）。

### 9.5 关键原则

1. **Phase 1 用 HS256**——单体场景最简方案，secret 存环境变量
2. **Phase 3 切换 RS256**——拆服务时必须切换，公钥通过 JWKS 分发
3. **显式 pin 算法**——验签时强制校验 `alg` 字段，防 key-confusion
4. ~~**接口预留**——JWTManager 设计时支持算法切换，切换时只改构造函数~~（⚠ 2026-09-22 虚标审计勘误：未落码，见节首勘误）

---

## 10. Casbin PostgreSQL Adapter 选型

### 10.1 问题背景

Phase 1 骨架阶段用内存 Adapter（`memdb`），生产环境必须持久化到 PostgreSQL。需要选定一个社区维护、兼容 Casbin v3 + pgx v5 的 Adapter。

### 10.2 候选方案对比（2026-08 调研）

| Adapter | Casbin 版本 | pgx 版本 | pgxpool | Batch | Filtered | Updatable | Stars | 维护状态 |
|---------|------------|---------|---------|-------|----------|-----------|-------|---------|
| `pckhoi/casbin-pgx-adapter/v3` | v2 | v5 | ❌（单 Conn） | ❌ | ✅ | ❌ | ~150 | 停滞（v3.2.0 2024-08） |
| `noho-digital/casbin-pgx-adapter` | **v3** | **v5** | ✅ | ✅ | ✅ | ✅ | 新 | 活跃（v1.2.2 2026-07） |
| `onlyin32bit/casbin-pgx-pgxpool-adapter` | v3 | v5 | ✅ | ✅ | ❌ | ✅ | 3 | 新（2026-02） |
| 官方 `casbin/gorm-adapter` | v2 | GORM（非 pgx 原生） | ✅ | ✅ | ✅ | ✅ | ~600 | 活跃 |

### 10.3 决策

**选型：`noho-digital/casbin-pgx-adapter`（Casbin v3 + pgx v5）**
- SSOT：[phase1/03-authz.md](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase1/03-authz.md)、[phase1/01-infra.md](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase1/01-infra.md)
- 兼容 Casbin v3（API 与 v2 基本一致，迁移成本低）
- 兼容 pgx v5（项目当前版本）
- 支持 pgxpool（通过 `NewAdapterWithPool` 传入现有连接池）
- 支持 Batch + Filtered + Updatable，功能最全
- 活跃维护（v1.2.2 2026-07）

**为什么不选 GORM Adapter**：
- 项目 DB 层用 pgx 原生，引入 GORM 会多一层 ORM 抽象
- GORM 对 pgx 的 ltree、JSONB 等 PostgreSQL 特性支持不如原生
- 保持技术栈一致性

### 10.4 与"每资源独立 Enforcer"的兼容性

每个资源独立 Enforcer 意味着多个 Enforcer 实例共享同一个数据库。方案：

```sql
-- 所有 Enforcer 共用一张 casbin_rule 表，用 v0 字段区分资源类型
CREATE TABLE casbin_rule (
    id    BIGSERIAL PRIMARY KEY,
    ptype VARCHAR(100),  -- "p" 或 "g"
    v0    VARCHAR(100),  -- 资源类型标识（如 "user", "ticket"）
    v1    VARCHAR(100),  -- sub（角色）
    v2    VARCHAR(100),  -- obj（路径）
    v3    VARCHAR(100),  -- act（方法）
    v4    VARCHAR(100),
    v5    VARCHAR(100)
);
```

每个 Enforcer 初始化时用 `FilteredAdapter` 按 `v0` 过滤加载自己的策略，互不干扰。

### 10.5 SyncedEnforcer 兼容性

`noho-digital/casbin-pgx-adapter` 实现了标准 `Adapter` 接口（含 Context/Batch/Filtered/Updatable），可直接传入 `casbin.NewSyncedEnforcer(model, adapter)`。`SyncedEnforcer` 内部加锁保证并发安全，与 Adapter 无冲突。

---

## 11. 数据库高可用：PostgreSQL Cluster vs MongoDB 副本集

### 11.1 背景

数据库选型必须在项目初期确定——数据库迁移成本极高。需要综合考虑高可用、事务、查询能力等因素。

### 11.2 可选方案

| 维度 | PostgreSQL | MongoDB |
|------|-----------|---------|
| 云服务版本 | PG 15 | 4.4.13 |
| 云服务高可用架构 | Cluster（2 服务器 + 1 VIP） | 3 节点副本集 |
| failover 机制 | VIP 切换 + replica 提升 | 原生 Raft 选举 |
| failover 速度 | 秒级（VIP 漂移 + PG promote） | 10 秒内（Raft 选举） |
| 写一致性 | `synchronous_standby_names` | `w: majority` |
| root 权限 | 不需要（云托管） | 不需要（云托管） |

### 11.3 决策：PostgreSQL

**Phase 1**：自建单节点 PG 15（开发/小规模生产）。
**Phase 2**：迁移到云托管 PG Cluster（2 服务器 + VIP），高可用由云服务管理。

### 11.4 选 PostgreSQL 的理由

1. **ltree 不可替代**——组织树是本系统核心能力。PG ltree 一条 SQL 做层级查询/祖先判断；MongoDB 无等价物，需物化路径 + 应用层递归。
2. **强 ACID 事务**——user、user_roles、user_orgs 多表关联更新需原子性。MongoDB 支持多文档事务；本项目选择 PG 依赖现有关系模型、约束和技术栈，不以“Mongo 只能异步”作为依据。旧 16MB 总事务限制说法的勘误见本节下方。
3. **资源级列表过滤**——"查出当前用户能看到的所有工单"用 PG 直接 `WHERE org_path @> user_org_path`；MongoDB 需先查路径再 `$in` 查询，多一轮交互。
4. **数据完整性**——外键、唯一约束、CHECK 约束由 DB 保证；MongoDB 依赖应用层。
5. **Casbin Adapter 兼容**——`noho-digital/casbin-pgx-adapter` 兼容 Casbin v3 + pgx v5（详见 §10）。
6. **当前投入已基于 PG**——所有设计文档、Schema、代码骨架均基于 PG，切换成本极高。

### 11.5 MongoDB 的优势及应对

> **2026-11-08 技术勘误**：`ADD COLUMN` 不能概括为零阻塞；PostgreSQL `ALTER TABLE` 默认申请 `ACCESS EXCLUSIVE` 锁，即使常量/非易变默认值加列不重写表，也可能等待并阻塞并发。MongoDB 副本集支持多文档事务；16MB 是 BSON 文档/单 oplog 条目的限制，不是当前通用事务总量限制；默认约一分钟的事务时限可配置。原选型不变，依据改为项目实际约束，而非错误能力比较。来源：[PostgreSQL ALTER TABLE](https://www.postgresql.org/docs/current/sql-altertable.html)、[MongoDB 事务生产注意事项](https://www.mongodb.com/docs/manual/core/transactions-production-consideration/)。


| MongoDB 优势 | 严重程度 | PG 应对方案 |
|-------------|---------|-----------|
| TTL 索引自动过期日志 | 低 | PG 分区表（`pg_partman`）或定时清理 cron |
| 副本集高可用更简单 | 低 | 云托管 PG Cluster 的 VIP 方案对办公后台 QPS 足够 |
| Schema 灵活加字段快 | 低 | PG 部分加列可避免重写，但仍需表锁；须按具体 DDL 与负载安排窗口 |
| 旧系统已有 MongoDB 经验 | 中 | PG 生态成熟，学习曲线平缓 |

### 11.6 PG Cluster 高可用说明

云托管 PG Cluster（2 服务器 + 1 VIP）的工作方式：
- 主节点（Primary）+ 副本节点（Replica），通过流复制同步
- VIP 挂在 Primary 上，客户端连接 VIP
- Primary 故障 → 云服务将 VIP 漂移到 Replica → Replica 提升为 Primary
- 应用层通过 VIP 连接，无需感知切换（`pgxpool` 自动重连）

**应用层注意事项**：
- 连接池配置自动重连（`pgxpool` 已支持）
- failover 期间（秒级）会有短暂连接错误，需 retry 中间件
- 使用 `pgxpool` 而非单连接，确保连接恢复

---

## 12. ReBAC 引擎选型：自研 vs OpenFGA vs SpiceDB

### 12.1 问题背景

当前文档中"自研 ReBAC"的表述不准确。实际实现只是基于 PostgreSQL `ltree` 的组织关系 SQL 查询，不是 ReBAC 引擎。需要明确各阶段的资源级鉴权实现方案。

### 12.2 当前"自研"方案的真实定位

以下是早期**组织树关系SQL**示例，不是通用ReBAC引擎。2026-11-15实际授权已包含三源角色、组织委托、创建人/处理人/CC与数据范围，不能再概括为“一条SQL”。示例使用 **`resource_owners` 泛化表（当时可选稿）**；实际工单直接用自身字段（见 [phase2/02-authz-resource.md](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase2/02-authz-resource.md)）。

```sql
-- 用户 → 所属组织 → ltree 路径遍历 → 是否到达资源所属组织
SELECT EXISTS (
    SELECT 1 FROM user_orgs uo
    JOIN organizations uo_org ON uo.org_id = uo_org.id
    JOIN resource_owners ro ON ro.resource_type = $1 AND ro.resource_id = $2
    JOIN organizations res_org ON ro.org_id = res_org.id
    WHERE uo.user_id = $5
        AND uo_org.path @> res_org.path  -- ltree 祖先判断
) AS has_access;
```

它没有通用关系图模型、任意关系链求值器或策略DSL；同库查询/事务有自身一致性语义，不能写成“没有一致性保证”。当前实现缺口与后继事务守卫分别见[模型复评§3](authorization-model-and-engine-choice.md#3-现有系统的价值与差距)及底座详设。

### 12.3 业界开源 ReBAC 引擎（2026）

关系引擎有可直接评估的开源实现；下表于2026-11-15去掉未经本项目验证的客户规模/成熟度排名：

| 引擎 | 本轮核实的特点 | 证据与边界 |
|------|----------------|------------|
| **SpiceDB** | 关系模型、Caveats、ZedToken与查询新鲜度选项 | [官方一致性](https://authzed.com/docs/spicedb/concepts/consistency)；不以客户规模或“最忠实”定胜负 |
| **OpenFGA** | 关系模型、Conditions、HTTP/gRPC API与SDK | [官方架构](https://github.com/openfga/openfga/blob/main/docs/architecture/architecture.md)；[CNCF当前为孵化项目](https://www.cncf.io/projects/openfga/)，旧“毕业”错误 |

本轮也比较Casbin/Cerbos/OPA/Cedar；不是关系引擎二选一，详见[当前复评](authorization-model-and-engine-choice.md)。

核心模型是 **relationship tuple**：

```
user:alice —editor—→ document:doc1
document:doc1 —parent—→ folder:folder1
folder:folder1 —viewer—→ group:engineering
group:engineering —member—→ user:bob
```

一次 `Check` 请求解析整个关系链：bob 能否 view doc1？→ bob 是 engineering 成员 → engineering 是 folder1 viewer → folder1 是 doc1 parent → ✅ 允许。

### 12.4 方案对比

| 能力 | Phase 1 代码内联 + ltree | OpenFGA/SpiceDB |
|------|----------------------|-----------------|
| 组织树关系遍历 | ✅ ltree SQL | ✅ 原生支持 |
| 虚拟组成员关系 | ❌ 需额外 SQL | ✅ relationship tuple |
| 资源属主判断 | ✅ 代码内联 | ✅ `owner` relation |
| 多跳关系 | 当前专用SQL/代码，未建通用求值器 | 模型可表达多跳，但有求值/深度/规模约束，不承诺无限图 |
| 列表过滤 | SQL谓词与业务条件在分页前组合 | 关系对象查询还需与业务库搜索/排序/计数组合，不是自动SQL替代 |
| 多资源类型扩展 | 领域Resource/共享原语，仍需接入验证 | schema仍需建模、事实供给及查询集成 |
| 一致性保证 | 同库查询/事务；现有撤权及提交窗口仍待补强 | 引擎各有协议；OpenFGA一致性选项不是SpiceDB ZedToken，均不自动跨业务库原子提交 |
| 运维复杂度 | 低（只有 PG） | 中（独立服务部署） |
| 新依赖 | 无 | 独立服务 + 数据存储 |

### 12.5 决策：分阶段演进

> 下列Phase1/2与数量阈值保留原选型史，现行按[模型复评§6](authorization-model-and-engine-choice.md#6-分阶段处理保持既有核心排期)。当前不迁移不等于永久不迁移；规则治理和列表语义反复复制也可触发比较，无需达到特定资源/关系数量。

**Phase 1：代码内联 + ltree SQL（零新依赖）**

不引入 ReBAC 引擎。文档中不再叫"自研 ReBAC"，准确描述为"基于 ltree 的组织关系查询 + 代码内联鉴权"。

适用条件：
- 资源类型少（User、Org、Ticket）
- 关系链浅（用户 → 组织 → 资源，不超过 3 层）
- 策略不需要运行时可配置

**Phase 2：评估引入 OpenFGA 或 SpiceDB（按需）**

引入时机信号：
- 资源类型增多（>5 种），每种手写鉴权代码维护成本上升
- 关系链变深（跨资源嵌套，如 工单 → 项目 → 部门 → 公司）
- 需要策略运行时可配置（管理员在 UI 配置权限规则）
- 微服务化后需要统一 PDP

**选型倾向**：
- **OpenFGA**——CNCF 项目、REST 优先、Go SDK 完善、社区活跃，适合优先评估
- **SpiceDB**——当需要按授权修订点选择查询新鲜度时具体评估，不将“百亿级关系”作为资格门槛；也不据此推断其它引擎无一致性能力

### 12.6 Phase 1 到 Phase 2 的迁移路径

> 下方remote伪代码仅保留接缝意图。实际`GetFilter`返回SQL；迁移仍需改事实同步、列表组合和一致性机制，不承诺调用方完全无感或无沉没成本。

Phase 1 的代码设计为未来迁移预留：

```go
// ⚠ 2026-09-22 虚标审计勘误（曾被 25bda2e 误回退，本轮恢复）：本接口未落码——全仓无 ResourceAuthorizer；实际接缝 = internal/pkg/resource/registry.go 的 Resource(Authorize/GetFilter)+Registry（Phase 2+）
// ~~Phase 1：接口定义~~（示意稿）
type ResourceAuthorizer interface {
    Check(ctx context.Context, userID, resType, resID, action string) (bool, error)
    ListFilter(ctx context.Context, userID, resType, action string) (sql.Filter, error)
}

// Phase 1：本地实现（ltree SQL + 代码内联）
type localAuthorizer struct {
    db *pgxpool.Pool
}

// Phase 2：远程实现（替换接口，调用方无感知）
type remoteAuthorizer struct {
    client openfga.Client  // 或 spicedb.Client
}
```

### 12.7 文档修正

全文将"自研 ReBAC"修正为准确描述：
- `architecture.md`：§4.3 "第二层：资源级 ReBAC（自研关系遍历）"→ "第二层：资源级鉴权（ltree 组织关系查询）"
- `overview.md`：技术选型表"资源级鉴权"描述更新
- `system-comparison.md`：#3 相关描述更新

---

<a id="13-微服务通信协议grpc-内部-rest-外部"></a>

## 13. 微服务通信协议：gRPC 内部 + REST 外部

> **历史方案，已被覆盖**：本节标题和性能比较保留当时方案来源，不表示本项目已采用或仍计划按 Phase 3 引入 gRPC、Kafka、CQRS。2026-09-03 基线改为 HTTP + JSON + AK/SK HMAC；zhuzhao 内部 IAM/工单保持模块化单体，外部 taskrunner/activelist 独立部署。现行边界见 §25/26 与 [工程公约](../standards.md)。


### 13.1 业界共识（2026）

2026 年业界高度收敛到**双协议栈**模式（Netflix、Google、Lyft、Dropbox 共同实践）：

- **North-South**（客户端 → Gateway）：REST/JSON，浏览器原生支持
- **East-West**（服务 ↔ 服务）：gRPC/Protobuf，二进制序列化小 3-10 倍，延迟低 2-5 倍

### 13.2 各阶段通信方案

| 阶段 | 对外 API | 内部通信 | 异步事件 |
|------|---------|---------|---------|
| Phase 1（单体） | REST（Gin） | 进程内接口调用 | 内存 channel |
| Phase 2（IAM 独立） | REST（Gin + gRPC-Gateway） | **gRPC** | Redis Pub/Sub |
| Phase 3（微服务化） | REST（Gateway） | **gRPC** | Kafka |

### 13.3 Phase 2 通信架构

```
客户端
  │ REST/JSON
  ▼
API Gateway（Gin + gRPC-Gateway）
  │
  │ gRPC/Protobuf（内部网络）
  ├──▶ IAM 服务（gRPC server）
  │      GetUser / GetUserRoles / GetUserOrgs / GetUserPermissions
  │
  └──▶ 业务服务（gRPC server）
         业务服务通过 gRPC client 调用 IAM 获取身份信息
```

### 13.4 选 gRPC 的理由

1. **高频 East-West 流量**——每个业务请求可能需要查用户角色/权限，gRPC 持久连接 + Protobuf 比 HTTP/JSON 快 3-5 倍
2. **强类型契约**——`.proto` 文件生成代码，比手写 HTTP client 安全
3. **Go 生态完善**——gRPC 原生支持 Go，interceptor 中间件（认证、日志、熔断）成熟
4. **Gateway 转换**——对外仍用 REST，gRPC-Gateway 从 `.proto` 自动生成 REST 代理

### 13.5 同步 vs 异步

| 通信类型 | 协议 | 场景 |
|---------|------|------|
| 同步查询 | gRPC | 业务服务实时查询 IAM 用户角色/权限 |
| 异步事件 | Redis Pub/Sub → Kafka | IAM 角色变更通知业务服务更新本地缓存 |
| 数据复制 | 事件驱动 CQRS | IAM 发布 `user.role.changed`，业务服务订阅维护本地副本 |

### 13.6 Phase 1 代码预留

> ⚠ 2026-09-22 虚标审计勘误（曾被 25bda2e 误回退，本轮恢复）：`UserQueryService` 接口未落码（全仓零命中）；且本节 gRPC 方向已被 2026-09-03 拍板（HTTP+JSON，gRPC 不引入，standards §2）覆盖——以下为历史设计稿。

```go
// Phase 1：接口定义（未来可替换为 gRPC client）
type UserQueryService interface {
    GetUser(ctx context.Context, userID string) (*User, error)
    GetUserRoles(ctx context.Context, userID string) ([]string, error)
}

// Phase 1：本地实现
type localUserQueryService struct {
    repo repository.UserRepo
}

// Phase 2：远程实现（替换接口，调用方无感知）
type remoteUserQueryService struct {
    client pb.UserServiceClient  // gRPC client
}
```

### 13.7 Phase 2 关键技术问题

| 问题 | 方案 |
|------|------|
| 服务发现 | K8s DNS（K8s 部署）或 Consul（自建部署） |
| 负载均衡 | gRPC client-side `round_robin`，需 L7 层（Envoy/Istio 或 K8s Service） |
| 认证 | mTLS（服务间互信）+ JWT 透传（Gateway → 服务，保留用户身份） |
| 熔断/重试 | gRPC interceptor + exponential backoff + jitter |
| 超时 | gRPC per-call deadline propagation |
| 链路追踪 | OpenTelemetry gRPC interceptor，trace_id 跨服务传播 |

---

## 14. 待讨论事项

> 以下问题已在对话中提及但尚未深入展开，后续可补充。

| 事项 | 状态 | 说明 |
|------|------|------|
| 数据库迁移文件管理 | ✅ 已明确 | `golang-migrate`，`.up.sql` + `.down.sql`，种子数据走迁移 |
| 应用日志 vs 审计日志 | ✅ 已明确 | 应用日志 → 文件（slog + Lumberjack）；审计日志 → DB（**Phase 1 同步写入**；Phase 2+ channel / Phase 3 Redis List） |
| Casbin 策略存储 | ✅ 已明确 | PostgreSQL adapter，当前阶段内存 adapter 过渡 |
| Wire 生成 vs 手动 | ✅ 已明确 | Wire CLI 已安装，`make wire` 自动生成 |
| 部署与代码解耦 | ✅ 已确认 | 一套代码、配置驱动多种部署；业务层不感知拓扑。见 [§18 部署与代码解耦](./design-decisions.md#18-部署与代码解耦一套代码多种部署) |
| 存量 qingtao/aksk 与自研 M2M 签名 | ✅ 已确认 | **仅 Canonical，强制迁移**；不双栈、不保留 `x-auth-*` 验签。见 [phase1/02-auth.md §已决策：存量 qingtao/aksk 迁移策略](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase1/02-auth.md#已决策存量-qingtaoaksk-迁移策略)。**⚖ 2026-10-13 翻案（有限并存）**：迁移窗口内经 utils `aksk/compat` 独立重实现兼容层承接存量调用方（不引原库、专用路由组隔离、迁移完成后整包删除），详见 02-auth 同节翻案追记 |

---

## 15. 工单系统选型：自研 vs 现成产品

### 决策：自研，Phase 2 开始

**否决现成产品的理由**：

| 方案 | 否决理由 |
|------|----------|
| Zammad | Ruby 栈，4GB+ RAM，独立用户体系 |
| FreeScout / GLPI | PHP 栈，另起运行时 |
| go-help-desk | 6 star，无生产验证 |
| escalated-go | 3 star，无审批流能力 |
| easy-workflow | MySQL-only + GORM + 全局状态，与 PG + pgx + Wire 不兼容 |
| ECMDB/EFlow | MongoDB + Kafka，技术栈不匹配，EFlow 未开源 |

**自研的核心优势**：工单本身是一种"资源"，直接纳入框架已设计好的三层鉴权体系。

**分阶段实施**：
- Phase 1：不做工单，核心目标是认证鉴权框架
- Phase 2：基础工单 CRUD + 类型配置 + 三层鉴权 + 进程内事件
- Phase 3：SLA + 通知 + 审批流 + 事件驱动

详见 `modules/ticket.md`。

---

## 16. 事件驱动方案：Outbox + Asynq

> **原分期备忘**：本节记录最初候选路线，不是落地清单。zhuzhao 当前领域事件面是进程内 `HookRegistry`，未因 taskrunner 使用 Asynq 就获得本仓 Outbox/Relay；任务执行、领域事件与审计判定日志是不同链路。现行解释见 [Phase 5 S6](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase5/06-s6-message-notification.md)。


### 决策：分阶段引入，Phase 1 用进程内事件，Phase 2 引入 Outbox + Asynq

**方案选型对比**：

| 方案 | 结论 |
|------|------|
| Kafka | 个人项目过度设计，需独立集群 |
| Redis Streams | 可用但缺少任务管理（重试、死信、优先级） |
| Asynq | 异步任务最佳选择（13K star，开箱即用），但 Pub/Sub 能力弱 |
| **Outbox + Asynq** | **最终方案**：Outbox 保证 DB 写入和事件发布原子性，Asynq 处理异步任务 |

**分阶段**：
- Phase 1：Go 原生 channel + goroutine 进程内事件
- Phase 2：PostgreSQL Outbox 表 + Relay goroutine + Asynq 异步任务队列
- Phase 3：评估 Redis Streams 或 Kafka 做跨服务事件传播

**事件驱动作为独立横切模块设计**，不耦合在工单模块内，因为定时任务、其他服务调用也会触发事件。

---

## 17. 参考项目借鉴清单

审计了三个参考项目（ginfast、ecmdb、go-wind-admin），记录可借鉴的设计：

### ginfast（Gin + GORM + Casbin 多租户脚手架）

| 借鉴项 | 优先级 | 阶段 |
|--------|--------|------|
| 操作日志中间件（异步+脱敏+自动识别模块/类型） | P1 | Phase 1 |
| 审计字段自动注入（GORM Callback → repository 层 AOP） | P1 | Phase 1 |
| DataScope 5 级数据权限（补充"自定义部门"级别） | P2 | Phase 2 |
| 全栈代码生成（表结构→CRUD+前端+菜单注册） | P3 | Phase 3 |

### go-wind-admin（Kratos + Ent + Wire + Asynq）

| 借鉴项 | 优先级 | 阶段 |
|--------|--------|------|
| 事件总线 Manager（命名总线+异步安全 context） | P2 | Phase 2 |
| 授权引擎接口抽象（Casbin/OPA/Zanzibar 可切换） | P2 | Phase 2 |
| Wire 分层 ProviderSet（data/service/server 各自独立） | P1 | Phase 1 |
| 脚本引擎 Hook（Lua/JS 动态扩展业务逻辑） | P3 | Phase 3 |

### ecmdb（Gin + MongoDB + Wire + Kafka）

| 借鉴项 | 优先级 | 阶段 |
|--------|--------|------|
| 模型驱动设计（Model→Attribute→Resource） | 已采用 | 工单类型设计已借鉴 |
| 插件化资源动作绑定 | 已采用 | TicketHooks 机制已借鉴 |
| Wire 模块化 Provider Set | 已采用 | 已实践 |

---

## 18. 部署与代码解耦：一套代码多种部署

### 决策：同一套业务代码，部署拓扑由配置与编排决定，不因换部署方式而改 Handler/Service 逻辑

**目标**：开发环境（单 PG + 单 Redis + 1 App）、生产环境（PG Cluster/VIP、Redis Sentinel、Nginx 后多 App 副本）共用 **同一二进制、同一业务代码**；差异落在 **配置文件、环境变量、进程副本数、可选横切组件开关**。

### 分层原则

| 层 | 职责 | 是否随部署变 |
|----|------|-------------|
| **配置**（`config.yaml` / env） | DSN、Redis 地址、副本相关开关（Watcher、审计模式等） | ✅ 仅改配置 |
| **装配**（`internal/app`、Wire） | 连接池、Redis 客户端（含 Sentinel failover 客户端）、Casbin Enforcer、可选 Watcher | ✅ 按配置选实现，**不改** Domain API |
| **Domain / Service / Handler** | 业务规则、鉴权语义、CRUD | ❌ **不**写 `if 单实例` / `if 集群` |
| **编排**（Compose / Nginx / K8s） | 副本数、健康检查、LB | ✅ 运维层，与代码仓库分离 |

### 典型部署差异 → 改什么

| 部署变化 | 业务代码 | 通常只改 |
|----------|----------|----------|
| PG 单节点 → Cluster + VIP | 不变 | `database.url` 指向 VIP |
| Redis 单实例 → Sentinel | 不变 | `redis` 配置或启用 failover 客户端（装配层） |
| App 1 副本 → N 副本 | 不变 | 编排副本数 + LB；**启用** Casbin Watcher 等（Phase 3） |
| 审计 sync → Redis List L2 | 不变 | 配置选写入模式（Phase 3a） |

### 已按「共享外部状态」设计的能力（多 App 友好）

以下依赖 **PostgreSQL / Redis**，不依赖「请求必须打到同一进程」：

- RT 存储与 `GetDel` 轮换、AT 黑名单、`user:disabled`、LoginLocker Lua
- 鉴权读 `user_roles` + Casbin（策略持久化在 `casbin_rule`）
- Phase 1 审计同步写 DB

### Phase 分期的含义（不是「只能一种部署」）

| 阶段 | 代码心智 | 含义 |
|------|----------|------|
| Phase 1–2 | 默认 **单 App 副本** 验收 | **先不实现** Watcher、分布式锁、perm 缓存等；不是禁止 PG/Redis HA |
| Phase 3 | 打开多副本横切能力 | Watcher、跨实例失效、审计 L2、HA 编排；仍 **同一套代码** |

> **多 App 注意**：Phase 1 未启用 Casbin Watcher 时，各副本内存策略在 `ReloadPolicy` 后可能短暂不一致；生产多副本应在 Phase 3 启用 Watcher，或 Phase 1 仅单副本运行。

### 反模式（避免）

- 在 Service/Handler 里根据部署形态分支业务逻辑
- 「单实例用内存、多实例用 Redis」两套逻辑散落各处（Phase 1 故意 **不用** perm 缓存，即为此）
- 为 Cluster/Sentinel 单独维护另一套代码分支

### 实现约束（编码时）

1. PG/Redis 地址、超时、池大小 **只来自配置**，禁止硬编码主机名。
2. 可选组件（Watcher、审计 async、Sentinel client）在 **`internal/app` / Wire** 按配置注入，Domain 只依赖接口。
3. 横切能力 **可关闭** 的默认路径须能在单实例下完整跑通 Phase 1 验收。

---

## 19. RBAC 继承与级联（业界参考）

> **阶段状态校准**：下文“Phase 1 不实现”是最初范围；BFS 三源角色合并、`org_roles` 与 scope 后续已交付，并非仍待 Phase 2b。级联语义以链接专文和当前组织/鉴权模块为准。


> **Phase 1 不实现**——本节与专文均为**设计备忘**，避免 Phase 1 误做 BFS / org_roles / 数据 scope。

复杂场景（父部门角色是否继承、删组织是否踢人、删角色是否级联删用户）在 AD、Keycloak、AWS IAM、若依等产品中**结论并不相同**，但成熟方案共同点是：

1. **功能权限**、**组织赋角**、**数据范围** 三维分离；
2. 组织树向下扩的是 **数据可见**，不是默认扩 **API 角色**；
3. 删角色/删部门多为 **拒绝式**（先解绑），少做「静默级联删用户」。

本项目 Phase 1–2b 的取舍、级联矩阵与 12 条验收用例已单独成文，避免在 phase 文档里重复展开：

→ **[rbac-inheritance-and-cascade.md](./rbac-inheritance-and-cascade.md)**（SSOT，**Phase 2b+ 再实现**）

**相关文档**：[architecture.md §11](./architecture.md#11-部署架构)、[phase1/10-concurrency.md](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase1/10-concurrency.md)、[proposal/deployment-evolution.md](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/proposal/deployment-evolution.md)、[roadmap.md](../roadmap.md)。

## 20. 职责分离（SoD）延后决策

> **日期**：2026-08-31 落档 ｜ **来源**：[phase2/11-authz-architecture-review §4](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase2/11-authz-architecture-review.md)（结论在该评审中已给出，本次补正式落档）
>
> **编号说明**：该评审原建议编号 P2-D7，后被 [phase2/00 §10 变更记录](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase2/00-implementation-plan.md) 的「P2-D7 = Phase 2b 三轨拆分」复用——本条改挂本节编号，避免歧义。

**决策**：现在不建模 SoD（职责分离），落「延后 + 届时优先动态 SoD」记录：

- NIST RBAC 分 flat / hierarchical / constrained（含 SoD 静态/动态互斥）。当前实现为 flat RBAC（角色→接口），无互斥约束。
- 审批流属 Phase 3（[10-ticket-business §4](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase3/10-ticket-business.md)，BranchedStateEngine）。届时真实需求形态是**动态 SoD**（「不能审批自己发起的申请」——工作流规则），而非静态角色互斥（「不能同时持有审批人与申请人角色」——过粗且难配置）。
- 现在建互斥表属过度设计；schema 无需预留。
- 设计期注意：审批流的节点审批人解析已按 [`Assignee {rule, values}` 策略模型](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase3/10-ticket-business.md) 设计（2026-08-31，eflow 对标），动态 SoD（如"审批人 ≠ 发起人"）在该模型上以运行时规则表达。

**关联**：[10-ticket-business §4](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase3/10-ticket-business.md)（BranchedStateEngine）、[11-authz-architecture-review §4](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase2/11-authz-architecture-review.md)

## 21. 软删组织与遗留工单的委托语义

**背景**（2026-09-02 外评实证）：工单委托可见性三处 SQL——`delegatedVisibilitySQL`（列表，ticket/resource.go）、`IsOrgAdminOrOwner` / `IsAncestorOwner`（单条 + L3 canOperate，org_delegation.go）——对 `organizations` 均无 `deleted_at IS NULL` 过滤，且组织删除守卫（org_repo.Delete / DeleteVgWithOwnerCleanup）只查 children/members，**不查工单、不查 `owner_user_ids`**。组合效果：软删组织的历史工单对该组织原 owner / admin·owner / 祖先 owner 保留**读 + 写**（委托是挂在活组织上的管理授权，组织删除后本应消亡）。

**触发面（实测收敛，比表象窄）**：
- 普通 `Delete` 路径**常规不可达**——`owner_user_ids` 双轨强同步（SetOwners 建 owner 成员行、RemoveMember/SetUserOrgs/删用户均 `array_remove`），带 owner 的组织必然带成员行被守卫拦住，逐个移除即同步清空数组；
- vg 删除路径（`DeleteVgWithOwnerCleanup`）**系统性产生**——它清 owner 成员行以过守卫，但保留 `owner_user_ids` 数组，删除后 ghost 委托即成形。
- 三处 SQL 行为一致（列表/单条/操作无错位），残留者仅为删除前的原责任人群，无越权扩大。

**决策**（两步划界，2026-09-02 拍板）：
1. **活工单 → 禁删守卫**（待实施，BK-20，见 00 §9）：`Delete` / `DeleteVgWithOwnerCleanup` 加 `status <> 'closed'` 工单计数，非零即 409（新错误码，语义「先结单或转派」）。与既有 children/members 门槛同构，与 BK-18「类型有单禁删」先例一致；子组织禁删已保证计数范围=自体。
2. **已结工单 → 委托残留 = 档案连续性，不修**：三处 SQL 不加 `deleted_at` 过滤。已结工单可操作余量极小（update 被 `ErrTicketAlreadyClosed` 拒），残留属档案连续而非危害；创建人/处理人腿与活祖先实体锚点腿不受影响，工单不会变黑洞。**显式断开杠杆**：删除前 `SetOwners` 清空（支持空列表，立即生效）。

**翻案条件**：出现「删组织必须收回遗留工单管辖」的真实运维诉求；或证明 `owner_user_ids` 双轨不变量有洞（普通 Delete 路径也能带 owner 软删）；或合规要求「删除即权限终止」。届时修法 = 三处 SQL 各加一行 `AND o.deleted_at IS NULL`（vg 路径的 ghost 随之消亡），无需动守卫。

**关联**：[09-ticket §5.2](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase2/09-ticket.md)（策略 B 可见性）、[04-org-delegation §4.2](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase2/04-org-delegation.md)（D7/D8）、00 §9 BK-20（禁删守卫待实施）、[phase2/11-authz-architecture-review](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase2/11-authz-architecture-review.md)（Q5 不变量——本决策不涉缓存，与「每请求实时判定」兼容）

## 22. Phase 3 执行结构修订（2026-09-02 所有者拍板）

**背景**：Phase 3 排期规划稿（[phase3/13](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase3/13-implementation-plan.md)）评审对话中，所有者对执行结构做出六项拍板，修订 2026-08-31 的部分决议。逐项：

1. **「W2 硬前置 W1」修订为「M2 硬依赖 = Asynq 底座」**：单实例起步时 multi-instance/Watcher 无验收手段（MI1–5 需 2 实例环境）；防重不依赖多实例里程碑——asynq Redis 集中调度天然防任务重跑，`sla:scan` 配 Unique、L1 消费配 advisory lock（[02-multi-instance](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase3/02-multi-instance.md) 既有约定，W2 写码时遵守）。M1（observability/multi-instance/audit-l2）整体降 🚦「部署形态升级为多实例时启动」；**翻案条件**：启动时即确定多实例部署 → 恢复原前置。风险对冲：M2 交付后起多实例前，按 02 号文档复核消费代码（约定已在档，成本低）。
2. **HR 同步从「2b-ext 按需」升为主链正式任务**：组织架构来自公司接口定时更新为已确认的真实运行方式。本次实施「预留接口版」：`HRFetcher` 接口 + sync 引擎 + 本地 mock adapter，公司内网 adapter 后续实现接口即接入（零改引擎）。启动设计须拍板：离职在途工单处置、部门撤销 × tickets.org_path 级联（[hr-directory-sync §3.2/§4.3](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/proposal/hr-directory-sync.md) 待设计块）+ **跨部门权限分配规则**（新加，见第 4 条）。
3. **activelist 集成拆两半**：zhuzhao 定位 = 工单系统单向上游——**本次 Phase 3 执行「审批通过 → L1 事件 → Asynq 任务 → ActivelistWriter 接口」管道**（数据契约进 7-0 拍板）；E13 反代 / G1 Mongo→PG / G3 多源 ingress 作为架构蓝图保留（ADR-003），🚦 由 activelist 独立项目成型触发。**activelist 使用独立数据库**（与工单库故障隔离）拍板认可。审批通过事件 = 写入触发点。
4. **跨部门签发模型拍板：建单不选部门、只指派给人**（assigned_to 可为外部门成员）。可见性/读写由属主豁免（`created_by OR assigned_to`）覆盖，与部门无关；跨部门处理人的 API 能力（update/推进/评论）由 viewer 等角色的 AssignMenus 运营配置补齐（L1 授权 + L2 属主边界，零开发）。**转派部门端点不做**（签发在创建时由指派完成）。衍生拍板项进 7-0：通知/SLA 的「跟人（处理人所属组织 owner）vs 跟单（工单归属组织）」语义、账号初始化依赖 HR 同步全量覆盖。
5. **7c 完整工单引擎照做（硬交付维持）**：Phase 3 原设想 = 完整工单能力，含完整引擎，参考 easy-workflow（[10 §4.8](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase3/10-ticket-business.md) 复核结论）。
6. **工单引擎须可替换（新增约束）**：以 `WorkflowEngine` 接口抽象引擎（Start/Advance/CanAct/OnEvent 类契约），service 构造注入 + 配置选择实现（先例：ResourceAuthorizer 接缝）；**实例状态存储分通用层（状态/当前节点/参与者，通用表字段）与引擎私有层（JSONB）**——接口可换而存量实例可结转或按旧引擎跑完，杜绝「接口换了数据迁不动」。接口契约与分层细节 7-0 拍板后落 10 号 §4。

## 23. Phase 3 重定位：工单自研暂缓（内部引擎优先，自研兜底），通用能力 + 内网迁移主线（2026-09-02 所有者拍板）

**背景**：继 §22 排期讨论后，所有者明确战略方向——项目将**迁移到公司内部**，届时**对接公司内部的工单平台/工单引擎**；自研工单业务能力（SLA/通知/审批引擎/分派/报表）不再实施。§22.5「7c 完整引擎照做」**被本决策推翻**（§22 其余各项效力不受影响，除本文明确修订者）。

**决策**：
1. **工单模块 Phase 2 现状封版**：已交付能力（CRUD/状态机/三层鉴权/类型字段模板管理）冻结，仅保留数据安全类修复（如 BK-20 守卫）；7a–7e、BranchedStateEngine、B3 推进端点、12-frontend 施工全部**暂缓自研**。10 号（工单业务设计）/ 12-frontend 保留作**对接参考与历史设计**，不再驱动开发。
2. **Phase 3 主线 = 通用能力 + 迁移准备**：① Asynq 事件基建（首任务 = 审计归档 B11②，非工单闭环独立验收）；② activelist 独立实现（独立库 + 独立数据库已拍板；**外部事件接入契约由 activelist 侧定义**——取代 §22.3 的 ActivelistWriter 方向，工单不再作为首数据源）；③ HR 同步预留接口版（内网迁移前置，组织/人员来自公司接口）；④ 内网部署准备（security/ops 中与生产相关项随迁移形态重估）。
3. **内部工单平台对接 = 迁移后集成项（🚦）**：对接形态（zhuzhao 作为 IAM/鉴权提供方？数据同步？单点跳转？）待迁移时依公司平台契约拍板；届时 Phase 2 工单资产的处置（保留兜底 / 适配为对接层 / 逐步下线）一并拍板。
4. **zhuzhao 价值重定位**：IAM 内核 + 通用能力底座（事件/审计/组织/HR 同步）+ activelist；工单从「自研产品线」转为「公司平台的对接方」。

**翻案条件**：公司内部平台无法承接工单诉求（功能/流程/集成成本），或迁移计划取消 → 恢复 §22.5 自研路线（10 号设计 SSOT 完整保留，随时可重启）。

**§23 补充拍板（2026-09-02）：任务平台扩展 M-E**：M-E 从「Asynq 底座 + 审计归档」扩展为**任务平台**——① Asynq 基建；② 预置任务（审计归档 B11② 等，Go 编译内置 handler）；③ **自定义脚本任务**（用户经平台配置 Python/Shell：任务配置表 job_configs + `os/exec` 执行器 + 执行记录表 job_runs + 管理 CRUD/启停/手动触发/历史端点）。**安全边界（拍板）**：自定义脚本仅全局管理员可配（L1 收敛）、超时强杀进程组、执行留痕、脚本与凭据分离；容器/专用用户隔离为可选进阶。**参照**：执行器模式照 ginfast scheduler（已核验：执行记录/重试/BlockingPolicy/管理端点真实可用）、管理面范式对齐 xxl-job GLUE、运维视角先用 asynqmon。**运行时依赖**：部署镜像需带 python/shell 解释器——记入 M-Mig 内网迁移准备清单。

<a id="24-公司-sso-对接oauth20-授权码模式预留接口版2026-09-02-所有者拍板"></a>

## 24. 公司 SSO 对接：授权码方向与企业权限治理修订

**历史方向（2026-09-02所有者拍板）**：授权码登录、映射身份后签本地JWT/RT、JIT默认关闭、保留受控本地恢复通道；曾以SSOProvider及两个回调端点描述预留。2026-10-12密码恢复CLI已实现，但SSOProvider、企业登录与账号来源密码政策尚未实现，不能混为一项交付。

**2026-11-12现行修订**：SSO本身解决认证，企业指南同时要求权限治理。保留三层本地判定，不保留“角色分配全量由本地自由管理/鉴权零改动”的承诺；企业管辖的角色和绑定由中央批准，本地保存受限执行投影，非受管业务范围和状态约束仍由本地负责。

公共认证端口与公司协议/字段adapter分离。回调须覆盖state、精确redirect、重放、PKCE及按协议的token/profile验证；OIDC额外有issuer/audience/签名/nonce等要求。具体协议能力与身份键需真实核验，不能承诺端点填config就一定可用。身份映射不依赖可变邮箱/工号自动并号；SSO成功也需本地账号/授权状态可用。

企业模式的本地账密、应急账号、SLO/停用与本地会话吊销由明确政策管理；公司故障不能自动退回全员本地密码或永久旧授权。正式支持的独立模式和mock仍保留完整本地管理入口，企业模式与独立模式分开验证。

现行合同、来源矩阵、撤权和E01-UAA-C/P/R排期见[UAA接入](uaa-governance-integration.md)；原“改一个adapter文件/换config就无返工”是未验证的目标，不是兼容保证。恢复CLI的当前使用仍见[runbook](../ops/runbook.md)。

## 25. 权限架构定版：PDP/PEP 分工、统一网关边界与平台策略库（2026-09-03 讨论定稿）

**背景**：§23 重定位后主链为 M-E（taskrunner，独立仓库+独立部署）+ M-A（activelist，用户侧零权限薄层——服务间 AK/SK 验签，§9 基线）；zhuzhao 定位为**统一对外网关**（§13 M-E 拍板已含「zhuzhao 作网关：鉴权/编排/业务审计」）。本节定版权限侧结论，作为 M-E/M-A 权限前置的 SSOT。

### 25.1 PDP/PEP 分工（NIST 框架）

- **PDP（策略决策）**：回答主体能否对对象执行动作；可以进程内，也可以集中引擎。当前身份/授权投影集中在zhuzhao，领域策略由资源模块负责，企业受管写主仍以UAA合同为准。旧activelist数据组全可见是历史接入范围，不覆盖后来R06敏感数据目标。
- **PEP（执行决定）**：当前API入口有CasbinAuth，对象操作/列表查询仍须由资源所属模块落实检查和过滤。靠近数据执行不等于决策逻辑无法集中，也不排除网关调用对象级PDP；本项目当前不把全部领域判定塞入网关。旧“逻辑上不可能/没有任何系统”缺乏依据，退役；参考[Backstage资源条件下推](https://backstage.io/docs/permissions/plugin-authors/04-authorizing-access-to-paginated-data/)及[当前模型复评](authorization-model-and-engine-choice.md)。
- **落地分工**：身份集中（外部服务不建 users/roles 表）＋ 行级归属主 + 网关用集中身份库管 API 级。「每个服务一套角色库」是把行级策略误当全套。

### 25.2 统一网关边界（zhuzhao）

网关吃下：**认证（JWT）+ 路由级授权（Casbin policy，path+method）+ 审计（请求级，proxy 路由跳 body——ADR-003 G4）+ API 级限流（待补）**。行级权限不进网关（25.1）；网关对行级的正确姿势 = **身份断言透传**。

**身份断言契约**（M-A 前置；M-E 经「回调 zhuzhao 内网端点」不经断言链）。**2026-09-03 基线修订（覆盖下述 A/B 之争）**：服务间通信统一 **AK/SK HMAC 签名**后，身份断言 = **明文 `X-Operator` 头 + 纳入签名覆盖**——明文断言不可伪造，方案 A（AT 验签）无消费方、降为触发条件驱动（服务可达面扩大 / 服务自行行级判定 / 合规要求）；基线 SSOT = phase3/16 号 §9。原始两方案保留作背景：
- **方案 A（推荐）：AT 原样透传 + 属主服务共享公钥验签**——无伪造面，属主不依赖网关实现细节；
- 方案 B：明文断言头（X-User-ID 等）+ 网络隔离防直连——有伪造面，仅限完全内网隔离场景。

**M-SSO 定位变化**：纯网关模型下 activelist 经网关访问，M-SSO（§24）降级为「非网关路径的独立 UI」场景可选项，按需再全量开工。

### 25.3 平台策略库（声明式接入，设计详见 authz.md §3.1）

- **形态**：三个内置 Resource 实现（`org-member`/`owner-only`/`role-gated`）+ `Builtin(code, policy)` 一行注册；schema 约定（org_id/created_by 列）。
- **策略逻辑与策略数据分离**：**事实进 DB**（谁绑什么角色/权限——已在做：casbin_rule/menu_apis/user_orgs），**语义进代码**（模块用哪个行级策略——与模块代码同生命周期，进 DB 只制造漂移面且无「不发版换策略」的变更场景）。K8s 内置 ClusterRole / AWS managed policy 同款取舍。
- ~~消费方：M-E 的 zhuzhao 侧任务提交/回调端点（org-member）~~ **已清零（2026-09-04 校准）**：E-④ 落地为 L1 权限码（task:submit/read/manage）、E-② 为 AK/SK 验签、E-⑤ 为参数级过滤（数据在 taskrunner 独立库）——均不适用 L2 谓词。**内置策略适用前提：资源表在 zhuzhao 库（带 org_id/created_by 列）；跨库资源的过滤走参数级组装（E-⑤ 模式，属手写路）**。策略库降为触发驱动（25.5）。
- **归属 zhuzhao 本仓，不进共享 utils**（2026-09-03 补充拍板）：消费者分析锁死——taskrunner 不做业务判定（通用调度）、activelist 零权限（网关 L1 挡住+数据全可见），**唯一消费者是 zhuzhao 自身**；且策略谓词绑定 zhuzhao 库 schema（user_orgs）——抽进共享 utils 等于让独立服务拿到「查 zhuzhao 库」的构件，违反 25.1 属主原则。共享 utils 抽取边界就此明确：**只抽无数据依赖的纯工具**（jsonutil/logger/response 类）。独立服务将来需要组员判定 → 走身份断言（25.2），不共享策略库。
- **工单策略与策略库双路并存、永不合流**（2026-09-03 补充）：工单三轴+委托轴是工单特有语义，保持手写 Resource（`internal/service/ticket/`，冻结期原地封存，§23.1）；builtin 只服务普通模块。**策略的家=数据属主的家**：工单属主现为 zhuzhao 故在 zhuzhao；§23 主路径对接内部平台后行级判定随数据转移（zhuzhao 侧 645 行转对接参考资产）；翻案重启（§23 翻案条件命中）则解冻原位继续——Registry 双路设计即为此预留。内部平台行级表达力 vs zhuzhao 三轴的评估列入 M-Mig（13 号 §1）。

### 25.4 ReBAC/PBAC 不演进（触发器见 11-authz §5）

**2026-09-03原结论保留标题供历史引用；2026-11-15后继改为“首版不迁移，按真实成本重评”**。当前PG/领域策略具备查询组合和维护成本优势，但集中授权关系可与独立业务库共存，不存在正面架构冲突。PBAC是策略表达/管理方式，可与角色和关系共用。规则治理、重复语义、跨对象关系、统一可见查询均可触发比较，不只接受旧触发表的成链/CEL信号。候选包括Casbin现有能力、Cerbos/OPA/Cedar与OpenFGA/SpiceDB，现有SQL接缝不能抹掉迁移成本。完整依据及有界评估见[模型复评§4–6](authorization-model-and-engine-choice.md#4-成熟工具如何选)，当前未批准引擎迁移。

### 25.5 前置功能清单（2026-09-04 校准：批次 A 降级触发驱动）

| 批次 | 项 | 量级 | 挂靠 |
|---|---|---|---|
| ~~A（M-E 前置）~~ → **触发驱动** | 平台策略库：三策略实现 + Builtin 注册 + schema 约定 fail-fast + 正负向测试（AST 护栏泛化可选）。**降级（2026-09-04）**：预设消费方随 M-E 实际落地清零——E-④ 走 L1 权限码（代理端点无行级）、E-② 走 AK/SK 验签（非用户请求）、E-⑤ 走参数级过滤（数据在 taskrunner 独立库，org-member 的 L2 谓词形态不适用——策略库前提「资源表在 zhuzhao 库」被「独立仓库+独立库」拍板推翻）。**触发条件 = zhuzhao 自有新资源（表在本库）需要 L2 行级过滤时实施** | 2–3 天（触发时） | authz.md §3.1（含前提注记） |
| B（M-A 前置） | ✅ **已实施（2026-09-09，2b29b6e 收尾；余=compose 部署批+联调）**——网关化：反代核心（前缀→上游注册表/ReverseProxy/错误映射）+ 身份断言（**明文 X-Operator 入 AK/SK 签名覆盖**，25.2 基线修订；~~方案 A AT 验签~~ 降触发条件）+ **Restrict 资源开关**（upstream.disabled→503+10008）+ API 级限流 + activelist API 入 menu_apis（000024）+ BK-22 路由↔menu_apis 启动期对账（000025 随行）+ proxy 审计跳 body（ADR-003 已设计） | ~~~1 周~~ 完成 | E13 泛化（ADR-003 蓝图保留；16 号 §4 细排） |
| C（随手） | 密码复杂度（网关化后=门户责任）+ 本节落档 | 半天 | IW2 auth-enhance |

**不做**：PDP 回调接口、策略配置进 DB/管理面（无消费方）、跨库判定、提前多实例（随 M1 触发条件）。


---

## 26. IAM 演进路径、注册原则与支撑边界（2026-09-08 评估；三步走与四墙为助手建议，待所有者确认）

> 背景：Phase 3 新增 taskrunner/activelist 两个独立部署模块后，所有者提问「IAM 是否独立成模块、对其他模块开放注册接口」「现设计能支撑微服务演进到什么阶段」。终态参照 = 16 号目标架构注记（zhuzhao → API 网关 + IAM，能力属主服务下沉）；本节补「何时动部署、注册协议形态、支撑极限」三个缺口。

### 26.1 部署形态：不拆独立 IAM 服务，三步走

- **2026-11-15修正**：Q5约束当前授权新鲜度和缓存评审，不推出“身份关系与判定永远同进程”。远程PDP可选，但须承担时延、不可用、事实同步及撤权/提交一致性；进程内策略库也可独立治理。当前无独立IAM/PDP部署的首版需求，按[模型复评](authorization-model-and-engine-choice.md)逐步验证。
- **历史三步走（当时建议，原迁工单/改名窗口已非当前实施承诺）**：
  ① **现在**：单体内画清 IAM 平面边界（身份平面 users/roles/orgs/rbac/resource registry vs 资源平面），包结构可辨识即可，doc/包注释级 ~半天；
  ② **M-SSO/M-HR 启动时**：认证平面独立（token 签发/验签 + JWKS 公钥分发）——§24 红线「SSO 只换认证不动鉴权」天然支持此切分；HR 同步使身份库成为同步枢纽，身份写路径收口到统一入口（为抽取做的最重要预整理）；
  ③ **M-Mig 窗口**：进内网 + 工单迁走 + 仓库改名（已定版合并执行）时，部署级拆分一次到位——届时 zhuzhao ≈ 网关+IAM+HR，「拆 IAM」≈改名换部署形态，手术最廉。
- **不引 Keycloak/Ory 替换自研**：角色全链（AssignMenus/BFS 三源/org_roles/ticket_scope）与 L2 深耦合，换 = 重写 + 迁移；M-SSO 已选「适配公司 SSO + 自有 JWT」中间路线。重评触发 = M-SSO 范围膨胀出 MFA/设备管理硬需求（IW2 auth-enhance 在册）。

### 26.2 注册原则：声明式，不做运行时自注册

- **声明式注册**：服务以 seed 迁移/manifest 申报「API 清单 + 权限码」进 menu_apis，管理员在菜单管理 UI 确认绑定生效——注册走 review 管线（版本化/可回滚/评审可见）。业界同构：K8s RBAC / AWS IAM / 网关路由全为声明式配置。
- **运行时自注册不做**：注册权 = 权限模型写入口 = 治理洞（被攻陷服务可给自己加路由；UDDI 教训）。gin-vue-admin 等运行时编辑 API 绑定的形态为反面参照。
- **menu_apis 刻意无运行时 CRUD**（与 menus/roles 的运行时 CRUD 不对称，设计内）：API 路由是代码产物，绑定必须与代码同版本发布；运行时可改 = 任意码可接任意路由 = 混权面。
- **多服务时代的注册表增量**：menu_apis 加 `owner_service` 元数据列（taskrunner 契约已预留概念）+ 定期对账；触发 = 第 3 个申报服务的出现。
- **落地节奏（2026-09-08 补充，RuoYi-Go 双项目核验后细化）**：近期 Form A=集中申报——批次 B 的 activelist 路由走 menu_apis 迁移申报 + **BK-22 启动期对账**（gin 自注册路由清单 vs menu_apis 双向 fail-fast：多路由无码=裸奔、有码无路由=死策略）；Form B=上报式（AK/SK manifest 上报 → draft → 管理员确认生效，BK-22 逻辑转上报报文校验器），第 3 个申报服务出现时建。读取侧两形态零差别（menu_apis/casbin_rule DB 一份、enforcer 统一加载）。

### 26.3 L2/L3 谓词归属与身份供给（两态接口的结构必然性）

- **两态接口**：当前单对象用`Resource.Authorize`，列表用`GetFilter` SQL谓词，保证权限与业务条件在分页/计数前组合。外置引擎可返回条件计划或可见对象集合，但仍须设计与数据源的组合、分页及总数；不预断它们必然无法扩展。当前SQL接缝不等于通用引擎可无感替换。
- **固定策略 = Builtin/领域Resource**：当前语义随代码发布合适；DSL/YAML的收益也可能是审查、解释和跨模块复用，不限于运行时可配。Casbin/Cerbos/OPA/Cedar的表达与SQL下推范围各异，必须验证现有ltree/关联查询；不再用“表达不了/没有编译检查”一概否决，详见[模型复评§4](authorization-model-and-engine-choice.md#4-成熟工具如何选)。
- **谓词不下沉 IAM 三理由**：①依赖方向——谓词读业务数据，IAM 写业务策略 = 平台依赖业务倒置；②策略的家=数据的家（§25.3）——表迁走策略随行，模块为干净抽取单元；③领域知识局部性——集中则 IAM 反向 import 全部业务。
- **模块不接用户数据**：身份经两条路到达判定——ctx 透传（userID + `RolesFromContext`）+ 窄接口注入（`ScopeResolver`/`OrgDelegationChecker`/Membership 闭包，Wire 装配）；全仓唯身份域模块读 users/roles/orgs 表。业界同构：Spring Security/Pundit 均注入 Principal + 窄查询。

### 26.4 支撑边界：四墙与触发信号（星型 + 单信任域 + ~10 服务内无缝接断层）

| 墙 | 触发信号 | 预制解法（渐进） |
|---|---|---|
| 服务间网状互调 | 出现第一条非星型服务间调用 | per-key 权限集（GitHub PAT 蓝本）→ IAM 签短时服务 token → mesh mTLS |
| 跨服务统一可见性 | 一列表页聚合多属主数据按同一套可见性过滤；再升跨资源关系链 | 编排层逐服务取回合并 → 触发表「跨资源关系链」（#1）或「微服务拆分后的统一 PDP/语义漂移」（#5）命中 → ReBAC 评估（ResourceAuthorizer 接缝） |
| 属主服务远程查身份关系 | E-⑤ 参数级组装撑不住行级需求 | IAM 只读关系查询 API（§25.5 现刻意不做，防过早开口） |
| 多租户 | 多客户需求 | roadmap 预留 tenant_id + Casbin 模型（三层加 tenant 轴，模型级升级） |

> 引用注记（2026-09-09）：11-authz §5 触发表源表无编号列，本文 #N 均为行序引用；本墙信号横跨 #1（跨资源关系链）与 #5（统一 PDP/语义漂移）两条——原仅标 #5 系引用不完整，已补 #1 并改为名称引用。若后续对触发表增删行，须同步核对 §26.3（#3）与本表引用。

**2026-11-15结论修正**：当前模块化单体/少量独立执行服务可继续使用现有边界，但服务数量不能证明“终态”或未来无返工。四墙是历史风险提示；规则重复、关系与查询成本、真实组织治理需求和可运维性决定何时重评。阶段以现行Phase6计划及[模型复评§6](authorization-model-and-engine-choice.md#6-分阶段处理保持既有核心排期)为准。

### 26.5 配套登记（2026-09-08）

- 权限码命名公约（resource:verb，资源:动词；原文「verb-on-resource」顺序笔误，2026-09-09 勘误——现行约定以种子数据与 standards §7 为准）+ menu_apis 声明式申报原则 → standards §7 第 7 条；
- BK-21 实施蓝本注记（Ruby Pundit `Policy::Scope` 结构惯例）→ phase2/00 §9；
- AK/SK 外部凭据 per-key 权限集设计输入（GitHub fine-grained PAT 蓝本）→ 09 号 §3.2；
- PG RLS 兜底预案（BK-21 后仍现漏调事故再评估，业界蓝本 Supabase；代价 = 谓词进 SQL 双维护）→ 11-authz §9.3 附注；
- 权限覆盖矩阵审计（提议待拍板）→ review/11 §8 B13。
- 路由↔menu_apis 一致性对账 = **BK-22**（随批次 B）＋ 在线用户管理面（触发驱动随手项；触发条件 = 强制下线/会话审计诉求或 M-UAA 多端会话管理）→ review/11 §8 B14/随手项。
- RuoYi-Go 双项目借鉴核验（Kun-GitHub / lostvip-com，2026-09-08，代码级）：两项目 L2 数据权限一为 fail-open 半成品、一为纯 UI 摆设——反向印证 L2 服务端强制 + fail-closed 路线；data_scope 仅借「自定义部门集」需求形态（实现走锚点授予表，勿抄角色派——与 BK-14 冲突）。

### 26.6 任务回调与外部集成口径（2026-09-22 所有者拍板，Phase 4 十七/十八批）

**一句话**：内部仅服务端定址 push（W0 拒用户级 callback_url）；外部集成 poll-first（读 API+PAT）；登记式 code webhook 与 egress 按触发；不实现 push+pull 双执行引擎。

- **内部执行单路径**：taskrunner 完成后 POST 服务端配置的固定回调（zhuzhao self_base_url+/internal/jobs/callback，action 分发）；两仓四口（zhuzhao Submit / taskrunner POST tasks·POST jobs·PATCH jobs）不再接受 callback_url，传非空即 400（fail-fast——忽略会让调用方以为地址生效）；jobs 列保留、运行时读侧覆盖为配置地址。与 K8s Job/Airflow 同构：编排器与执行器同信任域，不靠提交参数 URL 收尾。
- **外部五档决策树**（00 号雷达 ⓪–④）：⓪内部新服务=配置 action→base URL 映射（非 code）；①拉模式首选（PAT+GET task/runs——读 API 即消费方式，零新增出站）；②code 预注册（必须实时+URL 可登记才做，payload=通知型 task_id/status/run_id、业务细节走 GET，webhook 不当 RPC）；③egress proxy 沙箱（Smokescreen 形态）；④网络层出站控制。
- **与 §16 号 E 线关系**：「执行结果只经查询接口获取，不对外推送」=不对业务方随意 POST，不取消内部 callback；回调 at-least-once+幂等在 zhuzhao（单路径更易保证）。
- **任务读范围**：共享作业队列（task:read=全量，viewer 保留）；「只看我提交的」=UI 筛选（仅 ListRuns 加 submitted_by）非权限裁剪。

## 27. Phase 5 立项登记：前端可视化配置线（2026-10-08 所有者指示，规划草案）

**一句话**：工单域 + 任务域配置面前端可视化/人性化——表单设计器（S1）+ 流程状态图设计器（S2）先行（纯前端、存储零迁移），流程运行语义配置化（S3，**已解冻**——dd §29 翻案后拆 S3a/S3b，S3a 排 phase5 基线交付后、phase6 前），管理面配置人性化（S4：taskrunner 任务面 cron 构造器/动作下拉/params schema 化；通知渠道配置页已迁 S6）与对象存储底座富媒体（S5：MinIO 预签名/头像上传/工单附件/富文本字段，IW2 现成设计收编实施）同批登记。Phase 5 未排期（前置已随 P4 收口满足），待所有者拍板。

- **由来（旧→新）**：P4-W4 深水区降级决策（设计器复杂度超预期即降级 JSON 源码模式）实际交付了兜底形态（ticket/type 页 states/transitions=JSON 源码、字段=表格全量替换）；12-frontend「阶段 2（远期可选）form-create 设计器」随之悬置。所有者 2026-10-08 指示：表单与运行流程都要能在前端自定义配置——设计器由"批内深水区风险项"升格为**独立 Phase 5 规划**。
- **S4 追加（2026-10-08 同日指示）**：taskrunner 任务面（task_center 四 Tab 已交付但 action_id/cron_spec/params 全手填）纳入人性化演进——cron 构造器（`cron_spec` 存储不变）、动作下拉（zhuzhao `jobs.Registry` 暴露元数据读端点 + 创建时 fail-fast 预校验，替代回调时才 404）、params 按动作 schema 渲染动态表单（与 S1 渲染器同构）。动作元数据面与 taskrunner.md「能力目录」定稿方案（2026-09-15，实现后置）共用注册元数据；S4 只做单服务读面 + UX，**不提前触发**跨服务目录自注册（**2026-10-29 注：跨服务目录已拍板提前提入 phase6**——范围=动作路由目录/全量三步/utils SDK 同批，三闸门触发条件关闭；S4 读面数据源是否切目录随实现批拍，SSOT=taskrunner.md §4）。
- **S5 追加（2026-10-08 同日第三轮指示）**：头像上传（`users.avatar` URL 手填 → 预签名直传）/工单富文本字段类型（richtext，第八种；正文服务端 HTML 消毒为 SSOT 防存储型 XSS）/工单附件（文档上传）纳入 Phase 5，**MinIO 对象存储为公共底座——phase2/10 号存储设计（IW2 登记）收编为实施载体**：预签名上下行/`file_objects`/`ticket_attachments`/MIME 白名单均为现成设计，底座只做实施不另设计（富文本字段类型为新增设计，richtext 不在 10 号范围内）；errcode 91000–91999 段随批规划。
- **触发项盘点收编（2026-10-08，P4 收口后对账）**：A 组触发/穿插候选逐件对照 02 号 §5.1 核实——字典（P4-3）/验证码（P4-7）/导出（P4-4，al 域）/PAT（P4-6）**已随 P4 交付，不重复立项**（S1 仅补"select 选项引用字典键"衔接，`/dicts`+`/dict-items` 端点已核）；**通知渠道配置页（P4-2 本体已交付、页面"触发驱动后补"）收编进 S4**（000033 菜单 visible=false 过渡态+管理 API 四端点代码已核）；per-前缀 body 上限（16 号）/auth-enhance 设备管理（IW2 剩余件）维持触发驱动不收编。phase5 硬前置（Phase 4 收口）随 P4 收口**已满足**。**S1 口径校准（同日验证批）**：W4 实际交付为**自研七类型轻量渲染器**（package.json 无 form-create 依赖，库引入决策顺延至设计器批——create/index.vue 头注释）——S1 启动首件 = 设计器选型拍板，**推荐自研设计器**（sortablejs 拖拽+属性面板，产物即 field schema 零映射），form-create designer 作 spike 对照（rules/options 组件树 JSON 与规范化 schema 不同构，需双向映射+面板裁剪，模型税大于成熟度收益）。**S2 选型具体化（同日）**：现成拖拽画布组件不自研——候选 LogicFlow/vue-flow（MIT，启动批同一 PoC spike 后拍板），AntV X6 备选，bpmn.js 排除（BPMN 模型不匹配）；状态=节点/转换=边与 transitions JSONB 天然同构。
- **S6 追加 + 通知页迁移（2026-10-08 同日第四轮指示）**：**消息通知模块立项（S6）**——企业统一消息平台（邮件/钉钉全渠道单接口，通道抽象仅新增渠道类型、零 SDK 直连）+ 消息模板（`message_templates`；服务端占位符替换渲染防模板注入，模板声明变量清单）+ 人员/内容参数化（收件人第一档=工单字段引用+固定人员，角色/组织解析第二档；解析归业务侧、平台只收最终收件人）+ 工单状态流转触发（挂接机制 emit vs ticket_events 消费面为启动拍板点——后者需补 processed 列迁移，P4-2 交付时未含）+ 发送记录（`message_log`+死信告警复用）。**定位 = P4-2 通知通道的能力延伸（§23 暂缓清单中"通知"随 P4-2 事实上解封，本段延续；SLA/审批/分派/报表维持暂缓）**；站内通知不取。**S4 的通知渠道配置页迁入 S6**（通知中心页面族归一段：渠道配置+模板+发送记录），S4 回归 taskrunner 任务面。量级 1.5–2 周，迁移 `message_templates`/`message_log`（编号启动时对账，**不在此写死下一编号**——取号前以 [review/11 §4 迁移地图](../review/11-project-control.md) 为权威对账位；2026-10-13 校正：原写「下一编号 000041」已被 orgs 读放开两连占用）。
- **S1 扩展与字段自动化（2026-10-08 所有者场景补充）**：工单字段的自定义功能性诉求按**执行时机**三落点，不按功能名拆——提交时**计算字段**（按已填字段公式算派生字段）/提交时**条件取数联动** → S1（schema meta 增 formula + **服务端求值为 SSOT**，提交时算入 custom_data，前端仅预览）；**流转时取数回写** → S3 转换后动作（节点 meta + 显式 TicketHooks，引擎不内置功能节点类型——Jira post-function 形态，节点类型膨胀为 easy-workflow 反面）。**白名单 Go 侧表达式求值器为 S1/S3 公共件**（phase3/10 §4.2 既定路线；easy-workflow 表达式拼 SQL+黑名单防注入为反面教材）。启动拍板点两枚：取数数据源白名单（外部源衔接 §26.6 出站决策树）、取数身份（系统 vs 发起人代理——L2 可见性边界）。S2 选型获所有者确认：LogicFlow/vue-flow 均可，启动批 spike 择优。
- **S7 AI 助手 + S8 数据大屏（2026-10-08 同日第五轮指示，概要登记——细节启动批定）**：**S7** = 平台内嵌 AI 对话助手（形态未定，暂定参考 fastclaw 的平台内对话形态）；长线设想 = **AI 参与协助业务**——所有者示例：AI 协助风险员工对风险事件定性分析、自动关联资产系统、找出责任人并自动下发工单（function-calling 代操作形态，场景载体 = phase6 风险模块）。启动拍板点：LLM 供给（内网模型/公司 AI 网关/外部 API——内网敏感项，与 M-Mig 背景相关）、交互载体、**AI 代操作权限边界**（收敛操作者自身权限+留痕审计——AI 不得成为越权通道）、工具调用面。**【2026-10-09 所有者拍板：整段后置】**——做成什么样尚未清楚（形态与 LLM 供给均待定），先登记不做、不超前建设；待业务场景明确（如 phase6 风险模块运行后的 AI 协助诉求）后重启立项，不计入 phase5 基线段。**S8** = 数据大屏（🚦 触发驱动后置——所有者明示当前数据量少）：只读展示层（echarts 已在 ui 依赖），触发 = 业务数据积累 + 明确受众，触发后 ~1 周。
- **S9 威胁情报缓存代理（2026-10-08 同日第六轮指示，概要登记）**：对已有威胁情报 web 应用做能力补全（应用本体不动）——其每日/每小时查询配额受限，建缓存库（缓存键=情报类型+查询值；**TTL 7/30 天双档**；配额耗尽降级策略启动拍板），查询先缓存后回源。**归属判定 = phase5**（所有者口径"phase5=通用能力，phase6=业务能力"——本件是"外部限流 API 缓存代理"通用件，威胁情报仅为首个消费者）；**消费方 = phase6 风险模块 R1**（情报源之一）。phase5 定位随之校准：~~前端可视化配置线~~ → **前端可视化配置与通用能力底座线**。量级 ~1 周；上游 API 契约由企业方提供。
- **不变项**：~~§23 工单自研暂缓不因本登记翻转~~（**2026-10-09 已翻案**，见 §29——S1/S2 定性不变；S3 已解冻拆 S3a/S3b 并进入排期，级联已按 VISION §4 执行）。
- **红线同构**：16 号「不做通用流程引擎」对工单侧同构适用——只做工单域状态图 + 语义配置，不做 BPMN 平台；跨系统编排仍归 taskrunner。
- **落点**：范围/量级/边界/代码级现状锚点 SSOT = [phase5/README.md](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase5/README.md)；启动时另立实施计划，编号 namespace 启用 **P5-***（既有 namespace 已全占用）。
- **S10 追加 + UAA 评估（2026-10-09 所有者完整使用场景差距核查产出，代码级核实）**：**S10 工单协作与提醒**=工单抄送（cc 三档来源：手动/节点配置/按级别规则——代码三层零实现）/用户自定义标签（工单+风险事件）/待办角标（聚合计数端点+轮询，≠站内消息流仍不做）/节点级超时+逾期分级通知（meta timeout+cron 扫描+S6，**刻意轻量不做完整 SLA 引擎**——现有 sla_due_at 等三处字段为死存储，代码核实从不写入）/工单审计导出（P4-4 实落仅 al 域，审计/工单导出零端点——未兑现部分本段补齐，BK-21 同批）。任务权限四粒度核实已满足；审计保留期三层可配+日志 lumberjack 轮转已满足。基线段扩为 S1/S2/S4/S5/S6/S9/S10，总账 9–13 周；phase6 硬前置扩为 S1/S2/S6+S10。**UAA「认证+鉴权全部移交」评估**：认证/角色分配可交；L1 可谈（两形式，推荐 UAA 管到角色）；**L2/L3 不可移交**（行级判定点必须在数据处——架构定律非实现问题）；谈判口径=IGA（分配归 UAA/执行归平台）；**「角色壳」落地方案=UAA 配 3–5 粗粒度应用角色+登录按 claims 覆盖式同步本地映射（单向收敛），L1/L2/L3 照常**——四拍板点（单向收敛/fail=AT 期不重查/登录同步审计+对账/壳厚 L0 起谈）详见 phase5 §6。**任务编排再确认**：子任务（parent_id 后置）+数据共享（activelist 既有定位）+串联执行（回调 handler）≠工单流程，不合并不新立编排引擎。

**站内消息中心翻案（2026-10-13 所有者提出右上角铃铛需求）**：~~站内通知不取~~（2026-10-08/09 两次拍板，理由=「触达已由统一消息平台覆盖」）——所有者描述铃铛需求（待办提醒/弹出/点击跳转/已读未读/消息中心页）后翻案。**翻案依据：原口径否决的是「触达通道」，铃铛实际要的是「站内聚合工作面」**（还有什么没处理+哪些新事件+深链直达）——钉钉/邮件覆盖不了该场景，两者互补非替代。**设计定性（结合业界：GitHub bell/Jira 通知中心）**：①消息中心是**事件系统的消费者**，架构上= S6 channel 抽象新增「站内 inbox」通道 + notifications 表族（recipient/payload 深链/created_at）+ per-user 已读状态（行级 read_at 第一档/全部已读批量/未读数聚合端点复用 S10 角标端点扩 sections）+ 保留策略（N 天封顶，复用 message_log 经验）——**挂 S6 二期**（触发/模板/收件人解析全是 S6 一期资产，inbox 只加通道+读面；硬依赖 S6 一期，绕开则成第二套触发/去重/保留的假消息系统）；量级 +1.5–2 周（S6 总账 3–4 周，phase5 总账 9–13 → 11–15 周）。②**待办与消息语义分离**（业界地基）：待办=状态派生（已办自动消失，无已读概念），消息=事件快照（读过即完）——铃铛 UI 第一档双 tab（通知/待办）合并入口，数据模型分开。③实时通道分期：S10 角标 60s 轮询（一期既有）→ 站内消息 SSE（二期，单向推送内部够用，WebSocket 过度）→ 浏览器原生 Notification 弹窗（可选增强件，登记不承诺）。④**phase6 硬前置维持 S6 一期口径不变**（风险台账不依赖消息中心）。phase5/README S6/S10 段已同步修订。

- **启动批拍板追记（2026-10-15/16——VISION §4 级联本条，明细以 phase5 文档为准）**：①**排期已拍**（Wave 序：W0 → S5 → S1 → S6 一期 → S2 → S10 → S4 → S9 → S6 二期；一期收口 ≈12–13 周/含二期 ≈14–15 周；`phase5` 分支承载）；②**W0 前置拍板**：S1 设计器=自研（sortablejs）、S2 画布=LogicFlow 优先、MD 编辑器=Markdown（库 md-editor-rt 建议、B5-4 spike 终定）；③**S5 八枚段内拍板闭环**：下载形态=统一后端代理（302 升级缝）/附件权限码=复用 `ticket:update`/限制基线+配置化开放·分层（`system_settings` KV+按 key 编辑层级，硬底线不可配）/备份=mirror 起步+双端版本化+恢复演练/**img 认证=Cookie 双凭证**（`file_session` Path=/api/v1/files 旁路——`<img>` 无法携带 Authorization header 的外审实锤）；④**S3a 显式触发信号**=phase6 R3 首个转换级权限需求（方案 A+C）；⑤**standards §3-1 扩写**（第三方协议方法辖域界定+仅 GET/POST 立法理由，phase5 S5 为首批应用例）；⑥**两轮外审（并行会话）实锤修复**：img 认证缺口/S1 `field_meta` 新列（迁移一枚 ALTER）/事件面命名待钉（DomainEvent 候选，B6-1）/S10 时间源缺口（`status_changed_at` 新列）/迁移计数对齐（S5 三枚 000045–000047、S6 ≥3 段）——11 号台账全景 35 项（闭环 12/开放 23）。

## 28. Phase 6 立项登记：风险管理模块（2026-10-08 所有者提出；已立项转执行态 2026-10-27/28——六组拍板闭环、00/06 号批准，SSOT = phase6/README·05 §6·07 号，本条存立项时点史实）

**一句话**：首个真正的业务模块——面向企业内部风险管理团队的**软件/系统类技术风险**闭环：多数据源汇聚风险单（指纹去重）→ 评估分级（手动级别起步 + **四大处置策略：整改/接受[审批+有效期+到期重审]/转移/规避**）→ 派生**风险整改工单**（复用工单模块：字段/流程/指派，phase5 S1/S2 交付后具备条件）→ S6 消息通知驱动 → **工单终态联动风险单关闭**（复核态可选，默认自动关）。**Phase 6 排期必然后于 Phase 5**（硬前置 = S1/S2/S6+S10 交付）。未排期。

- **与既有拍板的衔接**：**BK-21 触发实锤**——风险单 = 新资源接 L2，护栏泛化必须随批（1–2 天）；SLA 计时引擎/审批引擎不碰（§23），风险接受审批第一档降级为 superadmin/owner 确认制；刻意轻量（deadline+超期提醒，业界对标后取舍——Archer/ServiceNow IRM/Vulcan 类的评分模型/CMDB/SOAR/GRC 全家桶均登记不做或后续档）。
- **概念模型**：风险单（风险管理域实体，自有生命周期）与整改工单（复用工单模块）**分立不混**——风险是持续事实、工单是一次处置动作，与 phase5 S2"工单流程/任务编排不同构"同一分界逻辑。
- **落点**：SSOT = [phase6/README.md](../phase6/README.md)（四段：R1 汇聚台账/R2 评估分级/R3 处置联动/R4 报表；MVP 4–6 周）；namespace 启用 **P6-**

## 29. §23 翻案：工单自研恢复为主线（2026-10-09 所有者拍板）

**一句话**：§23（2026-09-02"迁移后对接公司内部工单平台、自研暂缓"）**翻案**——翻案条件（"公司内部平台无法承接工单诉求"）经所有者实证成立：内部工单平台为二开系统、对接成本高，且自研更适配本平台（工单是主线、phase6 风险闭环完全建立在自研工单上）。工单自研恢复为主线；S3 解冻拆 S3a/S3b；SLA 引擎不建（S10 轻量版为准）。

- **翻案实证（所有者 2026-10-09 原话归纳）**：①内部工单平台为二开系统、对接麻烦；②自研"还能更加适配这个平台"；③工单流程中心是平台重点、大部分事项由工单推动——§23 冻结理由与现定位全面相悖。
- **S3 解冻拆两段（避免"引擎建好没消费者"——easy-workflow 式教训）**：**S3a 转换级语义层**=Conditions/Validators（谁能触发哪个转换的配置化，现为硬编码）+自动分派（assignment_rules）+动作库框架（取数回写/通知/抄送/提交任务）——风控场景直接受益；**依赖链显式：排 phase5 基线 S1/S2/S6 交付后、phase6 前**。**S3b 审批流引擎**=BranchedStateEngine+ApprovalTaskLayer+workflow_* 表族（多级审批/会签/驳回），**等首个真实审批场景**再启动（当前风险接受单=确认制，无消费者不建引擎）；基于既有 DB 基建（sqlx/pgx 封装）自写，蓝图=phase3/10 §4.2 映射表+easy-workflow 参考实现核验在册（batch_code/prev_node_id 双轨/事件解析角色三件套借鉴、四硬伤避开）。**S3b 立项输入（2026-10-26 外部平台勘查）**：审批语义蓝本=**「任务行展开」**——引擎只持图状态（每实例一份节点状态落库、重启可恢复），「一行=节点×办理人」任务行表承载会签/或签/抢单/委托，节点放行=行聚合判定（有等待即停/全完成=会签/任一完成=或签）；候选人解析=类型码+变量码体系（部门负责人/直接上级/一级部门负责人——依赖 M-HR 数据，mock 先行件已呈报）；退回目标办理人取**历史流水**（变量类候选人按当前人重解析会错人）、撤回三条件、流转前静态探测防死循环+条件全假显式报错不静默办结。**两条外部实证坑进设计注记**：①流程版本化必须快照图正文（对方版本表只存元数据→切版本不恢复图）；②克隆流程改写图标识防与源流程共用引擎图被后写覆盖。
- **SLA 引擎不建**：S10 轻量版（meta timeout+cron 扫描+按级别通知）精确覆盖"节点停留超时+按级别通知"场景；完整 SLA（计时/暂停/恢复/升级链）等"服务承诺管理"诉求出现再升级。
- **事件面定论（吸收 §27 事件面条目）**：进程内显式订阅钩子（事件类型化/多订阅者/recover 隔离/事务提交后派发），随 S6 交付——S6/phase6-R3 风险关单/进状态设 timeout 基准/任务链四个消费者共享；语义澄清：超时 cron 轮询非事件订阅者、"进状态设 timeout 基准"为订阅点；**高一致性消费者（风险关单）失败由对账扫描补偿**（非仅 slog，phase6 R3 设计项）。
- **环境定论**：phase4 业务验收完成前 phase5 不开工（不并行），accept/dev 双栈方案取消；审计归档 `cron_enabled` 默认 false 的部署坑保留为启动/部署拍板项（与并行议题无关）。
- **级联清单**：VISION 补注 → roadmap（Phase3 翻案注记/Phase5 S3a 排位/Phase6）→ phase3/10 状态横幅恢复实施蓝本 → 11 号树 → phase5/phase6 对应段。
- **残留开放项**：S3b 触发时点；风险"级别↔工单 priority"枚举映射（启动批）。
- 分支策略随 phase5 惯例（规划期 main，详细计划定稿切 phase6 分支）。

<a id="30-m-uaa-立项公司统一权限平台对接2026-10-09公司岗位权限治理指南为依据"></a>

## 30. M-UAA立项与2026-11-12接入要求重核

**历史立项（2026-10-09）**：统一登录及岗位权限治理，认证授权码、资源上报和账号/两类授权关系下发，本地三层判定。2026-10-20选来源列延伸方向，尚无对应完整实现或迁移。旧全含15–24工日仅保留参考，不是现版排期已计价的投入。

**现行要求**：所有者明确公司UAA是首次内网部署必需条件。默认自研类资源治理；菜单/按钮/API目录语义由平台定义并注册，受管角色及分配结果由中央管理，本地执行三层判断。稳定通用数据属性满足指南条件时可能由中央批准范围值，不能概括全部本地自管。直接/组织/继承三源及多实例会话/策略撤销均须闭合。

**实施结构**：公共核心建立通用认证、受限授权投影及目录/回执端口；私有adapter保留实际企业协议、MQ、字段、映射及秘密。mock和独立部署保留。停同步无限冻结授权、企业账号永远可账密、关开关零损失等旧保证退役，改为授权新鲜度、受控应急和退出迁移。

**排期**：E01-UAA-C在P6.0完成涉及身份/权限的开工合同门；E01-UAA-P在P6.1交公共与mock证据；E01-UAA-R从P6.1开联调并作为公司UAA纳管的企业模式首次正式激活硬出口，不能被其他真实provider替代。与D06/X01/X02拆重后复估P/R，不把旧15–24日吸收到E01原3–6日，也不将全部企业等待默认为零。

当前权威为[UAA接入合同](uaa-governance-integration.md)，原立项承接见[17号](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase3/17-uaa-integration.md)。指南原文/真实标识/人员/地址/报文不入公开仓。未决真实契约按C/P/R门核验，不把本次设计修订说成接入通过。

## 31. 「找上级/找责任人」来源通则：人工指定为基线，HR 直属上级为进阶（2026-10-24 所有者拍板）

**背景**：S10 B10-4 超时催办的"supervisor 收件人"来源拍板（台账 E-1）时，所有者给出使用场景定调并**上升为通则**：后续很多"找上级/找责任人"场景同构适用。

**通则**：
- **基线 = 人工指定**：发起/处理节点时人工填写（可改）——工单域首个应用 = Create/Assign 请求携带催办通知对象（`escalation_supervisor_id`，工单级覆盖类型级默认）；
- **进阶 = HR 接口自动取直属上级**（`users.manager_id` 汇报线——挂 M-HR 前置，随 HR 同步回灌），**人工已指定则以人工为准**（可人工修改 = 人工值优先、不回退覆盖）；
- **不做组织角色推导**：原 E-1"种子 org_admin/org_owner 角色码推导上级"方案**作废**——组织管理员是权限角色非汇报关系（业界 ServiceNow `user.manager`/Jira SM 目录 manager/Workday 显式汇报线同证；06 号 A.5 目标态注 2026-10-23 已预警"防把推导误作终局"，本次拍板直接落终局形态）。

**适用范围**：通知收件人（催办/升级类）、审批人候选、任何"责任人上级"语义的场景。工单域 supervisor 解析顺序 = **工单人工指定 > `users.manager_id` > 缺席（不推导不广播）**。

**关联**：[phase5/10 号 §3.4](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase5/10-s10-ticket-collaboration.md)（B10-4 实施载体）、[phase5/06 号 A.5](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase5/06-s6-message-notification.md)（解析规则修正）、台账 E-1 销账。

## 32. 数据载体四分法：常量/字典/域表/活动列表的选型边界（2026-11-10 所有者拍「与业界一致」口径后落档）

**背景**：字典（P4-3）与活动列表页面形态相近（双栏类型/条目），多次被问"能力是否重叠"。结论：**不重复**——字典回答"某字段允许填哪些值"（枚举），活动列表回答"业务要处理的清单数据本身"（记录）。业界同构：Salesforce picklist vs 自定义对象记录、ServiceNow choice list vs 自定义表、Jira 字段选项 vs Assets。

**判定顺序（新需求要"一个列表"时依次问）**：
1. 代码按值分支（时限/升级/统计口径）→ **Go 常量**。例：风险级别四档（02 号拍板 1——档位全局固定，类型差异由映射规则承载）。
2. 字段可选值、运营维护、几十项以内 → **字典**（P4-3）。例：工单自定义字段选项（`dict:<code>`）、任务分类 task_category（设计稿）。
3. 条目需关联人/组织等实体 → **本域建表**。例：轻量系统台账 `systems(code,name,owner_user_id)`（phase6 01 号 P0-5）。
4. 业务处理的清单数据、量大（可达百万行）、需导入导出/软删恢复 → **活动列表**。例：封禁 IP、资产/指标清单、任务输入输出数据（C-21+）。

**边界细则（RR-HY-02 同批）**：
- 静态选项移除或字典项停用后，存量单可延续已有值。字典成功查到空启用集时也禁止新选，字典整类停用按空集处理。查询故障继续沿用运行期降级策略。
- 启用的字典类型内，详情可回显停用项名称。字段公式可解析仍存在的停用项，显隐与流程转换保持只查启用项的规则。硬删除后名称只能退回原编码，仍引用该项的公式可能因未命中而阻止自定义字段保存。日常运维优先停用。
- 禁止把活动列表数据同步进字典充当选项；"从大清单里选值"应做**引用型字段（远程搜索）**，数据源走 DataFetcher `activelist` 源类型（源类型已登记、registry 随首源接入激活，phase6 03 号 §3.3）。
- 环境晋级：字典是配置依赖（目标侧按 code 只读校验，晋级提案 §引言），活动列表是运行数据（不随配置包晋级）。

**关联**：[phase5/01 号 §3.2](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase5/01-s1-form-designer.md)（字典引用与存量放行实现）、[phase6/01 号 P0-5](../phase6/01-r1-ingest-ledger.md)（系统台账）、[phase6/README](../phase6/README.md)（活动列表定位）、RR-HY-02/03（followup 报告第五批）。


## 33. Phase5合并后的供给优先重规划（2026-11-11）

**授权与约束**：所有者授权审计、重规划和直接文档落档，允许重审旧设定；明确大量mock保留、模型仅调用已有服务/不考虑部署、内网只用内部模型；明确平台聚焦数据聚合和安全全生命周期，SOC/SIEM、SOAR、CMDB、TI、企业Agent/知识平台均已存在。具体API合同尚未验收。

**本轮采用的规划建议**：外部Agent接入与本平台领域Agent双轨；后者仅基于已有模型与平台特有受权工具，配置/预算/确认/证据与最小恢复，不建通用Agent平台。AI从P6只读查询、P6.3真人确认建单、P7计划任务/MCP进入，P8才交领域host/知识集成。框架/协议适配/提供方细节仍按包开工窗口确认。

**旧→新**：

- 原Phase9通用DAG、Phase10全量迁回并退役SOAR → 专业编排优先、E08限时比较与退出裁决；无缺口不新造。
- 原“一套万能画布”预设 → 共享设计系统/能力/身份/运行关联，FSM/任务/SOAR/Agent保留不同执行语义。
- 原AI等Phase11/供给到位后再讨论 → mock/contract先行的横贯切片，真实验收逐能力，不要求模型部署。
- 原完整引擎v2/全部工单增强一起挡R1 → 不可变定义、转换采集、授权和可靠意图先行，设计器体验及其它增强按依赖随行。
- 原outbox固定等P9 → R01/P6.1先保证首个不可丢业务消费者的持久交接/对账，后续按承诺扩展。
- 原本地TIP/IOC权威、通用市场、独立专业分析/知识运营 → 消费已有平台数据与受控能力，必要引用/生命周期留本地。
- 原触发挂账/多套总周数 → [71包统一总账](../planning/planning-backlog.md)，来源逐项映射；实施、接入、取证、退出都有窗口。

**边界**：这是规划修订，不是新增功能已实现、生产发布、远端设置变更或新增依赖批准。主仓仍模块化单体，五仓各自docs维护；必须通过相关门禁才能关闭实现工作包。当前设计权威为[平台演进](platform-evolution.md)、[AI合同](ai-capabilities.md)、[工程治理](engineering-governance.md)、roadmap及阶段入口；历史裁决原文保留追溯。

### §33同日补充：内网扩展、设备和维护策略

所有者要求私有模块/SDK通过稳定合同与adapter隔离，更新核心不反复改私有业务；X01/X02前置。设备异构无SSO，已选首期目录/状态/人工登录入口，X03不含自动登录/PAM。版本不再与公司保持一致，可自行打包受支持组件，G07A/G07B承接。当前尚未正式部署，旧合同允许协调替换，不设6个月/两发布保留承诺；首次正式内网交付登记消费者兼容基线。五仓统一PR且允许单维护者检查后合入方向已确认，保护/工作流实际变更留G02。

[详设状态](../planning/planning-design-status.json)逐包区分候选/代表样板/边界；[决策册](../planning/planning-decisions.json)保留已确认和待决。本轮不能称全部设计完成，现处审计步骤3，步骤4已完成本批增量复核，步骤5待交接。

### 2026-11-11：全项目范围与渐进承接补充

所有者明确：本轮以当前路线为参考，重规划6/7/8/9乃至更远，尽可能承接原功能并扩充优化；原设计可有问题，方案应适合已成型项目、渐进演进，不追求一步到位。O10记录方向，未把全部旧提案或新包当逐项实施批准。主路线/总账与169来源原子连续性审计已据此校准；重型自研形式可提出替代，业务效果不可借调查默删。ENG-D01b分档门禁方向同日确认，规则/分类验证由G03启用前落实。
