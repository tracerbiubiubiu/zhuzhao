# 系统架构总览

适用版本为 Core `8139ba43`。安全运营人员在 Core 登记风险、派发工单并复核证据。跨仓执行由服务身份传递意图和回执。业务结果以持久化回读为准。[权限和准入](security-architecture.md) · [运维手册](../ops/runbook.md)

## 4A 全景

```mermaid
flowchart TB
  BA["业务 BA · 风险登记、整改、复测、接受与部门跟踪"]
  AA["应用 AA · UI 办理 / Core 授权与编排 / 清单与任务服务"]
  DA["数据 DA · Core PG 持有身份、工单、风险和意图；AL 持有清单，TR 持有运行回执"]
  TA["技术 TA · Nginx、Gin、Casbin、pgx、Redis、S3 兼容对象存储"]
  BA --> AA --> DA
  AA --> TA
  DA --> TA
```

RustFS 保存文件字节，PG 中已确认的元数据、对象绑定与授权决定谁可读取。Redis 保存会话投影、限流和短期状态。审计按路由裁剪内容，归档和收件箱各有保留周期。恢复时应分别核对业务库、对象和外部任务回执。[存储](../modules/storage.md) · [通知](../modules/notification.md)

## 逻辑视图

```mermaid
flowchart LR
  UI["zhuzhao-ui · 表单和办理工作台"] --> Core["zhuzhao · IAM、工单、风险与事务"]
  Core --> AL["activelist · 类型、文档、游标和效果"]
  Core --> TR["taskrunner · 调度、运行和终败"]
  AL --> Core
  TR --> Core
  Core -.-> Lib["zhuzhao-utils · 编译期公共协议、签名与响应"]
  AL -.-> Lib
  TR -.-> Lib
```

下图选取逻辑关联。跨域编号用于对账，具体外键、唯一键和删除规则见迁移。当前有 107 对 up/down，编号止于 000109，000093 和 000094 留空。[迁移目录](../../migrations)

```mermaid
erDiagram
  users ||--o{ user_roles : receives
  roles ||--o{ user_roles : grants
  users ||--o{ user_orgs : joins
  organizations ||--o{ user_orgs : contains
  ticket_types ||--o{ tickets : defines
  users ||--o{ tickets : creates
  risk_sources ||--o{ risk_source_records : reports
  risk_items ||--o{ risk_ticket_links : tracks
  tickets ||--o{ risk_ticket_links : remediates
  tickets ||--o{ ticket_attachments : binds
  file_objects ||--o{ ticket_attachments : stores
  tickets |o--o{ command_receipts : identifies
  command_receipts ||--o| business_intent_outbox : schedules
```

## 开发视图

```mermaid
flowchart LR
  Main["cmd/server 与 internal/app"] --> Router["internal/router 与 middleware"]
  Router --> Handler["internal/handler · HTTP 解码"]
  Handler --> Service["internal/service · 领域动作和事务"]
  Service --> Repo["internal/repository · SQL 与持久事实"]
  Service --> Port["外部服务端口 · 签名和受控调用"]
  Model["internal/model · 请求、响应和持久模型"] -.-> Handler
  Model -.-> Repo
```

`cmd/server` 启动组合根。`internal/router` 绑定认证、限流、审计和路由。handler 将输入变成命令，service 协调授权、事务和外部端口，repository 执行 SQL。UI 依赖 HTTP 和发布表单契约，跨服务调用依赖签名协议。改字段先核历史快照、兼容读写和迁移，再同步生成的 Swagger 与调用方。[API 入口](../api/README.md) · [开发指南](../guides/development.md)

## 进程与并发视图

```mermaid
sequenceDiagram
  actor U as 使用者
  participant C as Core
  participant P as PostgreSQL
  participant R as Redis
  U->>C: 登录并标识设备
  C->>P: 校验账号、口令及会话代际
  C->>R: 登记设备刷新槽与令牌摘要
  C-->>U: Access 和 Refresh
  U->>C: 提交 Refresh
  C->>P: 重取有效账号与代际
  C->>R: 原摘要 CAS 轮换
  C-->>U: 成功才返回新令牌对
  U->>C: 自服务创建 PAT
  C->>P: 保存随机令牌摘要、用户与有效期
  C-->>U: 一次返回明文
```

携带 PAT 的后续请求由 JWT 中间件分流，检查账号和 PAT 现势。业务链按 L1 路由、L2 对象可见、L3 当前动作递进；敏感写在事务中复验凭据和授权，再提交事实。[会话服务](../../internal/service/auth_service.go) · [资源授权](../../internal/service/ticket/resource.go)

