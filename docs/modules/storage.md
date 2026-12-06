# 文件与对象存储

适用基线为 Core `8139ba43`。本文供开发与验收人员按接口、持久数据和失败分支核对实现。

## 上传与确认

上传分为声明、写字节和确认三步。调用 `POST /api/v1/storage/presign/upload` 时声明用途、MIME 和大小；票据附件或富文本还需目标工单和当下写权限。Core 建立本人名下 pending 行，返回限时 PUT URL、方法与必带 headers。浏览器把字节直接写入签名端点，再用对象键确认。后端校验创建者和用途，通过对象服务获取实际大小与 ETag。工单确认与绑定在事务中完成，受票据权限与附件数量限制。[上传服务](../../internal/service/storage/service.go) · [HTTP 入口](../../internal/handler/storage_handler.go)

确认时若实测超限，`RetireOversizePending` 按前一步已核过创建者的对象 ID，仅将仍为 pending 的行改为 deleted。赢得条件更新后才尝试物理删除；已被并发确认的对象不能按旧快照删除。客户端收到超限后需重新选择文件并取得新签名。[状态变更](../../internal/service/storage/service.go)

## 下载

`GET /api/v1/files/*key` 先通过文件认证链，取 confirmed 元数据。头像在登录态可读，建单草稿限创建者；票据用途必须已绑定。授权器复核当前详情路由和该票可见性，风险证据还须通过专属可见性及风险路由检查。全部通过后才判断 If-None-Match 或使用保存的 ETag 条件读取。已替换或已消失对象按找不到处理。handler 按 MIME 决定 inline/attachment，并对工单文件下载写专门审计。[工单读授权](../../internal/service/ticket/ticket_authz.go) · [证据过滤](../../internal/service/storage/evidence_read.go)

## 垃圾回收与恢复

GC 每轮读取配置快照。超过 `pending_gc_hours` 的候选先按旧状态条件写 deleted 墓碑，再删除字节；并发 confirm 先成功时 GC 让位。第二轮扫描收敛残留 deleted，删除成功后清元数据；失败留墓碑待重试。单批最多 100 行。恢复需同时核对 PG 元数据、对象字节和票据绑定；只恢复一个卷不能验证文件可读。[回收作业](../../internal/service/storage/gc.go) · [运维](../ops/runbook.md)

容量采样作业按用途汇总 `file_objects.size_bytes` 并更新指标。配置总容量后，使用率跨过 80%、90% 阈值或回落时会发出档位变化事件。[容量采样服务](../../internal/service/storage/usage.go)
