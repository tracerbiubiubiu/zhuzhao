# 安全架构与内网准入评估

评估对象为 Core `8139ba43` 的注册路由、服务与迁移，以及下文指定的 UI 模板。现场准入还取决于实际镜像、入口网络、密钥配对和角色配置。实现证据与现场待验项分别列在各边界下。

## 权限如何落到一张工单

```mermaid
flowchart LR
  Identity["账号状态与凭据"] --> Route["L1 · 角色、HTTP 方法和路由"]
  Route --> Row["L2 · read_policy 和当前对象范围"]
  Row --> Action["L3 · 办理资格与状态"]
  Action --> Tx["敏感写入 · 同事务复验并保存回执"]
  Row --> Detail["详情与列表 · 只读授权结果"]
```

L1 将有效角色与 HTTP 方法、当前路由交给 Casbin。L2 将对象范围编入 SQL，同一谓词服务于列表、详情和派生查询。L3 在已可见对象上判断操作者、当前状态、委托及动作资格。普通用户读不到的工单按不存在处理；可见但动作不允许返回拒绝。管理角色的显式特权仍须经过入口认证及路由授权。[路由鉴权](../../internal/middleware/casbin.go) · [工单授权](../../internal/service/ticket/resource.go)

| 工单类型 read_policy | 创建人、承办人、显式 CC | 普通组织范围、组织委托 | 有效角色命中类型白名单 |
| --- | --- | --- | --- |
| inherit | 可读 | 可按有效范围读取 | 仍按普通范围 |
| participants_only | 可读 | 单凭组织关系不可读 | 单凭角色不可读 |
| role_restricted | 可读 | 单凭组织关系不可读 | 可读 |

矩阵适用于普通角色。抄送或角色扩展读取均不授予办理权。000105 升级时已存在的类型继承旧范围，新建类型默认 participants_only；仅 role_restricted 允许且要求非空角色列表。[迁移](../../migrations/000105_ticket_read_policy.up.sql)

## 路由白名单及替代防线

下表路径省略用户 API 的 `/api/v1` 前缀；根路径、内部入口和兼容入口标明全路径。SelfService 先检查用户凭据及非空有效角色，再由服务限定对象。完整 method/path 注册和启动对账由代码维护。[注册清单](../../internal/router/router.go) · [对账清单](../../internal/router/catalog.go)