```mermaid
sequenceDiagram
  actor H as 办理人
  participant C as 工单及联动服务
  participant P as Core PG
  participant T as TaskRunner
  H->>C: 提交工单动作或获准的联动命令
  C->>P: 核资格和版本，写业务事实
  C->>P: 联动受理事务写原号回执和 Outbox
  P-->>C: 提交后工作器取意图
  C->>T: 签名提交并保留原操作归因
  T->>C: 签名状态或执行回调
  C->>P: 核对原号、资格与状态，记录结果
  H->>C: 从原工单查询运行
```

普通工单流转只执行绑定版本允许的动作；Outbox 用于已受理的 B3 意图。Core 通过专用 PG 会话取得单实例 advisory lock，失锁即取消所有者上下文。IAM 改权由 `WithIAMGuard` 取得排他事务屏障，业务命令可用共享屏障；工单转派等改变资格的命令也需排他屏障。风险提醒扫描按代次和唯一键登记意图，投递分事务、核资格并跳过已锁意图。[单实例](../../internal/pkg/singleton/guard.go) · [事务屏障](../../internal/repository/iam_guard.go) · [提醒扫描](../../internal/service/riskreminder/engine.go)

**未来 HA 的四个验证步骤**。① 让每个副本在策略版本落后或失联时拒绝授权。② 为扫描、归档和回调建立跨实例所有权、租约及旧所有者写入隔离。③ 用共享会话、持久幂等键和效果回执验证重复请求与进程接替。④ 在隔离栈中演练失锁、网络分区、滚动升级和回退，核对全部事实后才调整单实例启动条件。

## 物理与部署视图

```mermaid
flowchart LR
  Browser["浏览器"] --> UI["入口域 · Nginx 48080 → 80"]
  UI --> Core["应用域 · Core 33333"]
  Core --> PG["数据域 · PostgreSQL 18.6 / 5432"]
  Core --> Redis["数据域 · Redis 8.2.11 / 6379"]
  Core --> FS["数据域 · RustFS 1.0.5 / 9000"]
  Browser --> PUT["已签名 PUT 的可达地址"] --> FS
  Core --> AL["协作域 · ActiveList 18081"]
  Core --> TR["协作域 · TaskRunner 18080"]
  TR --> Core
  AL --> Core
```

图中为发布模板默认端口。Core 自身也映射宿主端口，RustFS API 默认映射回环，浏览器可达的签名地址及 S3 CORS 要与部署域名匹配。PG、Redis 留在数据网，RustFS 控制台 9001 不作为上传入口。外网到 Core 直连和内部回调的可达范围由现场入口和防火墙决定。[发布配置](../../deployments/docker-compose.yaml)

断网交付应在联网构建侧按目标平台准备 UI、Core、侧服务、迁移、镜像复制及数据库镜像，记录版本、平台、镜像 ID/digest 和传输包校验和。配置晋级 CLI 由构建机按目标平台独立编译并随包交付。隔离侧校验并导入镜像，逐项比对 Compose 所引用的镜像，再用本地配置执行迁移、就绪探测、工单与对象读回、回执对账。此流程的现场结果需由部署方记录。

## +1 业务场景

```mermaid
sequenceDiagram
  participant S as 来源与风险管理者
  participant C as Core 风险及工单
  participant H as 个人办理人
  participant V as 复核人与部门管理者
  S->>C: 登记来源记录并人工关联两端风险
  S->>C: 按漏洞、个人和批准范围预览再派单
  C->>H: 派发含多项资产的工单
  H->>C: 逐资产提交整改事实和证据
  V->>C: 逐项复测，通过或退回，按需申请风险接受
  C-->>V: 在可见范围内汇总当前部门待办和逾期
```

```mermaid
sequenceDiagram
  participant S as 来源配置管理员
  participant T as 目标配置管理员
  participant C as 目标 Core
  S->>T: 导出选定类型及模板
  T->>C: Plan 核对目标、差异、冲突与引用
  T->>C: Apply 提交计划标识与操作号
  C->>C: 锁定并复算，事务写配置、快照与回执
  C-->>T: 返回原号结果
  T->>C: 复核导入结果，另行启用类型
```

```mermaid
sequenceDiagram
  participant A as ActiveList
  participant C as Core
  participant T as TaskRunner
  participant H as 获授权操作者
  A->>C: 签名推送指定订阅的变更
  C->>C: 按游标登记收件和业务意图
  C->>T: 原号提交任务
  T->>C: 回调并对账
  H->>C: 请求写入获准文档字段
  C->>A: 按固定主体、代次和授权版本发送命令
  A-->>C: 原命令效果回执
  C-->>H: 从原工单回读状态和结果
```

[风险与部门统计](../modules/risk.md) · [配置晋级实现](../../internal/service/ticket/config_promotion.go) · [受控联动](../modules/b3-integration.md)

<!-- local-core-source:start -->
当前首版本地核心净估与条件以[唯一净估册](../planning/local-core-release-estimate.json)为准；本文不另立总价。
<!-- local-core-source:end -->
