# Phase6 — 风险闭环、可信底座与全站体验

本页保留阶段设计及其原排期。查基线的已实现能力、冻结组合与待验边界，见[现势控制台](../review/11-project-control.md)与[系统架构](../architecture/system-overview.md)。

> **近期计划（2026-11-22）**。人工漏洞整改（B2）第 1–3 项和第 4–5 项已分别通过隔离联合验收，并已合入主线。[开工计划](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/planning/phase6-b2-kickoff-plan.md#风险登记到全链验收)接续第 6–9 项，验登记、按漏洞和具名责任人派单、逐台复测和局部返工。[两张验收卡](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/planning/phase6-b2-acceptance-cards.md)用于对应的隔离验收。真实业务试用在最终入网后另批。 [编号索引](../planning/README.md#常见编号怎么读)

> **查具体设计（2026-11-14）**。[模块覆盖与变化](module-detail-index.md)按五个模块列出有哪些请求和返回字段、如何保存数据、谁能操作、失败怎样恢复、用什么页面和测试验证。范围含 44 个 P6 工作包（两项维护已交）、LS01–LS04 及为本地首版提前安排的工作。真实服务对应的字段、数据库升级步骤、接口文档及实测结果仍须在实施时逐项确认。 [开工交接说明](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase6/module-design-handoff.md)

> **首个正式版本**。在外部完成 Phase 6 本次已确认的业务功能和原前端需求，使用 mock 验收本期公司内网依赖并演练离线交付。获准进入目标内网后做 B0 预演，再按批准范围验证真实服务和开展业务试用，通过适用门禁后以本地账号密码正式首发（B4）。 [剩余开发顺序与验收](../planning/intranet-uaa-release-schedule.md#剩余开发顺序与验收) · [原工单 26 件](06-ticket-completeness.md#26件当前对账2026-11-14) · [前端逐页验收](frontend-page-family-detail.md) · [首版能做什么](first-usable-release-plan.md)

> **先做哪些基础工作**。B1 在外部单独验按配置接入外部服务（X01-B）和参考查询（X02-Q）。新增业务随批交付页面，本期确认的全站推广（U06）和配置工作区也在入网前验收。完整扩展宿主（X01-H）随其后续批次。 [基础版边界](../design/foundation-release-boundaries.md)

**跨服务调用（2026-11-13）**。CE01 可先整理接口，授权实现放在 P6.1。P6.1 的 CE02-S 复用 C03、C04、R01 和 X01-C，先交能供本批能力复用的同步调用入口。P6.3 的 CE02-D 只做本批所需的操作与处理阶段关联，并约定回执的含义。同批的 D12 让办理人从工单发起任务并看到结果，服务只写回获准的结果字段。D12 无需等待完整 I01。G06、U02 和 U07 各自完善规范、组件和验证。已有调用按 S/D/L 分批迁移，尚未开工。新增工作已在估算中扣除重叠部分。 [共同合同](../design/capability-invocation-contract.md) · [新增范围](../planning/capability-interconnect-supplement.md) · [估算明细](../planning/planning-scope-estimates.json)

[实施交接](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase6/implementation-handoff.md)保留首批如何拆 PR 和适用检查的参考。[系统讲解计划](../planning/system-understanding-and-delivery-plan.md)安排在交付小批补充操作示例和时间线。当前实施和验收状态以本页页首所引计划与记录为准。 [11 月 17 日合入记录](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/review/reports/audit-baseline-main-merge-2026-11-17.md)
> 2026-11-11 规划基线。Phase 5 已整合五仓主线，原整包前置、波次和 13–16 周估算由[总账](../planning/planning-backlog.md)替代。平台边界与产品前提见[演进设计](../design/platform-evolution.md)。

2026-11-20 的[设计审计](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/review/reports/phase6-detailed-design-audit-2026-11-20.md)列出人工整改前要补的功能。工单按创建时的规则运行，升级前已有的工单也要能安全查看或继续办理。提交整改结果时按项收证据，负责人复测时检查当前权限。[交付顺序](../planning/intranet-uaa-release-schedule.md)区分外部模拟验收、最后进入内网及实际启用。

## 1. 阶段目的

把专业工具已经发现的风险交给有权限的人定级、指定责任、开工单整改、复测并留下证据。若某项风险决定暂不修复，要经有资格的人批准接受。计划也会改善日常办理和配置页面，先让 AI 按权限查询，再由用户确认是否用它生成的草稿建单。开发继续使用模拟外部服务，接通真实服务时另做验证。

不建设SOC分析、资产权威、TIP、通用SOAR/工作流、模型部署或知识运营平台。已有供给类别确认存在，具体契约待核；本阶段数据只保留必要引用与有界快照。

## 2. 实施顺序与硬前置

| 波次 | 交付 | 必须先满足 |
|---|---|---|
| P6.0 | G01–G03/G07A、C01–C03、U01；最小模型/调用/X01合同及E01-UAA-C公共规则/合成矩阵 | 固定main基线、隔离环境和归属；真实值/批准不阻塞公共合同 |
| P6.1 | 按所需纵切交C04、D01–D04/D06、R01及UI样板；X01-C/B和X02-Q先交基础接缝，已确认的feed按实际提供方接入推进 | 当前启用能力的正确性/授权；不可丢消费者先有持久意图；不机械等待全X01/完整UAA-P/整个本波结案，条件路线P的完整投影仍须C04/X02-F |
| P6.2 | D07–D10风险核心、D15最小风险通知；A01只读NL | 发布快照、转换采集、新资源护栏、mock源/目录、可靠交接 |
| P6.3 | D05/D11/D12/D16、U03–U06、A02交互确认建单 | 对应Schema/权限/结果合同；不依赖完整通用Agent |
| P6.E | 度量与报表（工作包 D13，旧分段 R4）、事件协作（工作包 D14，旧分段 R5） | 风险核心与真实可证明指标；专业来源清楚 |

每批先验实际要开放的操作。比如用户提交一项整改且系统要发提醒，保存业务结果时也保存待发送记录。整次提交失败，两者都不生效。保存成功后即使服务重启，待发送记录仍可查并继续处理。涉及工单规则修改时，验证发布版本和当前操作权限。完整流程画布、全站页面和本期报表随对应工作包在入网前验收。让任务结果自动改工单前，先验原任务的有效结果和失败恢复（C03、R01）。

## 3. 现有段稿的当前用途

- [00流程v2](00-flow-engine-v2.md)：D01发布/快照/预检和D02转换合同为前置；完整向导/画布UX归U04。
- [01接入台账](01-r1-ingest-ledger.md)、[02评估处置](02-r2-assessment-treatment.md)、[03工单联动](03-r3-ticket-linkage.md)：D07–D10的业务详设。源稳定键与风险周期分开；通用风险按逐项结论关闭；漏洞整改按[漏洞与责任人](risk-module-detail.md#漏洞按责任人派单)派单并逐台复测，交接不可转走整组其它风险的复核权。
- [04统计](04-r4-metrics-reports.md)：D13以本平台生命周期口径和历史快照为边界，外部专业统计接入；通用DSL/BI方向由E04裁决。
- [05原启动批](05-launch-batch.md)：保留历史批准与细节来源，T1/Week0不再独立维护当前总估算。
- [06工单完善](06-ticket-completeness.md)保留 26 件设计与总账映射。已修事项作回归，旧工单完善批次 B1–B4 按当前依赖重排。近期发布验收点从[当前排期](../planning/intranet-uaa-release-schedule.md)查。
- [07来源索引](07-backlog-and-triggers.md)：历史触发/遗留来源，现行排期见总账和source-map，不再以“触发未到”无限悬挂。
- [08首页](08-home-workbench.md)：U01先修安全默认落点，U02样板与U06推广；全员首页不等于全员工单读权。
- [09类型策略](09-ticket-type-visibility.md)：D03详设；P1–P5的已决项以[决策登记](../planning/planning-decisions.json)为准，剩余合同在对应包实施前冻结，页面只挂GET/写挂按钮的规则优先，不能默增例外。

## 4. mock、外部契约与AI

**本地首发与仅 SSO（2026-11-26）**。独立模式长期保留本地登录、账号准入、角色、菜单及三层权限。E01-UAA-C 在 P6.0 先冻结公共管理权、稳定资源编码、数据属性规则和合成候选矩阵，只约束 D06/X01-C/X02-F 实际消费的身份授权部分。B4 本地核心稳定后，UAA 开发优先实施现有仅 SSO 计划，配合实际需要的 C04/C05 等本地授权与会话撤权出口。公司负责认证，Core 按批准的绑定准入已有本地账号并签发本地会话，角色、菜单和 L1/L2/L3 继续由应用管理。公司同意仅接认证后方可安排真实联调，首批启用须有获批试点，试点通过后再由所有者批准正式范围和窗口。 [仅 SSO 实施计划](../planning/uaa-sso-local-authorization-plan.md)

**完整 UAA 治理（B5）**。公司要求纳管或所有者另行批准时，才按需启动 P/R。E01-UAA-P 保留 P6.1 的技术归属，交公共治理端口、双模式正反例、最小治理 UI 和公开安装、切换、退出 runbook。完整投影和撤权验收取 C04 与 X02-F 的实际共享能力，认证、来源和前端准备可并行，完整 P 可独立于 U06 视觉迁移验收。E01-UAA-R 在 P 和真实测试条件就绪后联调，核实际映射与批准，交真实适配器、最小 UI 和安装、切换、退出演练。测试侧联调可先推进并据此生成影子报告，首次正式纳管先过 R.pre_apply 和 R 的其余激活门。历史补估 P25–39、R13–22 工程日保留原范围，P 含最小 UI、公开运维、CI 和质量，原 G03/G04 预算只计一次。 [完整治理真实条件](../planning/uaa-real-integration-conditions.md) · [估算注册表](../planning/uaa-implementation-estimate.json)

正式生产按运行模式核验适用生产证据。首发早于 P7 时前移适用的 G05/E09 硬项。 [总账发布证据门](../planning/planning-backlog.md#按运行模式检查的发布证据门)

HR、设备、漏扫/结论源、CMDB、消息、情报、模型、Agent、知识等按各自提供方合同接入，MCP 与 OAuth AS 按 MCP 合同实施及验收。各项按自身授权和联调条件放行，无须等待公司 SSO。合成数据覆盖正例、重复、乱序、撤权和失败，mock 继续用于开发、演示和回归。 [MCP 首批合同](../design/mcp-first-contract.md)

A01先查询已有受权工单/情报与后续风险，不执行自由SQL。A02仅当前真人交互确认后调用同一业务用例，确认绑定输入/版本/目标与幂等；后台委托、MCP写工具和计划任务等P7/I02/I03。模型仅已有API、内网只内部服务，详见[AI合同](../design/ai-capabilities.md)。

## 5. 验收出口与未决

核心合成旅程：发布A建单→发布B旧单仍按A；mock源重复/乱序/回归→风险评估→N:1工单→逐项结论/复测/接受→对账。无权/撤权、失败回滚、进程恢复和远端未知均有可解释结果。R4/R5和全站体验分别按包验收，不挪用核心绿色。

本阶段包含主仓与相关仓适用门禁，主仓make acceptance、迁移与UI角色旅程必需；mock、contract、real三层证据分列。指标分母/窗口/授权、可见性策略、UI代表样板、源字段与保留类别按总账窗口确认。全部条件项均有实施/决策/接入/退出去向，未定不替所有者虚构外部事实。

私有设备扩展（X03）在外部用合成模块验目录、状态和人工登录入口。首发获选的真实设备来源在获准入网后按实际使用范围验证，其他真实供给随相应后续批次。扩展、内网适配、工具链和 PG/Redis 候选升级见[规划收口](../planning/planning-closeout.md)。

E10在P6.1出口对风险Excel核已确认需求的实际触发/形态，对业务工单导入、跨指纹人工merge核条件候选范围；获准增量P6.E按子估算/子窗口交付。Excel条件未满足不等于取消已确认效果，旧触发不以D08/U03包名代销。最新逐项核对见[需求闭环审计](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/review/reports/pre-phase6-requirements-audit-2026-11-11.md)。

本阶段仅是[全项目新路线](../roadmap.md)的近期切片。原6–9及更远价值的承接、简化/替代、分期见[连续性审计](../planning/roadmap-capability-continuity.md)；完整删状态迁移CLI由D18/P7承接，不能以D01最小迁移冒称全覆盖。