| 入口 | 准入、对象与可见数据 |
| --- | --- |
| GET auth/captcha，POST auth/login、auth/refresh | 匿名组限流；登录核账号与密码，刷新核签名、账号代际和设备槽 CAS。[会话实现](../../internal/service/auth_service.go) |
| 根 GET /health/live、/health/ready、/metrics | 存活、依赖就绪和指标直接响应。部署需限制探针、指标的访问来源。 |
| 内部 POST /internal/jobs/callback、/internal/jobs/status、/internal/notify/dead-letter | 配置开关、TR 专用验签及网络边界。业务处理再核动作快照、运行归因或维护人配置。[回调](../../internal/service/jobs_callback.go) |
| 内部 POST /internal/activelist/changes/push；POST risk-items/report | 分别使用 B3 来源密钥和风险源密钥。前者校验订阅、游标、读授权；后者绑定配置的 source_ref，停用时返回不可用。[来源注册](../../internal/router/risk_ingest.go) |
| 内部 POST /internal/messages/receipts；POST /compat/echo | 渠道回执读取受限体积并在 handler 验签；兼容入口仅配置启用时注册，由独立兼容验证器核签。[回执](../../internal/handler/message_delivery_handler.go) |
| 根 GET /extensions/reference-assets、同路径 app.js 与 app.css；GET extensions/reference-assets；内部 POST /internal/extensions/reference-assets/admission | 页面资源只提供静态外壳；查询需可信凭据、当前读角色与字段范围；回查 admission 核签名与当前调用资格。[查询入口](../../internal/handler/reference_assets.go) |
| SelfService POST auth/logout、auth/password/update、user/profile/update；GET user/profile、user/menus、user/permissions、user/orgs、user/dicts/:code/items | 使用当前用户上下文，改密还检查旧口令；字典消费只给启用项。[用户实现](../../internal/service/user_service.go) · [字典](../../internal/service/dict_service.go) |
| SelfService GET/POST user/pats，POST user/pats/delete | 按用户列出与吊销，签发要求登录会话代际，拒绝用 PAT 再签发。明文只随创建响应返回。[PAT handler](../../internal/handler/pat_handler.go) |
| SelfService GET operations/receipt、users/status/result | 绑定调用人和操作结果，按原命令与当前管理资格回查。[IAM 回执](../../internal/service/iam_receipt.go) |
| SelfService GET tickets/people，POST tickets/richtext/render | 人员检索检查原写动作与业务对象；富文本渲染只返回清洗结果。[人员检索](../../internal/service/ticket/people_service.go) · [渲染](../../internal/service/ticket/richtext.go) |
| SelfService POST tickets/cc、tickets/cc/remove、tickets/tags、tickets/tags/remove；GET tickets/:id/cc、tickets/:id/tags | 根据动作复核同一张工单的读或写资格。抄送可改变读者集合，修改经过 IAM 屏障。[抄送](../../internal/service/ticket/cc_service.go) · [标签](../../internal/service/ticket/tag_service.go) |
| SelfService GET notifications/inbox、notifications/delivery、badges；POST notifications/read、notifications/read-all | 按当前收件人读写，送达详情还核复核范围；角标按业务范围聚合。[收件箱](../../internal/service/ticket/inbox_service.go) · [送达](../../internal/service/message_delivery.go) · [角标](../../internal/service/ticket/badge_service.go) |
| SelfService GET/POST me/notification-optouts；GET ticket-types/:code/fields/variables | 偏好绑定本人；变量字典提供类型字段供模板编辑。[偏好](../../internal/service/notification_pref_service.go) · [模板](../../internal/service/message_template_service.go) |
| SelfService POST storage/presign/upload、storage/avatar/bind、tickets/attachments/confirm、tickets/attachments/delete；GET tickets/:id/attachments | 校验对象用途、创建者和绑定；票据关联写重验办理权限，列表重验票据读资格。[存储模块](../modules/storage.md) |
| SelfService 下 orgs 的 POST delete、members、members/role、members/scope、members/delete、roles/bind、roles/delete、owners；GET members/list、roles/list | 服务逐动作核当前组织、成员或角色、委托或全局管理资格，限制可授出的角色和范围。[组织实现](../../internal/service/org_service.go) |
| GET files/*key | ① FileAuth 取 header 或限定文件会话 cookie，接 JWT/PAT、DB 账号态与限流。② 工单对象要求当前角色获准 GET 详情且能读该票。③ 按 confirmed、purpose、绑定及风险证据资格筛选；所有鉴权先于 ETag/304，实际读对象使用确认时的 ETag。头像和建单草稿分别走登录态、创建人专属规则。[读授权](../../internal/service/ticket/ticket_authz.go) · [下载实现](../../internal/service/storage/service.go) |

流式导出单独装配 Casbin 和资源过滤；网关反代也经 JWT、Casbin 和签名归因。目录对账对网关前缀的特殊处理只决定哪些路由可在本仓枚举。

## 服务内调用与凭据复验

- 风险 `withHTTPCommand` 的 `!http` 分支允许进程内编排参加共享事务屏障，沿用调用者与对象检查。`Associate` 明确要求 HTTP purpose；缺失即拒绝。[风险命令](../../internal/service/risk/service.go) · [关联](../../internal/service/risk/association.go)
- 工单 `!http` 分支保留原 actor、L2/L3、锁票及风险生命周期检查。HTTP 路径另核 action、method、self 标记及当前凭据。两者都通过同一事务排序边界。[工单命令](../../internal/service/ticket/iam_command.go)
- IAM 的受信内部上下文由服务端构造。HTTP 管理写先匹配固定命令表，再在事务中用 `freshC05Credential` 查活动账号。JWT 必须命中当前 session_epoch，PAT 必须属于该用户且仍有效。随后重取角色、策略和原命令范围。命令表共 22 项，包含用户 create/update/delete/status/roles/reset/orgs、角色 create/update/delete/menus、组织 create/update/move/delete、member.add/remove/role/scope、owners、role.bind/unbind。[命令表与复验](../../internal/service/iam_guard.go)

## 签名身份与轮换

| 核心协作链六组身份 | 配对方向与范围 |
| --- | --- |
| gateway | Core → ActiveList，签已获准的代理请求 |
| taskrunner | Core → TaskRunner，提交及查询获准任务 |
| internal_jobs | TaskRunner → Core，作业、状态和死信回调 |
| risk_ingest | 来源 → Core，只能上报绑定风险源 |
| b3.al_command | Core → ActiveList，按 grant 的文档、代次与字段执行 |
| b3.source | ActiveList → Core，按订阅推送 |

配置校验对 B3 来源与其他调用方、B3 命令与网关实施冲突检查。额外启用的渠道回执、资产目录、参考查询及回调、兼容协议、AL 生产者另配凭据。表中六项是协作链清单，完整环境按启用项逐项核对。轮换时对应方向停接，处理旧 AK 归因的在途任务，替换签名端和验证端，再核原操作号的回执与拒绝旧凭据的结果；凭据材料在部署侧管理。[配置校验](../../internal/config/b3.go) · [排空与对账](../ops/runbook.md#66-b3-停接与原号对账)

## 审计、浏览器与现场准入

- 风险、备注、评论、通知配置、配置晋级和参考资产路由只记元数据；风险路径参数以路由模板表示。通用 JSON 摘要递归遮盖 password、old_password、new_password、secret、token、webhook_url 及 *_token，非法 JSON 只记长度。网关跳过大体积正文，文件流使用专门审计，死信投递错误只记录渠道 ID。[日志](../../internal/middleware/logger.go) · [审计](../../internal/middleware/audit.go)
- 审计热库保留与归档文件保留由配置独立控制，默认分别为 180 和 395 天；通知按创建时间独立清理。现场须核实际配置、归档卷授权和恢复读回。[配置](../../internal/config/config.go) · [通知清理](../modules/notification.md)
- Core 为 API 设置 nosniff、DENY、HSTS、no-store，并用 CSP 限制默认源与 frame-ancestors。UI Nginx 在 SPA 与静态资源 location 分别设置 nosniff、DENY、Referrer-Policy；SPA 的 CSP 将脚本、连接限制到自身，允许 inline 样式与 data/blob 图像。静态文件走长期缓存，HTML 重新验证。以这一版 UI 模板为配套依据。[Core 头](../../internal/middleware/security.go) · [UI Nginx 模板](https://github.com/tracerbiubiubiu/zhuzhao-ui/blob/2dc27114ad929e7e2ab438c4daae9d5ab44d397f/deployments/nginx.conf.template)
- Core 跨域按显式 Origin 列表放行，列表为空时不加 CORS 头。S3 直传还受桶 CORS 和页面 connect-src 限制。准入时用发布域名核对预检、实际 PUT、确认与读回，在未授权来源和角色下核拒绝结果。确认内部回调、指标和数据端口的实际可达域，核旧会话撤销和跨角色对象隔离，再记录放行决定。[CORS 实现](../../internal/middleware/cors.go) · [部署](../ops/deployment.md)
