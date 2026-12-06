# 项目控制台

## 当前摘要

Core 当前包含 107 对数据库迁移。Phase 6 原定 22 项的冻结记录对应 Core `3d5d86e8` 与 UI `85167fc0`。冻结后的 IAM 凭据复验、文件读权限、审计裁剪等改动应按各自制品核验。当前文档按基线描述实现，下一次跨仓验收须登记实际五仓版本、运行环境和未覆盖项。

## 能力与边界

| 能力 | 当前实现 | 验收时应回读 |
| --- | --- | --- |
| 身份与授权 | 本地登录、会话刷新、PAT、路由与资源授权、事务内改权保护 | 停用后的旧凭据、受限工单和文件访问结果。[安全架构](../architecture/security-architecture.md) |
| 工单配置与办理 | 创建时绑定发布版本，配置包预览、应用与原号回执，管理写入复验凭据与路由权限 | 目标版本、不可见/未启用类型、漂移冲突、原回执及终态编辑与分派的拒绝结果。[工单](../modules/ticket.md) |
| 风险协作 | 跨来源关联、个人派单、逐项复核与接受、部门统计 | 逐资产处置事实与过滤后的汇总、明细。[风险](../modules/risk.md) |
| 对象与通知 | 附件确认、绑定与回收，维护人站内告警及签名回执 | 授权后读到的对象、任务终态与实际投递。[存储](../modules/storage.md) · [通知](../modules/notification.md) |
| 跨仓执行 | 固定主体及授权版本下的清单同步与任务执行 | 原游标、原操作号、效果和 ACK。[B3](../modules/b3-integration.md) |

<a id="migration-map"></a>
## 部署与验收范围

迁移为 000001–000109，保留 000093、000094 空号。000109 为任务轮询、通知、附件回收与风险查询新增 9 个索引。建索引期间相关表的写入会等待，部署时应预留维护窗口。冻结记录覆盖核心离线镜像回装、106 对迁移往返、000108 有无回执的回退分支，以及 Core/UI 的 D05 流程。AL/TR 真栈、真实公司接口、Linux CLI/多架构、全新主机和对象/审计归档恢复仍按目标环境单独验证。先完成 B0 预演与放行，再接真实接口。本地账号首发，稳定后才进入公司 SSO、本地授权的独立窗口。[部署](../ops/deployment.md) · [路线图](../roadmap.md)

## 规划估算

<!-- local-core-current:start -->
2026-11-16 首版净估对账底稿：**97–151 个有效工程日**（未取整 96.5–150.5；S2 共用假设不成立时 99–154）。这是单席工程量候选，不是日历承诺。
<!-- local-core-current:end -->

## 历史与恢复

**永久归档标签** `archive/phase1-6-process-docs-2026-12`。可用 `git ls-tree -r --name-only archive/phase1-6-process-docs-2026-12 -- docs` 查原路径，再执行：

```sh
git checkout archive/phase1-6-process-docs-2026-12 -- docs/<path>
```

固定版本的[原控制台](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/review/11-project-control.md)保留逐批结果与当时的未决项。
