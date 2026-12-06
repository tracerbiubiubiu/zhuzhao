# 全项目规划入口

## 当前交付排期

Phase 6 的 22 项冻结范围、冻结后的修复和未覆盖环境见[项目控制台](../review/11-project-control.md)。准备内网预演、试用和本地账号首发时查[准入顺序](intranet-uaa-release-schedule.md)。后续 SSO 的接入条件与范围见[仅 SSO、本地授权计划](uaa-sso-local-authorization-plan.md)。

## 按工作包找合同与交接

[规划总账](planning-backlog.md)维护工作包、依赖和验收条件。[设计索引](../design/README.md)维护共同合同；查本版已实现的请求、数据与权限，从[模块索引](../modules/README.md)进入。原批次的交接和报价在其记录日期理解。

## 常见编号怎么读

B0–B4 标识交付出口，C、D、R、X 等前缀标识工作包。B2 是人工整改的业务出口；B02 等业务决策号的含义以[决策台账](planning-decisions.json)为准。工作包完成条件与部署授权分别登记。

## 日常阅读

- 查还缺什么输入及谁能决定，读[所有者议程](owner-decision-agenda.md)。
- 查历史范围是否有承接，读[范围核对](user-requirements-reconciliation.md)和[规划收口](planning-closeout.md)。
- 查长期预算及复算前提，读[派生排程](execution-schedule.md)与[首版净估册](local-core-release-estimate.json)。

## 机器事实的归属

总账、估算、排程模型与证据保留其受控 JSON。`make planning-check` 验证来源覆盖、证据哈希、负例、当前摘要和生成物一致性。日期化登记中的原路径按登记版本查阅；当前读者从[架构](../architecture/system-overview.md)和[控制台](../review/11-project-control.md)定位实现。

## 迁移与历史

历史报告与逐批排期可按[归档标签与恢复命令](../README.md#查阅历史过程文档)获取。仍被规划门禁读取的输入保留在工作树。
