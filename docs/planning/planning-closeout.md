# 全项目路线重规划、详设与交接状态

> **当前从哪里开工**。2026-11-21 已确认优先准备 B2。先弄清账号停用后旧凭据如何失效，接着核工单保存前如何检查当前权限，再准备一个整改人提交两项证据、一个负责人逐项复测的样例。实际开工和真实试用各有待确定的输入。下文保留 11 月 16 日及更早的规划账与交接背景。 [当前交付顺序](intranet-uaa-release-schedule.md) · [开工准备](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/planning/phase6-b2-kickoff-plan.md) · [实施状态](../review/11-project-control.md)

本轮F022后继：[模块合同与引用收口](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/review/reports/module-contract-alignment-2026-11-16.md)补五页同源引用、公开IAM/C05视图、push候选参考和逐包冻结责任。按常规短分支/PR验证集成；产品与真实接线未实现，净价仍只读唯一估算源。

> 当前规划状态（2026-11-16）：模块候选详设已按五稿交接，新增业务尚未实施；本轮补真实试用门、核心稳定出口、三项执行动作、兼容回归计价及首版本地机器投影。当前数字只读[净估册](local-core-release-estimate.json)和[派生排程](execution-schedule.md)；长期76父包、历史范围和本地首版不互相叠价。C05首版简化重放行为已确认，正式决策既有计数不变。

## 2026-11-13整会话补齐的现行读法

完整公开对话已回读：62条用户消息及本次明确目标，63来源/93核对点。之前“文档/窗口都有去向”并未兑现全部审计深度；[对账](user-requirements-reconciliation.md)记录六组真实缺口，不能继续使用旧整体完成表述。

本轮补全站27路由及真实Vue样板、18模块逐操作库存和三链Schema/SQL反例、Agent/skill/SOC可执行参考样例及官方MCP SDK互操作。独立交叉审查进一步发现并修正知识来源批准后失效、MCP登录桥最小同意UI归属、统一PR与旧直推条款冲突。它们是本轮设计/规则与参考模型的修正，产品共同runtime及真实企业组合仍未实现。

原71父包/13子出口保留为历史基线，当前正式范围为76父包、17子出口及6个LS附加子任务；净增CE52–80、LS34–56、六包复估净差16–24。完整数字与依赖只读[净估册](planning-scope-estimates.json)、[总账](planning-backlog.json)及[仓内派生排程](execution-schedule.md)，不再用旧未计价日窗。1席×5工程日/周是规划产能，T0未启动，没有严格日期承诺，真实provider等待另列。

本轮完成声明须以[六组闭环与证据](planning-closure.json)及独立终审为准；全门禁绿色后才提交。原文档批未启用分档；2026-11-16后继工程PR实现三档并以首次完整门禁验收，远端保护/发版/共享切换不由文档动作完成。mock、完整独立IAM、UAA私有adapter、专业供给优先、设备人工登录以及原测试先行原则继续有效。

**后继B09已确认**：当前权限有效的事件协调者确认来源陈旧并填写理由后可手工本地协作，自动依据旧状态派单暂停；不增加专业处置权。D14范围/估算/波次不变，当前只更新政策设计；来源见[后继索引](planning-followups.json)。

## 历史收口过程和成熟度快照

以下保留各时点原记录，旧“当前71包”“CE未计价”“未运行样例/全站未审”已由上述后继材料更新；其中未来业务实现、真实接入和逐包远期详设尚未完成的事实继续有效。历史独立检查结论不自动成为本轮准确输入的验收收据。

> **2026-11-13原话重核**：当前不能称所有要求已全部检查处理。[61条原始输入对账](user-requirements-reconciliation.md)统一先前32条窗口与后续补充；全站前端、逐操作能力库存、领域Agent/skill/SOC职责样例和CE准确合同仍有未完范围，CE及部分旧子范围未全估。旧“收口”仅指当时有界材料快照，不代表全部深研/最新范围完整排期/产品验收。

> **2026-11-13新增场景**：[能力互通/一致性增量](capability-interconnect-supplement.md)给最终愿景、三条代表链和5个待复估骨架。本文71包成熟度及原排期仍是补充前基线；新需求只完成合同骨架落档，准确schema/全能力库存/新增工程量未全冻结，不把“本轮收口”理解为场景收集终止。

> **2026-11-13所有者最新边界**：本次只落档并本地提交已讨论设计的阶段快照，仍有业务场景待所有者补充。参考排期的T0尚未启动；已确认的单席/每周5日仅为规划产能，不据此自动开始业务开发、共享环境切换或主线集成。本次提交不表示所有场景/未来详设已收齐或全部功能已获实施批准。


> **2026-11-12独立研究深度复核**：本页“收口”指规划材料交付，不代表所有关注点同等深入。[截至前32条的核验](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/review/reports/concern-depth-verification-2026-11-12.md)将65核对点判为51实质规划、10部分深入、4合理后置，列8组补研究；后续FD01/02/04/05已补候选证据，FD03/06/07/08仍按门深化，见[补研与新版排期](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/review/reports/near-term-research-and-schedule-2026-11-12.md)。当前71包、30详设候选/34边界项；A03与D13已复估，原26项已决方向未重开；当前追加UAA/双模式确认和后置政策窗见决策册。

日期：2026-11-11。本轮以原Phase6–9规划功能为基线，结合现有规模尽可能承接原业务价值、纠正问题设计，重规划全部后续路线并渐进融合新增能力；Phase6仅为近期切片。本文区分**本次审计工作的五步**与**产品P6–P10及更远的实施波次**，两者不互相冒充。范围、估算和状态权威分别在[工作总账](planning-backlog.json)、[设计深度](planning-design-status.json)、[所有者决策](planning-decisions.json)。

## 现在完成到哪里

