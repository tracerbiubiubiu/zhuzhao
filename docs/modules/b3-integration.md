# B3 受控跨仓联动

适用基线为 Core `8139ba43`。本文供开发与验收人员按接口、持久数据和失败分支核对实现。

## 三方各自持有什么

Core 的 command_receipts 按操作号保存受理和终态，business_intent_outbox 保存待投递意图，activelist_source_inbox 记录已接收的来源事实，b3_grants 绑定读写主体和授权版本。ActiveList 对类型代次、指定文档、变更游标及写入效果负责；TaskRunner 对任务受理、运行和终败负责。[联动迁移](../../migrations/000101_b3_execution.up.sql) · [业务命令](../../internal/service/ticket/b3_execution.go)

## 接入与执行

注册动作限定为 `ticket.evidence.report.generate`、`activelist.document.update` 与 `activelist.document.get`。来源读取和票据动作均以 Core 的操作号关联任务，写入由原文档效果回执证明。[动作常量](../../internal/pkg/b3protocol/actions.go)

- 源变更按订阅、消费方、代次和字段白名单校验，使用独立的固定服务主体执行订阅读取。重投以原游标和接收记录对账。[来源消费](../../internal/service/b3_source.go)
- 每套配置只允许一个固定人工作者对指定文档执行获准字段更新。Core 对实际登录人、工单权限、文档、代次、grant_ref 和 revision 逐项复验。服务 AK 只标识调用方；变更人员或范围需要重配并更新授权版本。[授权仓储](../../internal/repository/b3_grant.go)
- Core 提交意图后由工作器向 TaskRunner 投递。回调按原任务与操作归因处理，可能已产生远端效果时，回读原效果回执。正常结果显示在原工单；死信触发维护人告警。[执行服务](../../internal/service/b3_flow.go) · [通知](notification.md)

## 排空与未覆盖边界

停止新接入后，以 drain 模式处理已受理记录。未发送项收束为 held；已发送但无法证明结果的项保留 document_outcome_unconfirmed。核对 Core pending、AL 的 stage_commit_ref/ack_cursor 以及 TR 侧记账，再停排空。Core 回执终态与外侧确认可以先后到达。恢复时保留原操作号、游标与归因密钥。[运维手册 §6.6](../ops/runbook.md#66-b3-停接与原号对账) · [排空实现](../../internal/service/b3_drain.go)

当前边界是固定主体、固定授权文档与非敏感字段。多人员动态授权、任意目标写入、多实例消费接管及现场真实供应方联调都需要单独设计或验收。

<!-- local-core-source:start -->
当前首版本地核心净估与条件以[唯一净估册](../planning/local-core-release-estimate.json)为准；本文不另立总价。
<!-- local-core-source:end -->
