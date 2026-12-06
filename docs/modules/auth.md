# 认证模块

> **2026-11-12企业接入校准（未实现）**：[UAA认证与权限治理合同](../design/uaa-governance-integration.md)区分中央身份/受管授权与本地三层执行。现有认证能力不等于已接UAA；企业模式、来源追踪、三路同步与多实例撤权需E01-UAA-C/P/R建设验收。mock和独立开发入口保留，旧“鉴权零改动/换配置即可”不作当前保证。

> 状态：当前实现说明。完整请求字段以生成的 Swagger 和 `internal/model/auth.go` 为准；旧阶段设计见 [Phase 1 认证稿](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase1/02-auth.md)，设备管理、SSO 等未交付项见 [认证增强](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase2/01-auth-enhance.md)。

## 1. 模块定位

认证回答“请求是谁发出的、凭证现在是否有效”。它不决定用户能操作哪张工单；后续路由与资源权限分别由 [鉴权模块](authz.md) 执行。

主要实现是 `internal/service/auth_service.go` 的 `AuthService.Login / Refresh / Logout / UpdatePassword`，以及 `internal/middleware/jwt.go` 的 `JWT`。JWT 的签发和验签算法在公共库中，账号状态与会话撤销规则仍由主仓负责。

## 2. 认证安全原则

AT 是访问令牌，默认有效期 30 分钟；RT 是刷新令牌，默认有效期 7 天，实际值取配置。JWT 保存身份和安全纪元，不保存用户的角色、菜单或组织权限，因此角色变更不需要等 AT 到期。

普通用户链支持 AT 与独立生命周期的 PAT。服务间 AK/SK 使用另一条路由链；混用凭证按认证规则拒绝，不能把内部签名入口当作浏览器登录接口。

Redis 参与黑名单、账号禁用、密码纪元与刷新槽位检查。真实 Redis 错误会拒绝请求，不能根据“JWT 可离线验签”推导 Redis 故障时仍可访问业务。

## 3. 数据模型

### 3.1 Redis 存储结构

- `refresh:{uid}:{device_id}` 保存当前 RT 的哈希，同一用户每设备一个槽位；没有已实现的 `devices:*` 设备目录。
- `blacklist:at:{jti}` 吊销单个 AT，过期时间覆盖该令牌的剩余有效期。
- `user:disabled:{uid}` 表示账号停用，`user:pw_epoch:{uid}` 是单调密码纪元。
- `user:at_min_iat:{uid}` 是兼容时间地板；同秒新旧凭证还必须依靠纪元区分。
- `lock:login:{employee_no}` 是登录失败锁，默认15分钟窗口内允许5次失败，第6次起进入锁定分支（以消费者pin的LoginLocker实现为准）。

### 3.2 JWT Payload

AT 包含 `uid`、`username`、`jti`、`mcp`、`pwe`、`typ=access` 和时间声明；RT 包含设备标识、`pwe`、`typ=refresh` 等。Go 用户 ID 是 int64，对外 JSON 的 `uid` 为字符串。这里列语义，不复制公共库全部 Claims 类型。

`mcp` 表示必须先改密码，`pwe` 表示签发时的密码纪元。它们分别解决首次改密和已撤销凭证再次使用的问题。

## 4. 接口定义

现有入口为 POST `/api/v1/auth/login`、`refresh`、`logout`、`password/update`，以及 GET `/api/v1/auth/captcha`。完整路径、参数和返回结构见 Swagger；令牌对使用 `access_token`、`refresh_token` 等实际字段，不能照旧草图使用 camelCase。

设备列表、踢设备管理面、SSO、RS256/JWKS 不是这些入口已经附带的能力；是否实施由有效阶段计划决定。

## 5. 核心流程

### 5.1 登录流程

校验入参和启用的验证码策略，检查失败锁，再校验账号状态与密码，签发绑定当前纪元的 AT/RT，并将 RT 哈希写入该设备槽。不存在、密码错误及登录时禁用的账号对外使用统一认证失败语义，减少用户枚举。

### 5.2 RT 轮换流程

先验签、检查类型和账号，再由 `consumeRefreshLua` 原子消费槽位并读取纪元。只有匹配当前槽位和纪元的 RT 能签发下一对令牌；空槽、旧纪元、旧 RT 重放分别按实际错误码返回。

同一 RT 的并发刷新不允许两次成功。旧 RT 迟到重放还可能使当前设备槽失效，这是现行安全取舍，不存在已启用的宽限窗口。实现见 `AuthService.Refresh`。

### 5.3 登出流程

调用方提供当前 AT 与必填的 `device_id`；服务吊销当前 AT 并删除该设备 RT 槽位。它不操作不存在的设备集合，也不等于注销所有设备。

### 5.4 DeleteUser 级联吊销

禁用、删除和重置密码由用户用例在数据库变更后触发会话撤销。密码纪元使旧 AT/RT 不会因新登录清理禁用标记而复活。数据库、Redis 与 HTTP 审计不是同一个原子事务，失败应按错误和审计记录排查，不擅自清空安全键。

## 6. 登录安全与排查

看到 429 时先区分请求速率限制和登录失败锁；看到 503 时先核 Redis 等依赖。改密后旧令牌返回 401 是预期撤销行为，不能通过清键恢复旧会话。

人工联调使用专属测试账号。E000001 的终态和允许操作仅以 [runbook](../ops/runbook.md) 为准，不使用文档示例私改种子号。

## 7. 演进依据

[架构说明的认证部分](../design/architecture.md#5-认证与-token-机制)解释整体边界；[认证增强](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase2/01-auth-enhance.md)记录后续设计，批准设计不等于已经具备相应 API。

## 8. 变更记录

- 2026-11-08：合并当前认证链说明，校准 RT 哈希槽、密码纪元、字段命名及设备管理的未实现边界；旧草图保留于阶段设计和 Git 历史。