- 已有产品：Phase1–5底座及F020分档门禁已在main，准确实现与缺陷看[控制台](../review/11-project-control.md)。AUTH-01/02/07等仍开放，规划修订不关闭产品问题。
- 已有设计：五模块候选详设、权限/互通接缝和代表参考已落档；44个P6父包及LS等仍按[模块索引](../phase6/module-detail-index.md)分清实施前准确API/DDL、真实配置与产品证据。
- 本次收口：B0/真实试用及核心稳定门、三项执行动作、兼容/UI/Q2计价对账、32 WBS/9目标的本地机器投影及现势漂移检查已补。当前净额只读[净估册](local-core-release-estimate.json)和[本地投影](execution-schedule.json#/local_core)，不叠加长期76包祖先原价。
- C05收窄行为已确认：重复K不执行、明确已存在/待核查，HMAC秘密比较后置，剩余工作6–10候选保持；实际消息、试用环境及业务验收证据仍pending，既有34正式决策/13组来源计数不变。未启动新业务实现或真实内网接管。

## 当前规划状态索引

本段从控制台移入，专门列待实现能力/设计和当前开放修复范围。代码实际存在与运行证据仍回到[能力控制台§1](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/review/11-project-control.md#1-模块--能力--状态矩阵核心)及§6。条目保留原范围和编号，移位不代表交付或删除；以下95–148等旧分配如出现，须按[当前计价对账](core-release-accounting-reconciliation-2026-11-16.md)及唯一净估读取，不叠加历史价。下表保留 11 月 16 日的分工和设计范围。下面标注后续已交付的修复；更多现状见[控制台 11 月 17 日存量前置修复](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/review/11-project-control.md#2026-11-17存量前置修复已合入main未部署)。

| 模块 | 能力 | 状态 | 关键代码位置 |
|------|------|------|-------------|
| **互通/消息/OBS/页面族接线** | DI/TxPlan/callback/任务卡、AL边界握手/来源、HTTP消息/站内独立切换、日志允许投影/审计归档、首页外八组页面卡与四张早门卡 | 📋 源映射设计候选；20个模块/消息shape与payload hash、UAA57/16参考复跑通过，非产品验收；净分配及全范围交叉核对已落档 | [互通施工](../phase6/interconnect-source-wiring.md)、[页面卡](../phase6/frontend-page-family-detail.md)、[早门卡](../phase6/early-disposition-cards.md)、[统一审计](../design/unified-observability-audit.md) |
| **表达式/文件准确接线** | C01固定AST/一次服务端显隐快照/输入隔离/旧配置扫描，C02同规引用/存量孤儿/删除保护/头像及上传世代；五仓CI源映射 | 📋 C01-01–10/C02-01–08/ENG-01–08为待实现预期，独立只读复核；不增加引用表/preview服务，不改业务/工作流/原排期 | [正确性与工程施工](../design/engineering-execution-design.md)、[详设状态](planning-design-status.json) |
| **权限首批收口** | A角色编辑、B有效来源/成员差量、C写方/策略pair/强审计/旧wire，以及任务维护资格/归因源映射；C05安全代际/单次写与原回执核查/claims与公共IAM形状候选 | 📋 未实现；A4–6/B4–7/C专用10–16/C05 6–10/任务4–7合IAM净28–46，已整合当前首版。公共参考143形状通过但非产品门禁；F017/F019政策已定，真实绑定/获选增强仍按原窗口 | [第一包](../phase6/iam-first-batch-design.md)、[底座](../phase6/foundation-iam-module-detail.md)、[集中议程](owner-decision-agenda.json) |
| **工单/风险/适配器准确接缝** | 旧响应兼容、候选选人/CC来源、合成风险序列与真实操作者建票；单装配/查询scope/UAA双模式、设备人工入口和单查询工具 | 📋 源映射候选/公共参考已补；TASK-D01/TICKET-D01及认证增强分期由F019确认，具体绑定/运行产品仍未验，不新增认证引擎或专业处置平台 | [工单](../phase6/ticket-module-detail.md)、[风险](../phase6/risk-module-detail.md)、[扩展](../phase6/extension-ai-module-detail.md)、[F019](planning-followups.json#F019-module-detail-owner-decisions) |
| **权限差距补齐计划** | AUTH-GAP-01–07：来源/撤权、共同入口、对象与集合、独立预期/有限解释、性能与多副本证据、固定窗口复评 | 📋 已分工/排窗口，未实施或实测补齐；多数为已有包验收细化，开工扣重拆子估；实际引擎PoC/迁移另估，不纳入首版前置 | [动作与边界](../design/authorization-model-and-engine-choice.md#8-差距补齐动作与实施计划所有者要求落档)、[底座§3.7](../phase6/foundation-iam-module-detail.md#37-差距补齐的最小验收组织)、[总账](planning-backlog.json) |
| **权限模型与复用选择** | 区分RBAC/ABAC/ReBAC/PBAC和三层检查；现有Casbin、策略/关系引擎、Redmine/Backstage等实践比较 | 📋 官方资料与现状设计复评；首版继续既有机制的建议，外置候选未在项目运行验证。AUTH 和 RECHECK 的未关闭项以控制台当前记录为准 | [选型复评](../design/authorization-model-and-engine-choice.md)、[底座§3.6](../phase6/foundation-iam-module-detail.md#36-模型复用与引擎选择边界) |
| **权限层级场景合同** | 组织树/单父角色链/菜单导航/数据范围、多组织任职、来源/生命周期的HIER-01–12 | 📋 设计及P6.1实施归属已补；场景未全部实现/验收，HIER-D01整子树暂停已确认、待实施，原缺陷开放 | [层级合同](../design/rbac-inheritance-and-cascade.md#8-层级关系场景合同与实施归属2026-11-15候选)、[底座§3.5](../phase6/foundation-iam-module-detail.md#35-层级组合的首版出口与分工) |
| **授权编辑与资源边界后继** | 直接/有效角色分轨、编辑目标/加载状态、任职属性往返、对象退役/关联检查顺序 | RECHECK-01/02/03 的角色来源、编辑目标与任职属性修复于 11 月 17 日合入 main，未部署。RECHECK-05 的附件关联检查顺序于 11 月 19 日合入。RECHECK-04 的旧头像归属继续随 C02/C04 跟踪。 | [第二轮报告](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/review/reports/permission-boundary-recheck-2026-11-15.md)、[底座§3.4](../phase6/foundation-iam-module-detail.md#34-授权编辑的来源与往返第二轮现状复验) |
| **核心交互接缝** | HTTP/内部/任务/事件同领域用例；执行请求/事实ACK/结果/送达/授权查询分工；审计与私有合同 | 📋 总体方向保留，C03/R01/CE首版切片及消息/扩展仍待实施；本轮反例与设计纠正不等于可用产品 | [核心专项](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/review/reports/core-interaction-architecture-review-2026-11-15.md)、[共同合同§2](../design/capability-invocation-contract.md#2-一个逻辑通道三种执行方式) |
| **权限专项与当前债务** | 本地IAM/三源角色、组织赋角、工单外围读取、任务维护职责/归因；对照统一调用及UAA计划 | 🔶 原专项保留修前证据。已合入的窄修、实开入口仍需验证的权限及正式启用前置以当前债务台账为准 | [专项报告](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/review/reports/authorization-design-implementation-review-2026-11-15.md) · [当前债务](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/review/11-project-control.md#6-当前健康状态遗留问题追踪) |
| **Phase6模块详设** | 六边、五个模块的typed DTO/逻辑DDL、状态/当前权限、异常恢复、薄UI/TDD；44父包及LS01–04映射 | 📋 详细候选已落档并交叉审查；准确OpenAPI/迁移/真实映射/产品验收按实施批交付，新业务未开发；Git/运行状态不由文档自述代验 | [详设入口](../phase6/module-detail-index.md)、[机器成熟度](planning-design-status.json)、[原模块交接](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase6/module-design-handoff.md) |
| **首个核心可用版** | 风险→工单→TR→AL及变化后继/消息；本地三层权限与公共身份接缝；旧adapter×新core合同回归 | 📋 本地账密首发，核心稳定后优先仅 SSO；完整纳管按条件另立项。当前候选按审计复算后的现行排期，97–151日为原工作量底稿。实际业务、消息和生产门仍待验 | [首版计划](../phase6/first-usable-release-plan.md) · [现行排期](intranet-uaa-release-schedule.md#2-最早与保守排期) · [目标JSON](first-usable-release-target.json) |
| **基础版与逐期演进** | 隔离入网预演；完整基础扩展版及参考私有应用；常见业务先交，完整治理与规模增强按实际启用 | 📋 隔离入网预演按目标窗口安排，完整基础扩展版独立后排。下一研发交付为人工风险整改 | [基础边界](../design/foundation-release-boundaries.md) · [现行排期](intranet-uaa-release-schedule.md#1-接下来怎么做) |
| **统一日志与可信业务审计** | 既有slog/HTTP审计/业务事实复用；补可信上下文、敏感值、跨入口审计与跨仓可靠关联、受权查询和保留 | 📋 F006新增设计；OBS01/P6.0、OBS02/P6.1、OBS03/P7，新增净价与旧C04/R01/I03/UAA扣重；运行机制尚未改造；业务历史/专门审计职责分开已确认，两操作本地写失败回滚已确认、待实现 | [统一合同](../design/unified-observability-audit.md)、[公约§6](../standards.md#6-可观测性)、[后继索引](planning-followups.json) |
| **公开展示与新场景续源** | 五仓中英README、合成截图、贡献/问题/PR入口；F004五组和Q01–Q06方向后继明确确认 | 📋 文档/社区资产已本地验证；真实在线演示/品牌/远端元数据待发布准备，业务方向不等于配置/新增净估/实现完成 | [展示方案](../guides/open-source-presentation.md)、[新场景](../design/ticket-operations-supplement.md)、[后继索引](planning-followups.json) |
| **关注点研究深度** | 原62用户消息＋1目标→93核对，后继3条续源；全站、逐操作、Agent/skill/SOC/MCP及本轮跨步骤复验 | 📋 有界设计审计及逐点复核；F006已确认11组方向，Q07–Q13与生产实参按窗口绑定，未来业务/真实接入仍按包验收 | [当前复验](conversation-reaudit.md)、[固定对账](user-requirements-reconciliation.md)、[研究后继](research-supplement-status.json) |
| **全项目路线重规划/详设** | 当前76父包/17子出口、原511来源及新增范围；CE/LS/复估扣重后完整相对排程 | 📋 T0未启动；详设深度分列，远期准确API/DDL逐包冻结；B08/UAA-P01待具体启用场景确认；B09人工协作政策已确认待D14实施 | [收口](planning-closeout.md)、[净估](planning-scope-estimates.json)、[排期](execution-schedule.md) |
| **全能力互通/统一调用** | 同一能力所有入口进同一应用用例；库存/精确Schema、授权/幂等/receipt、源水位/订阅/预算/恢复与最小UI | 📋 设计与参考模型已验证；158候选共同runtime仍未实现，三链各有真实出口 | [能力合同](../design/capability-invocation-contract.md)、[三链详设](../design/capability-interconnect-detail.md)、[库存](../design/capability-operation-catalog.md) |
| **生态一致性** | 代码/命名/目录/文档/API/消息/流程/视觉矩阵，明确允许差异、权威源与机械/真实验证；新增能力最小UI同批 | 📋 共同合同已落档；G06 bundle/formatter、全站token推广和跨入口真实旅程未实施，不以规则文档代替精致度验收 | [一致性合同](../design/ecosystem-consistency-contract.md)、[工程治理](../design/engineering-governance.md) |
| **单维护者质量闭环** | 原测试先行/变异/真实门禁，短卡、原话动作证据与独立审查；planning-check本地/CI接线 | 📋 脚本有有效红绿及反例；当前完整门禁通过，远端required checks待配置；分档已由F020交付，G01–G06其他机制仍按包实施 | [standards §11](../standards.md#11-开发工作流先框架--先测试--分批实现)、[闭环册](planning-closure.json) |
| **公司UAA接入** | 已有JWT/RT、本地三层鉴权、停用/会话吊销；尚无SSOProvider、企业三路MQ/投影或完整来源撤权 | 📋 B4 后优先仅 SSO、本地授权，独立净估和真实条件待核。纳管 P/R 按公司要求或所有者另行批准后启动，保留完整 B5 门 | [现行 UAA 合同](../design/uaa-governance-integration.md) · [仅 SSO 实施任务](uaa-sso-local-authorization-plan.md) |
| **后续重规划** | 五仓工程/目录/模块、专业供给、AI双轨、全站及遗留处置 | 📋 当前76包路线与分层设计；业务实现/全站改造/真实提供方另验 | [路线](../roadmap.md)、[总账](planning-backlog.md)、[对账](user-requirements-reconciliation.md) |
| **跨环境配置晋级** | 已发布工单类型、流程、字段和模板的配置包，含审批绑定、版本化发布和补偿 | 提案，未实施。原件 7 登记保留为重规划输入，确认实施后在首次生产配置晋级前验收 | [配置晋级方案](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/proposal/config-promotion.md)、[件 7](../phase6/06-ticket-completeness.md#37-件-7-类型定义包导入导出) |

## 各Phase和模块细化到哪里

本次已有全路线来源承接与模块定向审计，并对近期关键模块补充实现相关细节，不只有大方向；这不代表全模块全部操作和全站状态已检查完。**原Phase分模块稿没有全部逐篇重写**：保留为设计来源，现行阶段README、共同合同与总账说明适用/替代关系。下表只是[设计深度机器表](planning-design-status.json)原71包的按Phase投影，不新增状态权威，也不把局部深入自动升级为整包详设。

| 原71包投影 | 包数 | 详设候选 | 组件合同/代表原型 | 逐页范围 | 边界/处置合同 |
|---|---:|---:|---:|---:|---:|
| P6（含P6.E） | 42 | 28 | 5 | 2 | 7 |
| P7 | 16 | 2 | 0 | 0 | 14 |
| P8 | 8 | 0 | 0 | 0 | 8 |
| P9 | 4 | 0 | 0 | 0 | 4 |
| P10 | 1 | 0 | 0 | 0 | 1 |
| 合计 | 71 | 30 | 5 | 2 | 34 |

新增CE01–CE05仍在[互通增量册](capability-interconnect-supplement.md)单列为合同骨架/未计价，不并入原71成熟度。G07A/B的本地版本维护验证是实现状态的单独覆盖，不表示业务波次已开工。

可以直接阅读的“有细节”例子：

- [业务生命周期](../design/business-lifecycle-contracts.md)：草稿/发布/实例字段、定义version/hash、候选plan/apply接口、CAS/409/幂等及同事务审计；类型查看范围、参与/CC、受限派单；HR离职/撤部；风险指纹/周期、状态机、锁内防重和N:1逐项结论。
- [工程施工](../design/engineering-execution-design.md)与[跨仓执行](../design/cross-repo-execution-contract.md)：首批切片、事务/锁序、文件引用绑定/GC互斥、claim/lease/fence、running/unknown/receipt及提交断链/重复结果等反例。
- [调度恢复](../design/schedule-recovery-policy.md)：三种错失策略、表单字段、episode/queued期限、开始速率、超限hold及恢复例；具体数值仍为候选，不是批准的SLA。D12/I03有专项细节，但整包仍按机器表的边界成熟度处理。
- [扩展兼容](../design/extension-compatibility.md)、[UAA双模式](../design/uaa-governance-integration.md)、[MCP首批](../design/mcp-first-contract.md)：manifest/来源/受控路由与兼容、登录条件校验/三feed/撤权收敛及切换、首批工具/schema与身份时序；不代表准确接口和真实提供方已经验收。
- UI[施工合同](../../../zhuzhao-ui/docs/design/frontend-implementation-contract.md)及[页面清单](../../../zhuzhao-ui/docs/design/frontend-pages.json)：组件/旅程、六视图离线代表原型与27页迁移范围；U04/U06仍主要是逐页范围，不是全站Vue成品。

P8/P9等后包的具体框架、状态存储、提供方接口、复杂协同schema以及各包完整DTO/DDL/测试与代码切片，仍按各自开工窗口细化。原规划承接有[511条来源处置](planning-source-map.json)、[169条功能来源原子](roadmap-capability-continuity.json)及[71包总账](planning-backlog.json)三层追溯；条目有复述/交叉，不是同数独立功能，也不能据此宣称所有旧原文/端点都已等深详审。

每个模块/切片编码前须回读其原Phase来源和现行后继，核清本批范围及必要前置，冻结对应业务/接口/迁移/权限和测试预期，再按[standards §11](../standards.md#11-开发工作流先框架--先测试--分批实现)全量测试先行、跑红、实现到绿。尚未定的业务分支继续按窗口确认；“已进总账/有详设候选”不能代替此开工出口。

## 单维护者质量建议怎样承接

2026-11-13讨论中需要长期执行的内容已归回[standards §11](../standards.md#11-开发工作流先框架--先测试--分批实现)、[工程治理](../design/engineering-governance.md#单维护者的最小质量闭环)、工程施工G04及[三节短审阅卡](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase6/implementation-handoff.md#单维护者短审阅卡)，UI测试指南回链同一规则。测试先行、权限负例、回归/并发变异、真实栈、全绿交付和准确候选/失败披露全部保留；只补单人AI协作的证据和阅读方式，不以更多报告增加owner负担。

原71包的范围/估算/依赖、CE五项增量未计价状态及T0未启动边界保持。原文档同步未启用required checks和分档；三档由F020后继工程PR实现，远端保护仍归G02；高风险定向人工技术复核为建议，不增加所有PR的第二位批准人。

## 已确定的原则与本轮新确认

平台聚焦数据聚合与安全全生命周期；不替代已有SOC/SIEM、SOAR、CMDB、情报、企业Agent/知识系统。保留大量mock，调用已有模型API，内网仅内部模型，支持外部Agent接入及本平台有限领域Agent。内部业务/SDK/字段通过独立私有扩展/connector接入，核心维护稳定公共能力。

本轮所有者另已确认：设备是异构无SSO，首期目录/状态/人工登录入口；取消公司旧组件版本对齐，可自行打包升级；当前未正式部署，允许协调替换旧合同，不设六个月保留；五仓统一PR，检查通过后单维护者可自行合入。确认的是方向/策略，本次未改远端保护、运行组件、账号或生产代码。

## 需要所有者参与的时点

[决策册](planning-decisions.json)是当前状态唯一入口，保留推荐、备选、未决安全边界与截止。当前34项中32项方向已确认（新增O13/O14为所有者本次明确方向），B08一项待绑定，UAA-P01一项先核提供方约束再审具体业务取舍；均按明确窗口推进，不阻塞无关独立/mock工作。技术锁序、DTO命名、文件模板和实测参数由实现者按合同评审，不要求所有者逐字段决策。

- **已确认，不再重问**：文件默认追加/主动删除，本地事务与独立后继边界，定时任务按任务选择错失策略、超限暂停保留；新类型仅相关人员/旧类型继承、合法CC读评论、普通all-scope不越过类型范围、独立授权管理参与人/抄送。设备、mock、模型和专业供给等原则见上节及O项。
- **B05职责方案已确认**：虚拟风险组获授权管理成员可录入/管理职责范围内风险，并向配置好的部门/工单类型派整改票，不额外要求通用建单权；只读不能派单。攻击/应急事件接SOC、按事件职责另行授权。风险权限码/领域桥仍待实施，实际名单与目标映射在启用前验证。
- **B06/B07默认策略已确认**：离职先安全禁用，再按已批准继任映射逐项复验并自动交接；无映射或无法合法直接转的保留待交接。撤部已有批准接管部门时，先预览虚拟组/在途/live权限影响，确认plan后批量交接；历史不重写，不复制原部门角色。实际映射/plan与自动处置尚未实施。
- **首页方向UX01/UX02已确认**：默认单侧栏+身份顶栏、页签/页脚不默认占首屏；首页当前处理/明确复核责任，同票去重，发起/CC不自动待办，任务/消息按权限保留，全局态势另设受权视图。先修入口、再普通责任、R3同批接复核；尚未实施，不等于所有页面已验收或旧布局退出细节已定。
- **UX03已确认**：情报左右主从、点历史仅回填、明确点击后重查；首期用户隔离本机元数据，结果显示本次时间而非历史快照。跨端历史在TI接入窗口评审，不成为首期硬前置；真实Provider、并发与页面验证留U05实施。
- **后续启用窗口**：B08冻结首条真实风险通知的级别映射/组织锚点/频次等配置，已确认的高级别上溯抄送不重问；ENG-D01b已确认分档门禁，F020工程PR同步五仓规则与分类/汇总并首次完整验证后启用，不代表G03其余切片完成；P-RESOURCE规划产能已确认，实际开工时记录T0，不再重复询问已确认投入原则。

P-RESOURCE已于2026-11-13确认单席/每周5日及尽快的相对排期；B08仍待真实配置；另有UAA-P01在提供方约束明确后审企业激活业务政策。A04/A07持续grant/预算、真实提供方接口和生产保留/RPO等列在对应后包冻结窗口，不能把尚无真实场景的参数硬凑成当前已批准值。存在必须owner选择的分支时，只停相关承诺；其它设计和交叉检查可继续。

## 本批可直接审阅的材料

- [工程施工](../design/engineering-execution-design.md)和[可靠执行](../design/cross-repo-execution-contract.md)：worktree/PR/组合CI、测试/fuzz、公式/对象、事务/撤权、任务/时隙/receipt/恢复。
- [业务生命周期](../design/business-lifecycle-contracts.md)：发布/实例版本、字段资格、可见性、HR/风险与N:1、通知和B01–B08。
- [扩展兼容](../design/extension-compatibility.md)、[内网适配](../design/intranet-adapter-migration.md)：核心一次性接缝、私有仓隔离、稳定合同、身份与水位、影子切换/回退。
- [设备薄模块](../design/device-module-contract.md)与[版本现代化](../design/dependency-modernization.md)：已按新增要求纳入X03/G07A/G07B。
- [AI调用](../design/ai-invocation-contract.md)：A01查询/A02确认建单与后续有界运行边界。
- UI仓[施工合同](../../../zhuzhao-ui/docs/design/frontend-implementation-contract.md)、[原型说明](../../../zhuzhao-ui/docs/design/prototypes/README.md)、[六视图原型](../../../zhuzhao-ui/docs/design/prototypes/lifecycle-workspace.html)。原型是本地合成示例，尚未接Vue/真实API。

## 交付边界

本批受控变更只有Markdown/规划JSON/离线HTML。原五仓main与共享开发运行服务未因规划修改；独立规划分支未推送、未合main。第一轮旧实现完整回归及本批静态/离线检查分开记录在[初轮报告](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/review/reports/pre-phase6-replanning-2026-11-11.md)与[详设增量复核](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/review/reports/pre-phase6-design-deepening-2026-11-11.md)。没有真实接口、视觉/业务策略确认或生产门禁证据的部分保留待验，不以原253验收代替。

同日需求回查见[逐项需求闭环审计](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/review/reports/pre-phase6-requirements-audit-2026-11-11.md)：已纠正包装器现态、补G06语言profile、AL导入具体反例、E10三项旧挂账限时处置，并保留已确认的高级别上溯抄送。原三项用户可见语义现已确认；B/UX等仍按决策登记等待相应选择，本轮材料交付与自审收口，未来功能/真实验证状态不因此改变。

## 日期化讨论与确认记录

下方保留各日期的讨论/补估过程；其中“资源未绑定”“P/R未计价”等仅指当时快照。当前产能/实际T0、UAA补估和互通未估范围分别回到上方摘要、排程/估算注册表及增量册，不从旧段推导现状。

### 最新确认与交接边界

- 调度三策略与超限余项的方向已确认，详细预算、时隙和恢复合同见[调度恢复详设](../design/schedule-recovery-policy.md)；C03近期基础与I03/P7完整恢复分别交付，未实现的控件不伪装成可保存功能。
- B03/B04已经同步到类型过滤器、参与/CC管理写入口及决策登记；不用is_sensitive或新增通用权限引擎解决。B05职责方案已确认；组织角色生命周期的实际缺口仍列入C04/D06，不称已修复或已经赋角。
- 首批PR切片、P6.0模型/工具/身份/扩展合同冻结以及适用门禁见[实施交接候选](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase6/implementation-handoff.md)。这份切片是可评审方案，未启动功能实现、未修改远端保护，也未豁免现行门禁。
- 历史问答和早期报告保留其时点；其中“当前三个策略待答”等字样已被本页和决策登记替代，不能据旧快照重复请求已确认事项。

最终候选的五仓完整验证已补齐，具体命令、分母、skip、准备及清理失败链见[需求审计§6](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/review/reports/pre-phase6-requirements-audit-2026-11-11.md#6-固定候选的完整运行验证回填)。原6–9功能承接/新增融合已单列[连续性审计](roadmap-capability-continuity.md)与[全项目路线](../roadmap.md)，不以近期Phase6交接替代。

## 全项目范围校准

所有者补充已记录O10：尽可能承接而非照搬旧设计，以适合现有规模的渐进优化扩展推进。169条来源原子复核补四个有限增量U08/I05/D17/D18，并具体化I01/I02/I03、R03、E04/E06、R02/R05等效果；原条件提案保留价值/替代/退出判断，不自动全部必做。当前71包/511来源及完整包/子出口依赖，成熟度30详设候选+5组件原型+2页范围+34边界/处置，仍不等于未来API全冻结或功能实现。

### 2026-11-12：交接默认值的决策准备

B06/B07原候选已获所有者明确确认：批准继任映射后自动逐项交接；撤部预览确认plan后批量接管。B07采用批准接管目标优先，最近祖先仅作可审候选。DTO/锁/批次/重试/epoch、映射存储和具体名单留实施或配置窗口，不逐字段请求拍板；确认默认方向不等于批准每一次实际plan。

### 2026-11-12：首页方向确认

所有者询问建议后，对UX01/UX02两项明确推荐回复“可以”。已确认默认单侧栏+身份顶栏，以及甲处理/乙复核时的当前责任口径；不能只按assigned_to漏掉复核人，也不能将管理员可操作范围、发起或抄送关系当作当前待办。U01先入口，U02先普通处理，D10/R3上线同批接领域复核分支，计数/列表/角标同源去重；不为统计自动改派，不另建通用待办引擎。当前离线样板只演示普通处理，未实现后端统计或复核投影。当次确认仅限UX01/UX02；UX03随后另行确认，所有页面实施/旧布局退出细节未因此获批。

### 2026-11-12：候选交付与后续参与边界

**UAA追加前的历史收口记录**：当时的有界复核再次核对原始工程/目录、架构/adapter、版本、原路线承接、AI/流程及全站范围，未发现必须在本轮继续补做且不依赖owner的实质规划缺口；只同步旧首页入口、控制台包数与I03粗估。本轮交付对象是审计/全路线/详设候选及实施交接材料，已完成当前必须确认的业务默认与样板方向回填；不追加整体审批或提前拍全部参数的门槛。UX01–03及B01–07已确认，增量复核未新增实施范围，保留现有粗估和依赖；B08与P-RESOURCE继续按真实通知/实施启动窗口处理。材料交付不代表全部未来设计已冻结或功能已实现。准确后期API/schema/provider深化已排窗口，不把其未提前写完误报成本轮缺项，也不把原型当作已实现功能。

### 2026-11-12：风险组职责确认

所有者明确采用B05自包含职责方案，解除风险组录入/管理/受限派单及SOC事件分工的方向待决。原R1单条/批量资源范围、R3业务创建人与真实操作者审计、共享建单校验均保留；不新增权限码或另立一套派单角色，也不扩大为任意类型/组织建单。现有org_roles可复用，风险权限/路由本身仍为计划能力。该确认未增加原候选范围，现有依赖/粗估不变；具体角色名单/目标映射与撤权反例在D03/C04/D06相应启用窗口验证。

### 2026-11-12：情报与组织交接确认后的收口

UX03、B06、B07均按明确自包含问题得到所有者确认，决策计数为26已确认/2后置待决。U05已选左右栏和显式重查，D06已选批准映射自动交接/确认撤部plan批量接管；验收措辞与设计状态同步，不新增整包依赖或上调原范围估算。最终交付仍是本轮规划材料，后期详设/真实接入/功能实现与启动日历分别按总账窗口推进。完整证据和本轮交付判定见需求审计后续收口节。

## 2026-11-12新版排期交付

[新旧对照](roadmap-change-comparison-2026-11-12.md)先说明八项主要变化，再读[执行排期](execution-schedule.md)的13个发布切片与首批顺序。四组补研究有新增证据，另四组有明确开工门，不能将有排期等同已研究。完整包和指定子出口分别验收，避免虚设检查或整宿主阻塞风险；A03为9–14日、D13为4–7日，U06仍待实际逐页基线复估。未启动业务实现，未推送/合main。

首组真实前端基线已补24张合格图，FD07仍部分；发现BL-FE-003并纳入U02早期修复，U02复估4–6日。实际错误/重试/依赖限制与全站剩余见[首组报告](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/review/reports/frontend-first-baseline-2026-11-12.md)。


## 2026-11-12开工前维护承接

上面的“仅规划材料”描述保持其原收口时点。随后所有者将G07A/G07B前置，五仓版本维护已在独立候选分支本地实现并通过完整门禁/数据恢复验证，尚未推送合main或切换共享环境；见[维护记录](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/review/reports/version-modernization-2026-11-12.md)。业务功能、剩余后期详设与真实提供方门仍按原窗口，不据此次SDK/组件升级代销。
## 企业UAA条件重核追加（2026-11-12，补估前记录）

原候选收口后，所有者再次明确首次内网接入公司UAA。本轮仅本地核对指南，新增[去敏接入合同](../design/uaa-governance-integration.md)，修正旧17号/§24/§30中零影响、数据权限全自管、配置即用和永久最后授权等结论；不是重做全部业务路线。

E01下具名C/P/R：P6.0公共管理权/编码/撤权合同门，P6.1公共实现和合成验证，P6.1起真实接入及企业模式首次正式激活硬门。71父包/13切片保持；C新增2–3工日，P/R尚未计价，需按真实契约与D06/X01/X02拆重复估；不再把泛E01的3–6日称为完整UAA工作量。已确认的mock、专业供给优先及设备人工入口保持。

本批没有改业务代码/配置/依赖/迁移，未执行真实UAA或新增业务全量验收，当前不能声称企业模式已可用。公司原文、内部地址、人员和真实标识不入受控文档；只公开必要的通用设计与合成合同。后续未决项已有C/P/R截止，不以有排期代替全部详设已冻结。

## UAA与双模式全路线再审（2026-11-12，补估前记录）

[本轮报告](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/review/reports/uaa-dual-mode-roadmap-review-2026-11-12.md)区分UAA前基线与最近双模式候选，复核71包/511来源映射、13发布切片、原能力连续性及跨授权/AI/扩展/前端/运维接缝，修订8组冲突/遗漏。这里只收口规划一致性，不把准确schema、企业政策、实际接入或生产验收当作已完成。

现在无需再确认已明确原则；实际开工前绑定P-RESOURCE的投入/T0及首发模式/企业激活窗口，首条真实风险通知前绑定B08。UAA-P01在企业激活前，由实施方先核公司要求，再给接管范围、断网可用性/新鲜度和应急/退出具体方案确认；技术字段、SDK、协议与消息格式不逐项交给所有者选择。

独立产品不等企业R，企业R也不能替代任何模式的公共生产硬门；P/R包括最小双模式前端和运维接线，不等待U06全站视觉。新增共享范围在C出口扣重复估，P/R未计价、日历未绑定，不能据旧切片区间给完整总工期。FD03/06/07/08等后续深化仍按原门推进。

## UAA补估与更新排期（2026-11-12）

本轮按[唯一估算注册表](uaa-implementation-estimate.json)冻结C2–3、P25–39、R13–22工程日，见[分解与口径](uaa-implementation-estimate.md)。原71父包预算273–468保持，G07历史开发8–14不再派单；剩余69包265–454加C/P为292–496，加条件R为305–518；维护PR/CI/main收尾容量预留1–2单列，分别293–498/306–520。此处是有限基线工程量，既有非UAA范围资格条件继续披露，不冒充无限provider总价。

[完整排期](execution-schedule.md)及JSON以规范快照a8aa0e3只读生成，主参考1有效席位×每周5工程日，另给2个真可独立交付席位情景；资源/T0问答尚未绑定，不直接给真实日期承诺。P完成依X02-F以兑现共享收件/ACK/回放扣重，准备可先行；G03先交框架，不等未来P用例产生逻辑环。

[真实条件册](uaa-real-integration-conditions.json)列11项条件及三个具体确认场景，分测试进入、项目内影子/制品产出、正式apply前检查和切换后收口；实际批准不能反作生成差异报告的前置。应急和失联政策倾向尚未批准，估算不构成业务授权，外部等待分阶段登记。

## 单席相对排期口径确认（2026-11-13）

所有者已确认按1个有效研发席位、每周5工程日，尽快启动且无需严格截止。实际开工日记T0；[更新排期](execution-schedule.md)给全部13切片的相对日/周和逐项工序，2席位仅作可独立交付条件下的对照。此前“P-RESOURCE待绑定”的段落保留讨论时点，当前不再把日期问答当阻塞项，也不因此批准全部远期功能或生产激活。

当前只剩B08实际通知配置和UAA-P01的后置具体业务场景；UAA接管差异需R内先生成报告再批准，失联/应急政策在公司要求核验后按具体动作和期限确认。冻结工程价C/P/R为2–3/25–39/13–22，无业务门禁或真实验收完成声明。


### 2026-11-16整理前的规划页头记录

以下为旧时点摘要，现行状态以上方为准。

> **2026-11-15 F019补充确认**：三项模块政策已明确：人工维护独立授权且临时覆盖受控、旧inherit也统一新增CC管理而保留合法旧关系、认证基础先行/增强按需后置。来源归[后继F019](planning-followups.json#F019-module-detail-owner-decisions)，本批待答归零；真实参数/获选增强和实现验收仍开放，不增加父包/价/DAG或开发发布许可。

> **2026-11-14模块详设后继**：[模块入口](../phase6/module-detail-index.md)覆盖44个P6父包（两项已交维护）、LS01–LS04及首版本地必要子出口。五份合同补typed DTO、逻辑DDL、状态/事务、三层权限、异常恢复、薄UI和具名TDD，另补无工单AL只读后继的参考Schema。候选成熟度已回填[机器表](planning-design-status.json)；下方各历史快照的30/38包和“模块仍待展开”不代表本批最新成熟度。没有新业务实现、迁移或报价/日历承诺；真实配置和实际产品证据仍按窗口交付。

> **2026-11-14 F014 本轮复核与主线同步**：[关键模块与阶段复核](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/review/reports/plan-mainline-readiness-2026-11-14.md)未发现阻塞级遗漏或实质阶段冲突；待确认留逐模块详设。所有者明确批准五仓规划＋此前已验证升级一起经PR合main，实际集成及CI以各PR/准确提交记录为准。排期仅作可调整参考；未启动新业务开发、部署或共享栈切换。

> **本日收尾**：[七条输入对账](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/review/reports/daily-closeout-2026-11-14.md)记录F008–F012及最新公开发布/清理授权；[模块入口](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase6/module-design-handoff.md)已补六边和权限/UAA首包。后继F013补本地正式许可与质量优先净估。现在转按模块详设，不把交接清单说成全部准确DTO/DDL已完成；先前草稿PR状态保留时点，后继F014已批准主线同步；准确合入以PR记录为准，仍非产品部署。

> **F013当前首版出口**：公司允许本地账号先正式运行，质量/实际可用优先。先交核心业务联动、完整本地三层权限及UAA-C接缝，完整UAA P/R随后；消息真实HTTP仍在核心。[阶梯](../phase6/first-usable-release-plan.md)、[首版净估候选](local-core-release-estimate.json)及[变化对照](core-release-change-comparison.md)取代原固定2月1日/1月11和18日读法，1月试用仅争取窗口。旧76包长期排程不自动变成首版DAG，真实条件及T0未定。

> **2026-11-14基础先行调整**：先读[基础版与各期边界](../design/foundation-release-boundaries.md)。B0可先用现有底座入网开发试验；B1交最小本地业务与真实扩展接缝。已拆X01-B/后继H、解开只读Q与完整feed/HR前置、把完整UAA公共实现移出公共参考的首批优先链。保留真实激活门及数据/安全/测试义务；新范围未实现，长程总价不等于基础版价。具体变更及验证见[本轮报告](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/review/reports/foundation-boundaries-2026-11-14.md)。

> **F006当前边界**：所有者已明确确认F004五组及Q01–Q06六组方向，实际配置和新增净估继续按具名窗口处理。UAA先以[离线公共mock](../design/examples/uaa-reference-mock/README.md)承接，真实企业材料留内网；[统一日志审计](../design/unified-observability-audit.md)补分期和扣重。原已计价排程是有界基线，不自动包干新范围；五仓README/社区资产已本地验证，测试栈可重建，品牌/托管/发布及产品实施仍分列。

> **来源与复核截止**：[全会话再审](conversation-reaudit.md)保留65条/93点截止，后继确认见[续源索引](planning-followups.json)；[决策议程](owner-decision-agenda.md)现将Q01–Q06已定方向与Q07–Q13实际输入窗分列。旧U63及下列历史记录保留时点，不倒写新批准。E10调查前移P6.1、获选功能P6.E另估；参考模型红绿不表示平台业务已接线。


### 2026-11-16整理前的完成度快照

以下为原71包口径的旧摘要，不作为当前状态或报价。

#### 现在完成到哪里（旧时点）

本轮目标是审计现有五仓、修订全项目路线并交付设计/排期/交接材料；已有材料和交叉自审是有界快照，仍有[未完审计与补估](user-requirements-reconciliation.md#3-仍然保留的工作不与本轮设计审计混为一谈)。默认壳层、首页责任口径、情报历史交互及风险组/离职/撤部默认策略均已获所有者明确确认。后期准确API/schema、真实提供方与实施验证按逐包窗口深化，不把这些未来实施工作冒称已完成；也不将本轮规划材料交付等同所有者批准全部未来功能或启动Phase6。

| 审计步骤 | 已有结果 | 当前出口/尚未完成 |
|---|---|---|
| 1 基线与针对性核验 | 五仓准确main基线、工程/模块/UI源码证据、旧比较/规划来源与现有实现回归 | 首轮完成；实际实施时仍复核最新HEAD/现状，不以库存等同全文审读 |
| 2 目标、边界与路线 | 聚合/生命周期定位、专业供给优先、AI双轨、mock保留、71包/511来源、依赖与处置窗口 | 原范围已编制，新增CE骨架单列待复估；单席规划产能已确认，T0未启动，不承诺严格日历 |
| 3 详设与代表样板 | 30包详设候选、5包有组件合同/代表原型、2包仍为逐页范围、34包为边界/处置合同；UX01–03、B01–07方向已确认 | 本轮合同/样板方向已收口；准确API/schema/实现切片未全冻结，后期包按所列开工窗口深化 |
| 4 排期校准与交叉审计 | 初轮复核后又经独立深度核验；FD01/02/04/05补证据，纠正来源归属、MCP消费窗口和粗估，细分实际依赖并给13个发布切片 | 新版执行候选可审；FD03/06/07/08按明确开工门深化，不把有排期冒称所有远期详设验收 |
| 5 规划交付核对与实施交接 | 决策回填、逐项需求自审、文档索引、独立分支、代表原型和首批切片已备 | 当前设计快照已落档，仍补场景；P-RESOURCE规划产能已确认，实际T0未启动；B08真实通知配置及UAA-P01企业激活政策按各自窗口处理。未启动Phase6业务实现，未将全部未来功能或精确方案标为已验收 |

“30包详设候选”不表示每包所有端点、DDL与测试已经写完，更不表示实现可以不经开工评审。逐包剩余项和下次设计冻结窗口在机器状态表；P7/P8的实际提供方、MCP/Agent SDK、持续grant、知识ACL等详设不能靠现在写一份理想通用接口假称全部完成。
