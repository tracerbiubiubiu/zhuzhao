# 通知、投递回执与清理

适用基线为 Core `8139ba43`。本文供开发与验收人员按接口、持久数据和失败分支核对实现。

## 收件箱与回执

`notifications` 保存 recipient_id、业务类别、标题、跳转链接、时间及已读状态。登录用户从 inbox 读本人消息，read 与 read-all 在本人范围更新；跳转后的工单继续走工单读权限。管理员维护通道和规则，用户维护本人 opt-out。复核消息的 delivery 查询还核对收件人及当前复核资格。渠道回执使用独立内部签名入口，按投递身份关联记录。[收件箱仓储](../../internal/repository/notification_inbox_repo.go) · [渠道回执](../../internal/handler/message_delivery_handler.go)

## Webhook 与死信

TaskRunner 终败后签名 POST 到 `/internal/notify/dead-letter`。服务读取启用通道，向 `TASK_MAINTAINER_USER_IDS` 中的维护人逐一写 ops 收件箱，再向启用的 Webhook 发送事件。维护人标题和链接只提示去任务记录核查；Webhook 的结构化载荷包含任务、动作、尝试数及可选错误字段，接收端需按该数据范围授权。正常任务结果从原任务和业务回执读取。[分发实现](../../internal/service/notification_service.go) · [载荷定义](../../internal/model/notification.go)

新增和更新配置都校验 URL。配置路由正文跳过日志捕获；传输失败只记 channel_id，避免错误字符串携带凭据 URL。无维护人、收件箱写入故障、无启用 Webhook 或全部发送失败均有日志。通道配置查询失败向调用方返回错误；逐通道失败会继续其他通道，接口受理成功也可能没有任何 Webhook 投递成功。[路由日志](../../internal/middleware/logger.go) · [分发实现](../../internal/service/notification_service.go)

## 过期项

`CleanupExpired` 以创建时间和 retentionDays 为条件，按 ID 取得过期行，使用 FOR UPDATE SKIP LOCKED，每个 DELETE 独立提交。每批 1,000 行，一次调用最多 10 批。短批结束；中途出错时返回已删除数和错误，后续运行继续处理余量。清理收件箱行与保留原任务事实各有生命周期。[清理实现](../../internal/repository/notification_inbox_repo.go)
