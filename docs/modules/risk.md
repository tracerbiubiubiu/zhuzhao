# 风险登记、派单与复测

适用基线为 Core `8139ba43`。本文供开发与验收人员按接口、持久数据和失败分支核对实现。

## B1 登记与来源关联

人工登记使用 `POST /api/v1/risk-items/create`。来源上报走独立签名入口 report，由服务端绑定来源。risk_source_records 保存源身份与已应用水位，observations 保存观察，risk_families 表示指纹族，risk_items 承载待评估的具体风险。乱序、重复和冲突分别按来源与版本处理；查询批次回执确认受理结果。人工核实、定责、误报处置由带当前业务权限的用户执行。[录入服务](../../internal/service/risk/report.go) · [登记迁移](../../migrations/000089_risk_registration.up.sql)

跨来源关联保存两端 ID 的有序对。事务锁定原号和两端，复验双方可见及管理资格、来源身份和指纹规则。反向提交命中同一关系；同操作号换参数触发冲突。原条目的负责人、证据和处置历史继续独立。列表按当前可见对端过滤后计数、分页。[关联命令](../../internal/service/risk/association.go) · [关联读取](../../internal/repository/risk_association.go)

## B2 从计划到逐资产办理

1. 调用 dispatch-plan 选择已核实项。兼容键包含漏洞、个人责任人、管理组织、批准范围及派发目标，允许一人一漏洞关联多个不同资产。重复资产、超容量和范围冲突会给出原因。组内取最高优先级与最早期限。[分组实现](../../internal/service/riskdispatch/plan.go)
2. dispatch 或 batch-dispatch 消费计划，按原操作与分组记录回执。通过 risk_ticket_links 回到每项风险；恢复时读取 dispatch-operations 的结果，再决定能否续办。[派发事务](../../internal/service/riskdispatch/apply.go)
3. 办理人接单后逐项提交整改与证据，复测按资产记录通过或退回，部分完成仍可看到其余未结项。复核交接校验绑定复核人、票据状态和各项版本。写入依据工单创建时绑定的定义与当前资格。[复测交接](../../internal/service/riskremediation/handoff.go)
4. 风险接受由当前责任人提交原因、有效期及风险版本，关联工单时还要求 link 版本。决策需独立审批人；事务使用数据库时钟检查尚在有效期，保存决定与事件。拒绝后的返工走原接受记录，保留既有审批事实。[接受与返工](../../internal/service/riskremediation/acceptance.go)

## 部门统计

dispatch-statistics 的当前待办按责任人**现主部门**归集；历史派发按**派发时记录的部门**归集。先应用可见范围再计算工单数、风险数和逾期项。明细分页沿用汇总的部门、人员、分类与时间切面；无部门记录单独表示。调岗会移动当前待办，历史派发仍归原部门，二者不宜相加。[统计查询](../../internal/service/riskdispatch/dept_stats.go)
