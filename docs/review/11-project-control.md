# 11 · 项目能力总览图（Project Control）


> 文档维护（2026-11-16）：全项目现行计划统一到[planning](../planning/README.md)，正式报告/历史继续在review；Git与本地原材料边界见[材料目录](../materials.md)。五仓AGENTS已接入[文档维护约定](../documentation.md)，可复用方法/模板/提示词从[工作资料库](../toolkit/README.md)进入；本批不改变能力、开放缺陷、估算或业务开工状态。受限本地资料的迁移说明已复核，禁止任何渠道上传的边界见[材料目录](../materials.md#仅限本机的受限资料)；历史来源标识不改写为现行文件位置。三份运维工具说明已归位[ops/tools](../ops/tools/README.md)，构建与业务能力保持不变。五仓本地入口、工作资料和工具导航已在[文档总入口](../README.md)同步；私有材料的具体地址只留本地索引。Git/Docker/ZCode排除规则已按当前保管边界同步，验证以本批实际收据为准。
> 历史状态（2026-11-17）：Phase1–5的IAM、工单及生态底座已在main，分档门禁已实施。本批F1/F2a/F0/F4/F3及启用旅程F5的本地候选已实现并通过完整适用门禁、代表恢复及独立复验，三功能修复已通过PR合入main，PR/CI/main承接以[三仓合入记录](reports/audit-baseline-main-merge-2026-11-17.md)为准，未部署；AUTH-01/02/07等具体状态见§6。完整IAM-C/C05、C03/F2b、HA、风险新域及私有接缝继续按计划，真实业务仍须满足明确准入门。公司允许本地账号正式运行，完整UAA P/R后继；mock长期保留。

2026-11-20 现行预算及完工条件见[交付排期](../planning/intranet-uaa-release-schedule.md)。本轮核出首条试用所需的工单引擎和验收增量，纳入机器复算。

<!-- local-core-current:start -->
2026-11-16 首版净估对账底稿：**97–151 个有效工程日**（未取整 96.5–150.5；S2 共用假设不成立时 99–154）。这是单席工程量候选，不是日历承诺。
<!-- local-core-current:end -->

## 阅读入口

- §1 列出已经实现的功能。§6 列出还没修的问题，以及这些问题会限制哪些功能的使用。
- 想知道接下来要交什么，先查[已定和待确认的事项](../planning/planning-closeout.md)，再找[各模块的设计](../phase6/module-detail-index.md)和[首版工日估算](../planning/local-core-release-estimate.json)。
- [首版计划](../phase6/first-usable-release-plan.md)列出试用和正式运行前分别要做哪些检查。[决策议程](../planning/owner-decision-agenda.md)列出仍需所有者或外部团队确认的事项。
- 查开工前系统理解最小样例、随前三批整理的故事/时间线及交付回顾：[专项计划](../planning/system-understanding-and-delivery-plan.md)；2026-11-18补充执行顺序、本人预测后查证、模板裁剪和Git归属，实例整理及本人讲解确认未执行。
- 查本次修订的来源与验证：[报告复验收口](reports/planning-review-repair-2026-11-16.md)。旧日期流水在页末，不能作为现势结论。

## 当前摘要

- **2026-12-06 Core 冻结后修复候选**。工单备注、评论与通知配置的通用审计仅留操作元数据。通知配置写成功后记渠道数字 ID，删除从同一条 SQL 取回 ID。Webhook 投递失败按渠道记录，PAT 签发要求登录会话。D05 预览与导入的 HTTP 请求体上限为 2 MiB 加 1024 字节，其余路由沿用 1 MiB。部署模板同步 WAL 原子归档、共享网络前置与情报上游配置。此候选待独立审查和真栈回归，以下 22 / 22 记录对应原冻结组合。

- **2026-12-06 Phase 6 最终冻结收口（22 / 22）**：Phase 6 原定 22 项全部完成并验收收口（**22 / 22**），固定待冻结运行时组合为 **Core `3d5d86e8f4b5bc872a8c77a67476c86f78e2573b`** + **UI `85167fc012068c6c8e4ee832b2dfdf0aa6435df8`**（含 UI `vue-i18n 11.4.22` 安全补丁 `5019d157`、Core 选项 A `?include_inactive=true` `4dd32616` 及运维模板与手册补齐 `3d5d86e8`）：
  - **第 17 / 18 / 19 / 22 项实测证据摘要**：全仓实有 **106 对**迁移（`000001..000108`，空缺 `000093`/`000094`）。`#12` 核心真栈验收通过离线镜像打包/校验/回装（`core`/`ui`/`migrate`/`rclone` + 锁版 PG 18.6 / Redis 8.2.11 / RustFS 1.0.5，7 镜像归档 `426039808` 字节）与独立 `cmd/config-promotion` CLI 实测；`--internal` 断网真栈启动与 UI/Core 真实权限隔离、D05 导出/预览/导入/`?include_inactive=true` 隔离读取全过；106 对迁移全量 `up → down -all → up` 及 `000108` 双分支回退（空回执正常回退、有回执主动拒退且单事务零破坏）通过；`000106` 旧版合成升级 + `pg_dump -Fc` 备份 + `pg_restore` 隔离恢复回退（92 表 / 531 行 / 51 序列 100% 匹配）通过。
  - **未覆盖边界**：`activelist`/`taskrunner` 跨栈联调、真实内网与真实公司外部接口、Linux CLI / 多架构发布、全新主机回装及对象存储与审计归档恢复留待后续入网/拐点全面检查窗口按授权验证。
  - **入网准入结论**：Phase 6 原定 22 项已达到申请入网及筹备 B0 / 首条公司接口对接条件（实际入网、对外联调与发布切换按对应窗口另行授权）。

- **2026-11-22 Phase 6 剩余排期**。第 6–9 项是人工整改的下一段。第 10–22 项列出权限、扩展、联动、其余已确认功能、原前端逐项验收和外部离线交付。原预算和日期供复算，实际入网及启用按当前放行顺序。 [剩余开发顺序与验收](../planning/intranet-uaa-release-schedule.md#剩余开发顺序与验收)

- **人工漏洞整改（发布验收点 B2）**。第 1–5 项通过隔离联合验收并已合入主线。第 6–8 项隔离候选通过登记、个人派单、部门调转、逐项复测、证据保留和接单提醒主路径。第 9 项由不同助手独立执行丢响应和复核，核到原号回读及实际重启无重复写入。普通门禁含独占栈 55 条既有浏览器回归。第 6–9 项保留候选与报告，真实试用由所有者按 Q12 另批。 [实施分工与门禁](../planning/phase6-b2-stage6-9-plan.md) · [第 6–9 项验证](reports/phase6-b2-stage9-validation-2026-11-23.md) · [第 1–3 项验收](reports/phase6-b2-stage3-acceptance-2026-11-22.md) · [第 4–5 项验收](reports/phase6-b2-stage5-acceptance-2026-11-22.md)

- **最后进入内网，首发用本地账号密码（B4）**。先在外部完成本次已定 Phase 6 能力和原前端需求，所有公司内网依赖用 mock 验收，完成离线安装和恢复演练。获准进入后按目标环境预演（B0）、所选真实服务、业务试用的顺序验证。核心稳定后优先公司仅 SSO、本地授权。完整公司权限纳管及其模拟验收按条件另立项。 [入网顺序](../planning/intranet-uaa-release-schedule.md#进内网后按什么顺序做)

- **2026-11-20 全文审计余项续修**。工单图与保留元数据共同校验；关联选择按当前写资格，现行办理和协作写加入授权守卫。字典删除与字段引用互斥，组织删除保护其角色绑定。头像变更与 GC 保护历史引用，任务补偿隔离坏快照，前端区分故障和真实空态。[本轮范围与验收](reports/audit-remainder-2026-11-20.md)

- **2026-11-20 审计修复续批**。自助改密在写事务核当前启用状态和此前已验证的密码哈希。HTTP 工单更新与转换在共享授权守卫内复核现势授权及写入，IAM 写继续持同一守卫的排他锁。管理界面的工单配置、字典父类型与角色菜单替换增加目标条件。独占 Compose 停止预算、存储用量指标快照、提交凭证幂等读回及 Taskrunner 取消清理与只读对账一并纳入。[计划与交接](../planning/audit-repair-followup-2026-11-20.md)

- **2026-11-19 C02 普通附件切片已合入**。Create/Update 对齐文件用途校验，按对象 ID 稳定加锁，拒绝删除仍被当前工单字段引用的附件，解绑与逻辑标删同事务提交。真实栈验证覆盖存量元数据、双字段共享对象、附件读回和删除。GC 历史回填、头像、F23 和 C04 仍由各自工作包跟踪。[附件合同](../phase5/05-s5-object-storage-richmedia.md) · [合入记录](https://github.com/tracerbiubiubiu/zhuzhao/pull/26)

- **协作资料**：[智能体角色与并行派单](../toolkit/prompts/agent-roles.md)各角色分列调用时机、执行职责和交回要求，按输入与产物区分必要模式。总设计师负责跨模块收敛，设计师受指派评审草案或细化模块，不以自查代替独立评审；交付审计核对合同、实现、消费者与证据。设计和发布从[规划入口](../planning/README.md#按工作包找合同与交接)定位本批，按[当前活跃包的合同、交接与准入](../planning/planning-backlog.md#当前活跃包的合同交接与准入)核对，缺项标待确认。此为人工派单资料，不改变产品能力、操作授权或门禁。

- **2026-11-18提交与合入收尾**：AI署名及元数据说明已通过[主仓PR #18](https://github.com/tracerbiubiubiu/zhuzhao/pull/18)合入main `8da1a935`，准确head的push/PR及main CI均成功；原ordinary七门禁、253验收/82对往返、137检查器自测与15分类场景证据保留。[UI PR #10](https://github.com/tracerbiubiubiu/zhuzhao-ui/pull/10)承接角色菜单整体替换的树/绑定双读取、完整回填及同角色重开隔离，准确head `d848399`的push/PR CI成功，已合入main `d6b6cab1`，准确main CI亦成功。r3前五门均通过（370单测；audit明确1 high已接受），r4仅两句说明文档调整并通过针对检查；10项产品/测试/审计输入不变，最终r4完整48项真实栈E2E通过，零失败/跳过/重试，独审通过。原47通过/1维护夹具前置失败及审计首红保留；本次真实维护链补齐双端持久成功、专属主体与旧记录归档证据。所有者已接受单一picomatch公告的开发期风险，仍为`accepted_open`未修复；后续开发/构建时随正常依赖审计检查官方修复/兼容升级，不设每日追踪。准确候选、首红及Git/CI以材料ID `maintenance/commit-push-merge-20261118/`为准，不改变既有审计发现与Phase6准入。

- **2026-11-18本机运行环境**：本机合成验证环境已改为单套9服务，实际制品为core `c30756f`、UI `af457b8`、TR `3a52f354`、AL `ee946bec`，不因Git合入自动部署新UI。原16旧容器和3个旧空网络已移除，13个旧数据卷及配置/日志保留；旧运行目录已本机归档。原生宿主/容器对照分别124/252验收通过、82对迁移往返零漂移，正常配置下4项UI冒烟通过；该阶段未复现资格失效。随后UI独占验证临时停保原9对象并起6服务新夹具，48项通过后临时容器/卷/网络已清零，原9的ID/image/env/mount及配置保留，StartedAt因主动停启变化。恢复后原app约19秒再次资格失效exit1，未见OOM或PG先重启；同对象受控恢复后观察60.8秒，首轮ready为null，随后12次ready为200，五健康端点另复核200。新事件发生在全容器同网路径，原因仍开放，不能只归因宿主端口映射，也不能由通用失格日志断言本次必为超时；未改500ms/1s Guard。外置wrapper整体exit1另因bootstrap长短ID重复记账，原result的success=false保留；后继独立对账确认临时资源清零，原始退出及恢复收据均保留。运行及退役材料分别归 `maintenance/environment-reset-singleton-20261118/`、`maintenance/workspace-cleanup-20261118/`、`maintenance/service-retirement-20261118/`；正式试用、生产及HA不由本机验证放行。

- **2026-11-17 pass8补修候选**：正常SIGTERM/应急CLI回归、固定后台准入、维护提示、离线定义摘要工具及组织/附件矩阵已交当前出口；主仓七门禁、253验收/82对往返、UI334单测/46浏览器及真实策略/维护/附件/恢复专项通过，默认单测覆盖率20.9%。原平台角色语义和文件约束保持；源码及准确收据交叉复核，已通过主仓#15/UI#9合入main，分支/PR CI通过，功能main CI已通过，未部署。范围、原失败和后继触发归[补修记录](reports/audit-pass8-followup-2026-11-17.md)。

- **2026-11-17五仓全面复核**：fresh fetch后，剩余19个旧本地分支及6个旧远端分支全部严格包含于各仓本地/远端main，独有提交零；保存五仓bundle并实际恢复/fsck通过后已清理。6个保留工作树均无未提交、索引无变化、五仓stash为空，无失效/未注册旧工作树残留。旧395项原稿及完整封存独立重验未发现漏合有效实现；活跃UI仍保留旧main且无独有提交，最新main独立检出保留。准确范围及后继记录分支状态见[合入记录§6](reports/audit-baseline-main-merge-2026-11-17.md#6-五仓工作区与全部剩余分支复核)，不改变产品能力或缺陷处置结论。

- **2026-11-17工作树收尾**：8个旧实施/评审工作树遗留395项未提交状态，先完整保全并实际还原核对，再清理本轮13个临时工作树、15个本地分支及三仓6个已合并远端分支。49项旧稿差异未发现遗漏实现，业务能力、迁移和覆盖率口径不变；正在运行的UI主目录及独立最新main检出保留，详细结果与材料归属见[合入记录§5](reports/audit-baseline-main-merge-2026-11-17.md#5-临时工作树独立收尾)。

- **2026-11-17主线承接**：三功能PR已合入main，准确head的分支/PR及功能main适用CI均成功。回滚预检旧“82未知”自测已修为目录驱动边界并补13项对照，主仓七门禁、253验收/82对往返重验通过；业务实现和迁移不变。完整提交、首失败及本轮20.4%覆盖率见[三仓合入记录](reports/audit-baseline-main-merge-2026-11-17.md)。

- **2026-11-17 F023合同阶段（历史）**：所有者确认[存量修复前移计划](../planning/audit-repair-plan-2026-11-17.md)及[CF-06目标账号保护](../phase6/iam-first-batch-design.md#37-目标账号接管保护cf-06本轮已确认待实现)。合同验证当时未修产品，现行总价和真实启用状态未变。
- **2026-11-17本地产品候选**：所有者随后要求实施，F1来源/组织粗门/目标保护及实际ID链，F2a任务资格/当前链，F0单实例、F4存储发布、F3选人及启用旅程F5均已实现。完整门禁：主仓253验收、82对一次往返零漂移，UI322单测/45真实E2E，TR226测试通过（另2子进程helper顶层按设计跳过且父测试实际执行）/20 cron E2E；原r2默认单测语句覆盖率20.5%；本轮CI夹具修正候选完整重验实测20.4%，准确差异见合入记录。代表S3/JSONL/实际PG恢复及组合独审通过，专属8容器/7卷/3网络精确清理，共享环境未变。
- **承接边界**：三功能修复已通过PR合入main，main承接及后继文档状态见[三仓合入记录](reports/audit-baseline-main-merge-2026-11-17.md)；未部署。完整IAM-C/C05、C03/F2b、HA和未取用P2/P3保持后继；下一次净剩余核算按已交子出口扣重，本次不更改97–151现行总额或DAG。真实环境仍按原准入绑定人员、数据、参数及恢复责任。

准确冻结输入、首失败与修正、组件结果映射、专项和恢复边界统一见[前置修复记录](reports/audit-baseline-repair-2026-11-17.md)。quality-plan/check的文档/针对检查与ordinary继续完整门禁的提示分开登记；后者非零不伪记分类器整体通过，七项完整门禁另有本批结果。

本轮[小项补遗](reports/repair-batch-followup-2026-11-16.md)修同域取消拼写，并明确B0目标工作尚需净估（不默认计入Q2）；F021当批测试数保留为历史。该次小项补遗未开发业务或对接真实内网；后续产品实现以本页2026-11-17候选及§6为准。

- 核心目标为风险、工单、TR、AL及消息联动，保留完整本地三层鉴权；所需普通用户薄UI同批交付。
- AUTH-01组织来源失效、AUTH-02维护任务资格、AUTH-07组织管理粗门已在本批本地候选修复及验证，main承接以[三仓合入记录](reports/audit-baseline-main-merge-2026-11-17.md)实证为准，部署未执行。纯合成隔离技术预演与接真实数据的试用分开，准入不只靠隐藏页面。
- 本地首版按已有WBS建立机器投影，净估/兼容覆盖/外部条件与长期76父包视图分开；实际T0和真实接口窗口未知不算零等待。
- C05 首版重复操作行为已确认。数据库安全代际、原操作回执和同步恢复已通过本地候选的隔离验收。秘密输入比较与验证密钥生命周期保持原排期，区间仍沿用开工前估算。 [隔离验收](reports/phase6-b2-stage3-acceptance-2026-11-22.md)
- 代码继续测试先行；文档/参考按适用档验证，规则及混合改动完整适用门禁。本次所有者授权在main修订是单批例外，后续默认短分支/PR不变。
- F022按常规短分支/PR补现势唯一源引用、IAM/C05视图、AL push参考覆盖和逐包冻结责任；[本轮收口](reports/module-contract-alignment-2026-11-16.md)区分候选验证与产品交付。F021的直接main例外不延长；该批未修AUTH，后继状态见§6。

## 0. 项目一句话

Go 编写的**模块化单体 IAM + 工单系统**：三层鉴权（路由 RBAC → 资源级 ltree scope → 属主/委托）+ 资源级工单业务，单实例 Docker Compose（PG + Redis）部署，文档驱动开发（docs/ 与代码强同步）。

**技术栈**：Go + Gin + pgx + Casbin + Wire DI + Redis + PostgreSQL（ltree）+ Docker Compose。

**规模口径**：第 1–3 项已验候选包含 83 对迁移。第 4–5 项候选扩展至 88 对迁移。源码和测试数量以对应固定报告的清单为准。整理前154个生产Go源、148个测试文件和436个函数及review数量的2026-10-28原统计保留在[历史规模](archive/project-control-history-2026-11-08.md#旧导航与规模原文)。当前文档入口与分类见[review索引](README.md)。

---

## 1. 模块 × 能力 × 状态矩阵（核心）

下表先列已存在的产品能力；✅表示实现已存在，不表示没有已知缺陷或已经通过本次真实内网准入。授权/审计P1及其它开放项见§6；B0与真实试用门见[首版计划§4.1](../phase6/first-usable-release-plan.md#41-b0预演与真实业务试用准入)。未来能力及设计成熟度集中在[当前规划状态索引](../planning/planning-closeout.md#当前规划状态索引)，不与实现混排。

| 模块 | 能力 | 状态 | 关键代码位置 |
|------|------|------|-------------|
| **认证** | 登录、双 Token（AT/RT）、RT 轮换、登出、黑名单、登录限流、会话吊销、改密 | ✅ Phase 1。C05 隔离候选的停用撤权、原操作核查及跨重启恢复通过联合验收 | `internal/service/auth_service.go`、`internal/service/session_security.go`；[隔离验收](reports/phase6-b2-stage3-acceptance-2026-11-22.md#实际结果) |
| **用户** | CRUD、启用/禁用、密码修改/重置、角色绑定、组织绑定、超管保护；直接角色差量往返、任职属性保留及组织派生强权目标敏感写保护 | ✅ Phase 1；2026-11-17修复已合入main、适用CI通过；准确提交见本批后继记录，未部署 | `internal/service/user_service.go` 的 `ensureSensitiveCanManage`、`ensureTargetProtection`；`internal/service/iam_guard.go`；[本批报告](reports/audit-baseline-repair-2026-11-17.md) |
| **公司 SSO、本地授权** | 公司认证后签发本地会话，本地继续管理角色、菜单及三层鉴权 | 📋 已确认为核心稳定后的 UAA 研发主线；运行接线、联调和净估待交 | [接入合同](../design/uaa-governance-integration.md#52-公司仅负责-sso应用管理权限与菜单) · [实施计划](../planning/uaa-sso-local-authorization-plan.md) |
| **角色** | CRUD、菜单分配、Casbin 策略同步、角色优先级（防提权） | ✅ Phase 1 | `internal/service/rbac_service.go` |
| **组织** | 树形 CRUD、ltree路径、move、成员管理、owner/成员角色、虚拟组、scope；来源随实际父ID链暂停、细分粗门及身份子树级联 | ✅ Phase 1+2；MyOrg名册与写入保护见[本地验证](#2026-11-18-ui错对象写入修复) | `internal/service/org_service.go`、`org_delegation.go`；`internal/repository/org_authorization.go`、`org_repo.go` |
| **模拟目录批次（D06）** | 合成部门分页应用、部署独占 PG 的基线和游标、持久回执及重放冲突识别 | 第 10 项首切片已合入（Core #42） | `cmd/directory-sync-mock/main.go` 的 `run`、`internal/service/directorymock/batch.go` 的 `Apply`；[合同](../design/business-lifecycle-contracts.md#76-模拟部门批次与运行回执) |
| **模拟员工主部门调动（D06）** | 单一合成人员 A 到 B、来源写主、当前可见性、历史归属及可查回执 | 第 10 项第二切片已合入（Core #43） | `cmd/directory-sync-mock/transfer.go` 的 `runTransfer`、`internal/service/directorymock/transfer.go` 的 `ApplyPrimaryTransfer`；[合同](../design/business-lifecycle-contracts.md#77-模拟员工主部门调动) |
| **模拟直属主管解析（D06）** | 单一合成员工的直接引用解析、晚到后补解、断链和自环回执 | 第 10 项第三个隔离候选 | `cmd/directory-sync-mock/manager.go` 的 `runManager`、`internal/service/directorymock/manager.go` 的 `ResolveManager`；[合同](../design/business-lifecycle-contracts.md#78-模拟直属主管解析) |
| **菜单** | 菜单树/详情、用户菜单/权限码；词表与API绑定由迁移维护，生产运行时菜单CRUD已退役 | ✅ Phase 1底座 + Phase 4 W1只读边界 | `internal/service/menu_service.go` |
| **第 10 项目录收口** | 合成直属主管、部门负责人、显式停用与会话撤销、批准映射及在办事实的撤部预览 | 第 10 项隔离交付候选 | `internal/service/directorymock`；[实施与验收](../planning/phase6-step10-delivery-plan.md) |
| **改权事务审计** | `SetRoles`、`AssignMenus` 的操作回执、业务与成功事实同事务、按原事实补送 | 第 10 项隔离交付候选 | `internal/service/iam_receipt.go`、`iam_audit_delivery.go`；迁移 `000099` |
| **合成参考资产查询（B1）** | 固定只读参考页、独立应用与 HTTP 查询来源、短期请求引用、当前角色/组织复核、有界分页和操作元数据审计。补修候选区分本地会话与服务认证、查询合同错误。 | 第 11 项已合主线，原专项见[验收记录](reports/phase6-step11-b1-validation-2026-11-26.md) | `internal/service/referenceassets/service.go` 的 `Read` 和 `Admit`，`internal/middleware/logger.go` 的 `isMetadataOnlyLogRoute`，`pkg/referencequery`，`cmd/reference-assets-app`，`cmd/reference-assets-source` |
| **审计** | 操作日志中间件、同步写、登录审计、事件表 FK 去 CASCADE | ✅ Phase 1 + 2c（000014 去 CASCADE + deleted 事件） | `internal/middleware/audit.go` `internal/service/audit_service.go` |
| **鉴权 L1** | 路由级Casbin RBAC（BFS角色展开+超管通配）；IAM敏感写当前资格同事务核验，策略投影失败拒绝旧缓存；受控重启恢复SOP及撤权403/合法200实证 | ✅ Phase 1；pass8当前出口本地验证通过，完整C05/自动恢复后继 | `internal/middleware/casbin.go`、`policy_projection.go`；`internal/repository/iam_guard.go`、`docs/ops/runbook.md` §6.3 |
| **鉴权 L2/L3** | 资源级鉴权：属主/assigned/scope/虚拟组/BFS 三源/组织内委托 | ✅ Phase 2 | `internal/service/ticket/resource.go` `scope_resolver.go` |
| **工单** | CRUD、状态机（open/assigned/in_progress/pending_verify/closed/rejected）、分派、评论/备注、关联、类型/模板、可见性；**W4 随批件（2026-09-29）**：`assignee=me` 列表筛选（P1-c，工作台待办/已办数据源）+ 列表/详情姓名回填 `created_by_name`/`assignee_name`（03 S9，处理人列 N+1 消除；**2026-10-13 升结构化**：新增 `created_by_no/assignee_no` 工号消歧字段 + 评论作者同款回填，前端 UserNameText「人名(工号)」——见 03 S9/S10 契约增补）+ Update 字段级 COALESCE（十六批 Med，nil 不覆盖） | ✅ Phase 2 | `internal/service/ticket/service.go` `state_machine.go` |
| **工单规则及证据转换** | 草稿与已发布规则分离。建单绑定版本，办理按绑定规则。可信旧票可补绑，规则不明时保留受权查看。证据字段、附件、状态、节点时间、业务历史和回执同事务写入，提交时复核权限。 | 第 4–5 项已合入主线并通过[隔离联合验收](reports/phase6-b2-stage5-acceptance-2026-11-22.md)。逐资产复测、局部返工、关单和历史附件保留有[本轮隔离证据](reports/phase6-b2-stage9-validation-2026-11-23.md)。 | `internal/service/ticket/definition_publication.go` 的 `ExecuteTicketDefinitionPublication` 与 `evidence_transition.go` 的 `applyEvidenceTransitionTx` |
| **工单办理与配置晋级（第 17 项）** | 第一批为转办、撤回和列表、详情、统计与导出一致的读取范围。第二批为配置晋级、同名状态最小迁版和自动选路暂停。 | 第一批与第二批（D05 配置导出/预览/显式导入/管理回读、`?include_inactive=true` 隔离读取、独立 `cmd/config-promotion` CLI）均已合入主线，并随第 22 项完成断网真栈离线交付、权限隔离与升级回退验收（Core `3d5d86e8` + UI `85167fc0`）。 | [两批实施与验收计划](../planning/phase6-step17-ticket-implementation-plan.md) · [第一批验收与主线复验](reports/phase6-step17-batch1-validation-2026-11-28.md) |
| **普通工单分派入口（第 18 项）** | 实例动作按当前身份和工单修订分别提供分派、取消分派资格，缺省字段表示未知。 | Core 本地候选已通过工单服务单测和办理 HTTP 定向回归，待普通档全量门禁及前后端组合验收。 | [分派入口契约](../phase6/ticket-module-detail.md#41-主责接单管理与时间) |
| **风险登记、个人派单和逐资产办理** | 人工与受控来源登记；核实责任后按漏洞和具名责任人派单；分派部门与现势部门分别读回；逐资产证据、复测、风险接受及接单提醒。 | 第 6、7 项五条浏览器用例通过独立复跑。第 8 项在隔离候选完成浏览器、真实附件、丢响应、重启及提醒读回专项。第 9 项隔离签收范围见[验证记录](reports/phase6-b2-stage9-validation-2026-11-23.md)。后续推送候选收紧当前派单授权与钉版校验，保护已引用证据和审计正文。P1 本地候选增加人工核实依据、明确失败组的新预览、证据下载授权、复测继任及接受到期接续。所有者于 2026-11-25 确认签收 Core `d9240575` 与 UI `7253992c` 的固定本地隔离组合。 [固定候选签收证据](reports/phase6-b2-candidate-signoff-2026-11-25.md) | `internal/service/risk`、`riskdispatch`、`riskremediation`、`riskreminder`；迁移 `000089`–`000092`、`000095`–`000096` |
| **工单模板/关联** | ticket_templates（org_path ltree）、ticket_relations | ✅ Phase 2a（迁移 000015/000016）；11 月 19 日补双端关联读范围，11 月 20 日补有双端写权限的关联候选 | `migrations/000015*` `000016*`，`internal/repository/ticket_repo.go` 的 `ListRelations` |
| **基础设施** | Wire DI、配置、30秒SIGTERM排空与晚完成判定日志收尾、健康检查、迁移；检测失锁后取消/拒绝受理，判定日志保留持久队列并防旧批次确认；维护启动校验与应急CLI隔离、固定后台能力/离线摘要 | ✅ Phase 1；pass8当前出口本地验证通过，HA后继；资格探测退出根因仍待运行诊断 | `internal/app/`、`internal/pkg/audit/`、`internal/pkg/singleton/`、`internal/config/`、`cmd/maintenance-definition-digest/` |
| **平台策略库（批次 A）** | 内置行级策略：`org-member`/`owner-only`/`role-gated` + `Builtin()` 注册；`RequireSchema`须由消费者显式调用，Register不自动查库 | 🟡 **库就绪待接线**：生产装配零消费者；原M-E消费预期已因独立库边界取消，首个本库新资源需要L2时触发；工单手写策略与builtin双路并存 | `internal/pkg/resource/builtin.go`；[当前边界](../modules/authz.md) |
| **判定日志 L2（B11①，E-①）** | registry.Authorize 统一埋点 + channel→Redis List→processing→批量落库（fail-open）；request_id 全链路贯通（ctx 注入 + audit_logs/ticket_events/policy_evaluation_logs 加列，迁移 000020） | ✅ 2026-09-04（03-audit-l2 §2/§3；P3 拍板异步） | `internal/pkg/audit/policyeval.go` `internal/pkg/resource/registry.go` `internal/pkg/reqid/` |
| **内网回调端点（E-②）** | `/internal/jobs/callback`（AK/SK 验签 **utils aksk.GinMiddleware + response.AKSKFail() 统一形态**【2026-09-16 验签统一批：信封+分档中文文案，替代原零依赖默认响应】+ 专用拓扑，默认关；**action_id 在 body，C10**——早期曾拟 `/internal/jobs/<action_id>` 路径参数，未采用）；`pkg/jobs` 动作注册表；`job_submissions` 一表两用（提交凭证 + 回调幂等栅栏，迁移 000021）；P6 未知动作 404 / P7 错误映射（ErrAbort→409、其他→500） | ✅ 2026-09-04（16 号 §3）；2026-09-16 接入生态统一中间件形态 | `internal/handler/jobs_handler.go` `internal/pkg/jobs/` `internal/repository/job_submission_repo.go` |
| **审计归档（B11②，E-③）** | `audit_archive` 首个预置动作：audit_logs + policy_evaluation_logs 超期导出 JSONL→**单批导出成功后按同批 id 删行**（fsync 后删，崩溃窗口仅重复不丢）；保留期默认 180 天可配/params 可覆盖；单表失败跳过、任一失败→5xx 可重试可重入 | ✅ 2026-09-04（03 §4；本地卷 P4；注册进 jobs Registry） | `internal/service/audit_archive.go` |
| **任务管理代理（E-④）** + **契约改造（E-⑦）** | 三层校验后代理 taskrunner API（提交/状态/执行记录/任务定义 CRUD/触发/取消/重试/死信）；出站 aksk 签名 + request_id/actor/source_ip 透传；提交/触发同步落 job_submissions 凭证（E5）；权限码 task:submit/read/manage + 菜单（000022）；**E-⑦**：C10 四路由改造 + C11 runs dept 多值过滤/task 响应补 dept + 负向测试 | ✅ E-④ 2026-09-04 / E-⑦ 2026-09-07；**全链实机贯通 + taskrunner 容器化部署（2026-09-14，B+C/D 阶段：共享网服务名寻址，不可达时 502 透出）** | `internal/pkg/taskrunner/` `internal/service/taskrunner_service.go` `internal/handler/taskrunner_handler.go` |
| **网关反代（批次 B/E13）** | 前缀→上游注册表 / ReverseProxy / StripPrefix / AK/SK 出站签名 / 身份断言（X-Operator/X-Request-ID）/ 点段路径拒绝 / 502+10008 错误映射；根级挂载全链 JWT→限流→审计跳body→CasbinAuth | ✅ 2026-09-09（16 号批次 B）；**部署批与 E2E 联调 2026-09-14 闭环**（activelist 栈 compose 双网络/双副本/pgbackup+WAL，`/al` 签名透传贯通） | `internal/gateway/` `internal/router/router.go` |
| **API 限流（07 §2）** | Redis Lua 令牌桶：键取 user_id/ClientIP（登录后/匿名二选一）+ 路由精确覆盖 + 429+Retry-After + Redis 错误 fail-close 503 | ✅ 2026-09-09；**演示栈已启用（2026-09-14，20/40）**：50 并发锤 `/al` 实证 40×200+10×429+Retry-After、补桶节拍与跨路由桶隔离 | `internal/middleware/ratelimit.go` |
| **BK-22 路由↔menu_apis 对账** | 双向审计（missing_binding/dead_binding）+ 豁免集（探针/internal/公开认证/自服务/orgDelegated/网关前缀）+ wire 启动 fail-fast；发现跑抓出 audit/logs 权限面缺失 → 000025 | ✅ 2026-09-09 | `internal/router/catalog.go` |
| **通知配置（P4-2）** | notification_configs 表 + 管理 API 四端点 + /internal/notify/dead-letter 死信入口 + taskrunner 终败通知 hook（E-⑥ 形态）+ webhook 全链闭环实测 | ✅ 2026-09-29 | `internal/service/notification_service.go` `migrations/000033` |
| **字典/系统参数（P4-3）** | 字典类型+字典项 CRUD + 消费端点 GET /user/dicts/:code/items（登录可读）+ 前端管理页 | ✅ 2026-09-29；2026-11-18类型与条目防错写本地通过 | `internal/service/dict_service.go` `migrations/000034` |
| **PAT 个人令牌（P4-6）** | personal_access_tokens 表 + 签发/吊销/列表端点 + 前端管理页 | ✅ 2026-09-29 | `internal/service/pat_service.go` `migrations/000035` |
| **P2 运维小件（P4-8）** | panic 聚合查询 GET /audit/panics + 路由对账 GET /audit/reconcile + 指标采集预留 | ✅ 2026-09-29（随 W5 前端 audit 页同批交付） | `internal/repository/panic_repo.go` + `internal/handler/ops_handler.go`（原写 panic_service.go 系路径腐烂，2026-10-15 勘误） `migrations/000036` |
| **自服务组织端点** | GET /user/orgs（富化行 org_member_role+ticket_scope+joined_at，catalogExempt） | ✅ 2026-09-29 | `internal/handler/org_handler.go` |
| **角色回显端点** | GET /users/:id/roles（role_ids 数组——前端分配角色对话框反查，替代 N+1） | ✅ 2026-10-03 | `internal/handler/user_handler.go` `migrations/000039` |
| **break-glass 应急通道（admincli）** | `zhuzhao reset-password` 子命令：superadmin 密码恢复（目标校验须持启用 superadmin 角色 + 复用 HTTP 侧重置语义[bcrypt+must_change_password+全端会话吊销] + 禁用连带启用 + audit_logs 落行 method='CLI'）；同二进制子命令分发零镜像改动；流程与兜底 SQL 见 `docs/ops/runbook.md` §1 | ✅ 2026-10-12（集成 4 用例常态门禁 + dev 栈演练） | `cmd/server/reset_password.go` `internal/pkg/admincli/` `internal/service/session_revoke.go` |
| **前端控制台 zhuzhao-ui（P4-W2–W5+P4-9）** | **全线交付（2026-09-29 收官）**：壳层四件+登录/强制改密/个人中心+暗色主题+CI+codegen；system 四页+工单全域+al/task/audit 三域+P4-9 部署件；E2E 19 spec/21 用例打真五栈；单测 15 文件/115 用例；四轮审计 31 项全部清账 | ✅ P4-W2–W5+P4-9 全交付（2026-09-29）；审计修复链 2026-10-03 终态 | `../zhuzhao-ui` |
| **对象存储与富媒体（P5-S5）** | storage.Client 抽象（minio-go）+ file_objects/ticket_attachments 表族 + 头像/附件/富文本字段 + 软删 GC 四段（pending/deleted/反连接回收/avatar reaper observe） | ✅ 既有能力已交付；2026-11-08 RR-UI-01：UI bebfe523详情缓存清空/移除与异步身份修复已原gate/253/81复验 | `internal/service/storage/` `migrations/000045–000050`；[B06报告](reports/zhuzhao-ecosystem-audit-b06-storage-transactions-2026-11-05.md)；[本轮复验](reports/zhuzhao-report-followup-2026-11-08.md) |
| **表单字段设计器（P5-S1）** | field_meta JSONB（formula/visible_when/auto_fetch ③⁺ 全链设计定稿）+ 十一种字段类型（B1-6 file 第 11 类型） + 字段影响分析 + B1-7 语义收口（锁死守卫/禁链式） | ✅ 2026-10-22~26（五批+B1-7）。公式同名绕过与求值输入隔离作为 C1 移交 Phase 6，保留 P1 复核优先级。 | `internal/service/ticket/` `migrations/000051/000052`；[Phase6 件 26](../phase6/06-ticket-completeness.md#327-件-26-公式引用校验与提交重算) |
| **消息通知一期（P5-S6）** | DomainEvent 事件面（进程内 HookRegistry+Drain 闭闸）+ ChannelSender 端口（UIP 两态桩）+ 模板/rules 路由/message_log 死信 + 用户偏好 + human_key 编号 | ✅ 既有能力已交付；2026-11-08 RR-DOC-01：UI14事件选项/跨仓集合守卫及A.9登记已原gate复验 | `internal/pkg/domainevent/` `internal/pkg/channelsender/` `migrations/000053–000061`；[06号A.9](../phase5/06-s6-message-notification.md) |
| **站内消息中心（P5-S6 二期）** | notifications 表族 + inbox 双域订阅 + 读面三端点（自服务）+ 消息中心双 tab 页 + unread 并入角标 | ✅ 2026-10-24（🔵 待走查） | `internal/service/ticket/inbox_service.go` `migrations/000072` |
| **复核消息与模拟 HTTP 投递（第 15 项）** | 复核入箱与应发同事务、当前资格查询、合成模板预览和原投递回执 | 已通过本地候选隔离验收及 B2 专用浏览器 8 条，模拟外送默认关闭 | `internal/app/riskworkflow/notification.go` `internal/service/message_delivery.go`；[验收记录](reports/phase6-step15-notifications-2026-11-27.md) · [切换与回退](../ops/runbook.md#67-复核消息切换与回退) |
| **模拟风险来源、人工补核与处置（第 16 项）** | 签名接入与原批恢复、情报/资产/目录合成旅程、原单补齐身份、整改派单约束和有期误报抑制 | 首批真实 HTTP 隔离专项 13 组通过，续批实际门禁见验收记录。接入默认关闭 | `internal/service/risk/report_batch.go`、`internal/service/risk/mutation.go`、`internal/service/risk/false_positive.go`。[首批验收](reports/phase6-step16-scan-intake-2026-11-27.md) · [续批验收](reports/phase6-step16-completion-2026-11-27.md) |
| **跨来源风险人工关联（第 21 项 B1）** | 操作者可将两条已有风险标记为疑似同一风险。服务按已有记录校验两端来源不同且指纹不同。写入和同号重放都复查操作者的风险核实资格及双端读取、管理权限。正反同号返回同一回执。从任一端查询时，列表和总数只含当前可读的对端。两侧各自保留来源、指纹、负责人、工单、状态及证据。 | Core 候选 `a3c98e4` 已实现并通过[限定范围独验](#b1-risk-association-evidence) | `internal/service/risk/association.go` 的 `Associate`、`Associations`，`internal/repository/risk_association.go` 的 `ListRiskAssociations` |
| **流程图设计器（P5-S2）** | LogicFlow 画布/JSON 双模式 + mapper 往返幂等（21 测）+ lint 三规则 + 在途告警（纯前端零迁移） | ✅ 2026-10-24；2026-11-18编辑会话与撤销隔离本地通过 | zhuzhao-ui（02 号附录 A） |
| **工单协作与提醒（P5-S10）** | 抄送（L2 特例通道——可见不可改）/标签（entity_type 泛型）/角标（计算器注册制）/节点超时+催办/Excel 导出（BK-21 同源三件套） | ✅ 2026-10-24（五批全清；🔵 待走查） | `internal/service/ticket/` `migrations/000062-000065` |
| **任务面人性化（P5-S4）** | 动作清单端点+提交 fail-fast 21010 + CronBuilder 双模式 17 测 + 死信对账结论=三 Tab 维持 | ✅ 2026-10-24（🔵 待走查） | `internal/pkg/jobs/` `migrations/000066` |
| **威胁情报缓存代理（P5-S9）** | intel_cache TTL 7/30 天 config 化 + singleflight + 429 降级矩阵（8 子测）+ intel_cleanup cron | ✅ 2026-10-24（🔵 待走查） | `internal/pkg/threatintel/` `migrations/000067` |
| **语义引擎（P5-S3a）** | transition 端点 + condition/validator（transition_meta "from>to" 键）+ assignment_rules 自动分派 + ActionRegistry 四动作（notify/cc/reassign/spawn_task）+ SLA0.5 deadline 激活 | ✅ 2026-10-24（🔵 待走查） | `internal/service/ticket/` `migrations/000068-000071` |
| **B3 工单、Taskrunner 与 ActiveList 联动** | 原工单任务回执、清单条件写与持久变化触发只读任务。执行前复核原流转职责和当前范围，停用联动时原工单保留受权历史。普通任务的详情、取消和重试按已保存的动作区分，支持历史自选任务号。补修候选以实际 Taskrunner 签名身份认领原任务，已发送清单写只查原回执。排空模式停接并保留现有回执和原号对账。启动检查 B3 路由与 B1、B3 签名隔离。 | 第 12–14 项已合主线，补修候选见本页 §6 | [第 12–14 项复验证据](reports/phase6-b3-steps12-14-validation-2026-11-26.md) |

普通工单编辑、分派和关闭支持可选的 `expected_revision`（规范正整数字符串，兼容 JSON 正整数）。带版本的请求在工单行锁内校验，过期返回 409。省略或传 null 沿用原调用语义。受限工单只按明确参与身份授予相应操作，附件下载与列表复核工单详情路由和实例读权。IAM 管理写入在事务内复核当前凭据。Core 按显式来源配置跨域访问，就绪检查共享 2 秒预算，启用对象存储时增加只读探活。超限待确认对象尽力即时清除，其他待确认对象按独立窗口回收。死信向固定维护人告警；B3 首次启用与单主体配置见[运维手册 §6.6](../ops/runbook.md#66-b3-停接与原号对账)。

工单关闭、驳回或撤回后冻结抄送与附件写入。截止提醒按定义版本、状态和水位筛选可送达工单，每轮每组最多处理 500 张。过期站内通知按每批 1,000 条独立提交，单次最多清理 10,000 条，余量留待后续调度。

### 工程与验证现状

| 能力 | 当前状态与证据边界 |
|---|---|
| 分档门禁 | 已交五仓`document/reference/ordinary`、固定参考验证及常驻汇总；F020准确main已有75自测与完整适用检查。2026-11-18补充无执行效力的提交元数据说明边界：独立说明走文档档、控制台保留规划检查，受保护权威/运行消费者及混合候选仍取原最高档；分类器、GOVERNANCE/helper和CI不改，本次仍普通档验证。远端保护仍归G02。 |
| 测试先行与提交规则 | 保留有效红→绿、适用并发变异、准确候选/首次失败和三节评审说明；显式路径提交、钩子和CI真实窗口已存在。 |
| AI辅助提交署名 | 原则归[工程公约§12-9](../standards.md#12-工程与协作纪律)，格式、工具名称和示例唯一正文归[贡献指南](../contributing.md#提交元数据与ai署名)。实质辅助与仅审阅分别人工记录，共同作者身份可核实；说明页无权豁免门禁或授权。2026-11-18两提交已按所有者授权经[PR #18](https://github.com/tracerbiubiubiu/zhuzhao/pull/18)合入main，head与main CI通过；原直接main例外不延长，后续短分支/PR及适用门禁不变，不自动发版或部署。原验证材料ID`maintenance/docs-metadata-scope-20261118/`与本次Git承接收据分开保留。 |
| 系统理解与交付回顾 | [开工前最小样例及前三批试行计划](../planning/system-understanding-and-delivery-plan.md)与[空白模板](../toolkit/templates/capability-delivery-review.md)已补充：首选审计归档成功/无维护资格403样例，三个故事/时间线随批整理；本人先预测条件变化再查证，允许查资料；无关提示栏可省略、适用未跑项保留，正式知识随原属主纳入Git、执行实例本地归档，历史基线保留并链接当前后继。能力地图、纵切、故事/时间线实例及本人理解确认尚未执行。技术验证、个人贡献与Git/运行收尾分列，正式规范化待试行复盘，不新增CI门禁或改变业务准入。 |
| 合同与现势投影守卫 | F022补五页source-only引用及单改/混合/改名的planning接线、长期UAA实际产能稳定门、push候选形状/有限语义覆盖；产品PG/签名/CAS及真实接口仍未交。检查范围、红绿/独审与实际集成状态见[记录](reports/module-contract-alignment-2026-11-16.md)。 |
| 版本与环境 | 五仓Go/Node/PG/Redis等升级已随先前PR合main；准确版本由各锁/版本表维护，现有dev/test承接见runbook。本轮不改变运行栈。 |
| 公开入口与文档 | 五仓中英文 README、合成展示及贡献入口已存在。主仓[文档总入口](../README.md)按任务引导读者查现有系统、近期开发和时点报告。文档入口和现行设计、开发、验收、运维说明按实际操作解释简称和步骤。例如从工单查适用规则，或在账号停用后检查旧登录是否被拒。在线演示、品牌迁移和社区运营各随原窗口。 |

固定时点运行证明见[模块细化收口](reports/module-detail-refinement-closeout-2026-11-15.md)和[分档门禁记录](reports/tiered-quality-gates-2026-11-16.md)；既有253验收/81对迁移、UI42 E2E只证明各自准确候选，不能代验未来业务；本批新结果及准确候选见顶部和§6。

---

## 2. 权限模型速查

### 三层鉴权（从粗到细）

| 层 | 机制 | 说明 |
|----|------|------|
| **L1 路由级** | Casbin RBAC | 中间件 BFS 展开角色 → `role::superadmin` / `role::admin` 通配所有；否则匹配 `(role, path, method)` |
| **L2 资源级** | ltree scope | 工单 `org_path <@ ANY(锚点)`（包含于用户 scope 锚点集，锚点经组织表实时解析）；虚拟组/兄弟读写分离 |
| **L3 属主级** | 属主/委托 | created_by / assigned_to 直判；org owner / org_member_role=admin 组织内委托；组内防提权 |

### 权限码清单（Casbin seed 管理类）

`user:create/update/delete/status/assign_role/assign_org/reset_password` ｜ `role:create/update/delete/assign_menu` ｜ `org:create/update/delete/move/member`

> 上列仅为用户/角色/组织管理类速查，完整当前L1词表以 `menus`/`menu_apis` 迁移和路由目录为准。菜单生产写端点已退役，不再列菜单CRUD权限码。工单业务路由先过 **L1路由RBAC**（如ticket:list/create/update等），再过 **L2可见性/L3动作权**；cc/tags等已登记selfService的入口豁免L1业务码，仍由服务端检查读可见或update动作权，不能把自服务豁免推广到全部工单操作。

---

## 3. API 分组速查（`/api/v1`）

本表用于定位IAM、工单与任务代理分组，不穷举Phase5全部增量端点。精确路径与资源读写语义以`internal/router/router.go`的`New`路由注册及对应模块合同为准，不能将本表未列出的端点视作不存在。

| 分组 | 端点 | 说明 |
|------|------|------|
| `/metrics` `/health/*` | Prometheus 文本 + 存活/就绪探针 | 公开（探针豁免信封） |
| `/auth` | captcha（GET，P4-7）+ login / refresh | 公开 |
| 自助（登录后） | logout、auth/password/update、user/profile(+update)、user/menus、user/permissions、user/dicts/:code/items、user/pats（列表/签发/吊销）、user/orgs | 本人 |
| `/orgs`（委托） | delete、members、members/role、members/list、members/scope、members/delete、owners、roles/list、roles/bind、roles/delete | org admin/owner 操作 |
| `/users` | CRUD + status + roles(+按 id 查询) + password/reset + orgs(+按 id 查询) | 管理端 |
| `/roles` | CRUD + menus + permissions | 管理端 |
| `/orgs` | 树 CRUD + move + members | 管理端 |
| `/menus` | **只读**（GET 列表/详情——写接口已随 P4-W1 词表只读化删除，菜单行走种子迁移） | 管理端读 |
| `/dicts` `/dict-items` | 字典类型/项 CRUD（P4-3 管理面） | 管理端 |
| `/notifications` | 通知配置 CRUD（P4-2 管理面） | 管理端 |
| `/audit/logs` `/audit/panics` `/audit/reconcile` | 审计日志查询 + panic 聚合 + 路由对账（P4-8） | 管理端 |
| `/tickets` | CRUD + close + assign + comments + notes + relations | 工单 |
| `/ticket-types` `/ticket-templates` | 元数据（类型/字段/模板）：**读 + 管理**（BK-18 已补 7 写端点：2 POST + 5 PUT/DELETE 整改后均为 POST，`router.go:361-378`） | 读：无专属码；管理：`ticket:type:manage`（L1 通配 admin/superadmin，operator 经类型配置页 AssignMenus 放行） |
| `/v1/tasks` `/v1/runs` `/v1/jobs` `/v1/dead-letters` | 任务管理代理（E-④，三层校验后出站 taskrunner；tasks 组 `/cancel`·`/retry` 动词段 = taskrunner 豁免契约镜像） | task:submit/read/manage |
| `/internal/jobs/callback` `/internal/notify/dead-letter` | 内网回调 + 死信通知入口（AK/SK 验签 GinMiddleware+AKSKFail 统一形态，action 在 body；C10） | taskrunner 内网，默认关 |
| `/compat/echo` | 存量协议兼容判定靶（aksk/compat 验签 GinMiddleware，验签过回显 caller/request_id；standards §3.11 豁免登记） | 存量调用方内网，默认关 |
| `/al/*`（网关反代） | activelist 透传（JWT→限流→审计跳body→Casbin→身份断言→AK/SK 出站签名；menu_apis 000024 权限面） | 批次 B/E13 |

健康检查：`/health/live` `/health/ready`（Phase 1 起）。

---

<a id="migration-map"></a>
<a id="4-数据库迁移地图81-对"></a>

<a id="4-数据库迁移地图82-对"></a>

<a id="4-数据库迁移地图100-对"></a>

<a id="4-数据库迁移地图105-对"></a>

## 4. 数据库迁移地图（106 对）

按 Git 树中同名的 up、down 文件配对，全仓实有 **106 对**迁移（`000001..000108`，空缺 `000093`/`000094`，共 106 个 up 和 106 个 down）。

| 迁移 | 用途 | 阶段 |
|------|------|------|
| 000001 | 初始化：用户/角色/组织/菜单/审计等基础表 | P1 |
| 000002 | seed 初始数据 | P1 |
| 000003-000005 | Casbin 列调整 | P1 |
| 000006 | 唯一索引部分化（users/menus 等，软删友好） | P1 |
| 000007 | seed admin/MCP | P1 |
| 000008 | user_orgs 主键修正 | P1 |
| 000009 | Phase 1 硬化 | P1 |
| 000010 | **ticket 工单表** | 2a |
| 000011 | ticket_visibility 可见性 | 2b |
| 000012 | org_enhance 虚拟组/scope | 2b |
| 000013 | org_delegation owner/成员角色 | 2c |
| 000014 | 审计事件 FK 去 CASCADE | 2c |
| 000015 | ticket_templates | 2a |
| 000016 | ticket_relations | 2a |
| 000017 | ticket_visibility CHECK 放开 `project_isolated`（BK-13，IW1） | 2b |
| 000018 | ticket_type_admin：validate_regex + 类型配置页菜单/menu_apis（BK-18，IW3） | 2a-ext |
| 000019 | org_is_virtual：org_type 四值枚举（1/2/3 实体细分 + 4 虚拟）收敛为 `is_virtual` 布尔——行为消费点仅区分实体/虚拟，1/2/3 细分零代码消费（层级由 path/nlevel 表达）；API 契约 `org_type` → `is_virtual`（前端暂缓期无消费方） | 模型收敛 |
| 000020 | policy_eval_request_id：判定日志表 `policy_evaluation_logs`（B11①/E-①）+ `audit_logs`/`ticket_events` 补 `request_id`（03 §3.4 全链路关联） | M-E |
| 000021 | job_submissions：一表两用（E-④ 提交凭证 + E-② 回调幂等栅栏） | M-E |
| 000022 | task_admin_menus：任务管理菜单 + 权限码 task:submit/read/manage（E-④） | M-E |
| 000023 | job_submissions_params：提交入参快照列（E-④；zhuzhao 权威全量 × taskrunner 排障快照双侧记） | M-E |
| 000024 | activelist_menus：名单管理权限面（目录/菜单/按钮 5 + menu_apis 14 路由，/al 前缀网关侧路径，keyMatch2 :param；批次 B 权限面） | 批次 B |
| 000025 | audit_menu：审计日志菜单 + audit:read 码 + menu_apis 绑定（BK-22 对账发现 GET /api/v1/audit/logs 无权限面注册，补齐） | 批次 B |
| 000026 | job_submissions_claimed_at：回调幂等栅栏原子抢占时刻列（P1-1，并发审查批次；running 陈旧 10 分钟可重认领自愈） | 并发批次 |
| 000027 | ticket_config_version：类型/字段/模板三表 `version` 乐观锁列（P1-3，并发审查批次；version 可选 CAS，nil 保持旧 patch 语义） | 并发批次 |
| 000028 | ticket_relations_normalized：规范化对部分唯一索引（P1-2，并发审查批次；先软删历史双向重复行再建唯一索引，DB 兜底反向判重） | 并发批次 |
| 000029 | ticket_relations_source_index：补 source 前导部分索引（R4，第二轮审查——000028 规范化删除方向索引后，OR 谓词与 ListRelations source 臂退化顺序扫描） | 批次 8 |
| 000030 | BK-18 五端点 PUT/DELETE→POST 整改 | P4-W1 |
| 000031 | B 案词表重排+三新按钮+role_menus 补绑 | P4-W1 |
| 000032 | activelist 三端点标识入 body（整改②） | P4-W5 前置 |
| 000033 | notification_configs 表+菜单（P4-2） | P4 穿插池 |
| 000034 | dict 表+菜单+页面行（P4-3） | P4 穿插池 |
| 000035 | personal_access_tokens（P4-6 PAT） | P4 穿插池 |
| 000036 | ops panic 聚合表+菜单（P4-8） | P4 穿插池 |
| 000037 | system_menu_nest（system 目录嵌挂修正，P1-1） | P4-W3 |
| 000038 | dict_items_route（字典项路由重挂） | P4-W3 |
| 000039 | user_roles_route（GET /users/:id/roles 页面读绑定，P2-5） | P4 收尾批 |
| 000040 | al_data 菜单改名「名单数据」→「活动列表」（2026-10-08 用户拍板） | P4 收尾后调整 |
| 000041 | orgs 读放开：GET /orgs 绑「工单管理」目录（menu_apis+casbin；down 含忠实逆守卫——无其他菜单来源才删，2026-10-12 复核批补） | 权限修复批 |
| 000042 | orgs 读放开·绑定面修正：子页面（ticket_list/ticket_type_manage）补 menu_apis 来源行+casbin 存量补授（重写版：down=menu_apis 维度守卫+顺序承重；AssignMenus 重放回归测试随批） | 权限修复批 |
| 000043 | al 域命名统一：菜单「名单数据」系→「活动列表」系（顶级/活动数据/活动类型；用户拍板，2026-10-13 并行批） | 权限修复批同期 |
| 000044 | 审计操作人快照列（employee_no/real_name，写入时经 users 定格）——行内自描述可归因（归档后无 users 可 join，原仅 username=本地账号名非登录键）；增量列方案不动 username | 用户展示统一批 |
| 000045 | `file_objects` 对象元数据表（phase5 S5 B5-1，05 号 A.3 全文级）——对象本体在 RustFS 本表只存元数据；相对 10 号蓝本三处实施级修正：purpose 显式列（含建单前 \*_create 态）/presign 即写 pending+GC 部分索引/etag 快照列（拍板 1b：代理 If-Match 防重放+304 数据源一列两用）；ticket_attachments 关联表随 B5-3（000046 对账取号） | phase5 B5-1 批5 |
| 000046 | `ticket_attachments` 工单附件关联表（phase5 S5 B5-3，05 号 A.3/10 号 §3 蓝本）——tickets 级联删行（对象本体 GC 收）/file_objects 不级联/UNIQUE(ticket_id,file_object_id) 防重绑；建单前绑定（attachment_create 悬挂态）由 CreateTicket 同事务落绑本表 | phase5 B5-3 批1 |
| 000047 | `file_objects` 追加 `owner_kind VARCHAR(30)` / `owner_id TEXT` 两可空列（phase5 S5 随行件——05 号 A.3 随行件迁移段）：通用归属引用（ticket/user，后续 script_package/run/ingest/export 复用），零回填、无 FK、不预建索引；写侧同批——ticket 态 confirm/建单落绑内联填 ticket、avatar bind 填 user；**A2 先建先占**（B5-6 KV 原口径 000047 顺位 000048） | phase5 B5-4 后端首件（2026-10-20） |
| 000048 | `system_settings` KV 表（phase5 S5 B5-6 配置化）+ 设置管理页 menu_apis 种子（system_setting/system_setting_update）；存储限制为首个消费者（五键 catalog：max_upload_bytes/max_attachments_per_ticket/max_presign_batch/allowed_mime_types/orphan_gc_days——最后一键 2026-10-21 收口后评审批补） | phase5 B5-6（2026-10-20；000047 让位顺位） |
| 000049 | `file_objects` deleted 态部分索引 idx_file_objects_deleted（GC 二扫 ListDeleted 收敛扫描——双审计 F-A7；维护成本极低直接建收口） | phase5 S5 双审计拍板批（2026-10-21） |
| 000050 | `system_settings` 追加 `version BIGINT NOT NULL DEFAULT 1`（F-D2 乐观锁——并行审计挂起项收口：Update 走读版本→条件更新 version+1 的 CAS，expected_version 非空时严格校验并发冲突 400；存量行回填 1） | 五批审计 P2 收口批（2026-10-21） |
| 000051 | `ticket_type_fields` 追加 `field_meta` JSONB 列（phase5 S1 B1-3——01 号附录 A.2 方案 b：formula/扩展元数据承载列，与 field_options 分列防混载；零回填 NULL 兼容） | phase5 S1 B1-3（2026-10-22） |
| 000052 | impact 端点归位管理组绑定——`menu_apis` 补 `/ticket-types/:code/fields/impact` GET + casbin 存量回填（授权可重建 000042 同款模板——B1-7 批2） | phase5 S1 B1-7 批2（2026-10-22） |
| 000053 | `message_templates` 消息模板表（code UNIQUE/subject+body 占位符/variable_schema/version 乐观锁）+ **种子模板三枚**（created/assigned/closed 通知——仅编号+标题+链接防越 L2） | phase5 S6 B6-3（2026-10-22） |
| 000054 | `message_log` 发送记录（biz_type+biz_id 域无关键/body 渲染正文存档）+ `message_rules` 订阅规则轻表（biz_type+event_action UNIQUE/recipient_type/fixed_recipients）+ **种子规则二枚**（assigned/closed→assignee）+ 模板管理端点 menu_apis 正式绑定（撤 catalogExempt 过渡态） | phase5 S6 B6-5/B6-6（2026-10-22） |
| 000055 | 消息管理四端点（logs/rules GET·POST·delete）menu_apis + casbin 正式绑定（撤 catalogExempt 误挂——000052 同款模板） | phase5 S6 B6-6（2026-10-22） |
| 000056 | `notification_optouts` 用户通知偏好轻表（UNIQUE(user_id,biz_type,event_action)——'*'=全域静默档） | phase5 S6 B6-4（2026-10-22） |
| 000057 | `tickets.human_key` VARCHAR 列+按日唯一索引（TK-yyyymmdd-NNNN——`internal/pkg/humankey` 前缀注册表生成器，CREATE SEQUENCE 幂等+冲突重试 ≤3；phase6 RISK- 同件复用） | phase5 S6 §5.3 随批件（2026-10-23 f055c60） |
| 000058 | `message_templates.is_system` 列+种子模板标 true（B6-3 增强批——种子只读语义：Update/Delete 双拦 92503） | phase5 S6 B6-3 增强批（2026-10-23 c309ca7） |
| 000059 | 消息管理 **8 端点**（/message-templates+rules+logs 域）menu_apis+casbin 自 ticket_type_manage **重绑 system_notification**（拍板 B 终版——通知中心独立权限面；system_notification 菜单 API 总数 12=4 通知端点+8 消息端点——v3 审计 R-3 勘误：原"12 端点"系菜单面口径混入端点面） | phase5 S6 外审 F-2-4（2026-10-23） |
| 000060 | `message_rules.version` 乐观锁列（微批 A——06 号 A.5 设计原文欠账收口；upsert 携陈旧 version → 92506/409 不静默覆盖；对齐 000050/模板 CAS 全仓惯例） | phase5 S6 微批 A（2026-10-23） |
| 000061 | `message_rules.template_code` 补 FK → message_templates(code)（Y-3——删除守卫语句级原子≠事务级无窗口，FK 封悬挂引用穿透；防御性 DELETE 兜底存量悬挂行后 ADD CONSTRAINT；down 对称 DROP） | phase5 S6 v3 审计 P2 收口（2026-10-23 d0f3052） |
| 000062 | `ticket_cc` 抄送表（phase5 S10 B10-1——10 号附录 A.3 ①：role 预留 cc/participant 防 ticket_participants 双表[拍板点 2]；UNIQUE 幂等 + idx_ticket_cc_user 供 GetFilter 第四 OR 支反查）+ 种子模板 ticket_cc_notify + 种子规则 ticket.cc_added→recipient_type=cc（S6 规则面零新通知代码） | phase5 S10 B10-1（2026-10-24 111d007） |
| 000063 | `tags` 通用标签表（phase5 S10 B10-2——10 号附录 A.3 ②：entity_type+entity_id 泛型挂载，phase6 风险事件复用零改；默认共享[拍板点 6]；UNIQUE 幂等 + entity/tag 双索引） | phase5 S10 B10-2（2026-10-24 caa80fe） |
| 000064 | 节点超时+催办四件套（phase5 S10 B10-4）：`ticket_types.transition_meta` JSONB（state 级 timeout/escalation——S3a 后 from>to 键复用）+ `tickets.status_changed_at`（E-2 拍定 UpdateStatusTx 咽喉同写；存量 updated_at 近似回填）+ `tickets.escalation_supervisor_id`（E-1 拍定人工指定催办上级——dd §31）+ `ticket_reminders` 水位侧表（F-3-7）+ 活跃单部分索引 + 种子模板/规则两枚（ticket.timeout→cc / ops.cron_failed）+ cron-status menu_apis 绑 audit_log | phase5 S10 B10-4（2026-10-24 62c03c2） |
| 000065 | 工单导出端点绑定：GET /tickets/export 绑 ticket_list 页面行（S10 B10-5——查询类 GET 与列表同受众；BK-21 导出不越查询可见性） | phase5 S10 B10-5（2026-10-24 dcdd757） |
| 000066 | 动作清单只读端点绑定：GET /jobs/actions 绑 task_center 页面行（S4 B4-1——task:read 码受众=operator 提交选单口径；与 /jobs 数据面 admin 专属语义分离） | phase5 S4 B4-1（2026-10-24 80adb2c） |
| 000067 | `intel_cache` 情报缓存表（S9 B9-1——UNIQUE(intel_type,归一化 query_value)+expires_at 普通索引[P0-3 口径]）+ intel:query 码+intel_query 菜单行（本段唯一新码） | phase5 S9 B9-1（2026-10-24 1d6cf39） |
| 000068 | 统一转换端点绑定：POST /tickets/transition + GET /tickets/:id/transitions/available 绑 ticket_list（S3a B3-1——L1 与既有操作同受众） | phase5 S3a B3-1（2026-10-24 3d3f320） |
| 000069 | `assignment_rules` 自动分派规则表（S3a B3-2——03 号 A.2 DDL：type_code+priority 命中索引/keyword LIKE/决议③ 写侧校验） | phase5 S3a B3-2（2026-10-24 5070b59） |
| 000070 | 分派规则 CRUD 路由绑定：/assignment-rules 四端点绑 ticket_type_manage（S3a B3-2——零新码权限沿用） | phase5 S3a B3-2（2026-10-24 5070b59） |
| 000071 | SLA 层 0.5：tickets.sla_due_at 激活（模型 A——死字段复活存量清零）+ 过期部分索引 + ticket.deadline 种子模板/规则（S3a 随窗件——gap2 确认 W15 顺带） | phase5 S3a（2026-10-24 39ea17f） |
| 000072 | `notifications` 站内通知表族（S6 二期 B6-7——title+link 入站即渲染/行级 read_at 第一档/未读部分索引）+ message_center 菜单行（inbox:read 码）+ 三读面路由绑定 | phase5 S6 二期 B6-7（2026-10-24 8df6105） |
| 000073 | 分派规则管理页菜单行 `ticket_assignment_rules`（ticket_manage 下，权限沿用 ticket:type:manage）+ 四端点再绑本页（S3a B3-2 补遗——页面 ui 45a72256 落成却无种子成孤岛页，E2E 补齐批核出） | phase5 E2E 补齐批（2026-10-25） |
| 000074 | phase5 三页 role_menus 回补：intel_query / message_center / ticket_assignment_rules 绑 admin+superadmin（000031 惯例——000067/000072 建行漏绑致全员不可达、铃铛 /messages 404） | phase5 E2E 补齐批（2026-10-25） |
| 000075 | 分派规则三写端点迁按钮行 `ticket_assignment_rules_write_btn`（权限码沿用 ticket:type:manage，绑 admin+superadmin）+ 从 ticket_type_manage / ticket_assignment_rules 两页面行摘除 + 非管理角色三写 casbin 清除——**L1 越权修复**：000070 把写端点挂页面行违反 W1 B 案「页面=读/写挂按钮」，viewer 预设即持建/停/删规则权（POST 实测 400 过 L1 非 403） | phase5 E2E 补齐批二程（2026-10-25） |
| 000076 | 消息中心自服务化（G-23 实施）：message_center 菜单行 visible=false 惰性化（不删行防自增 ID 漂移）+ 摘除 inbox 三端点绑定 + 解绑 role_menus + 非管理角色残留 casbin 清除；同批 router 把 inbox/read/read-all 移 selfService 组（严格自数据——与 /badges 同性质）+ catalogExempt；ui 加 /messages 常量路由（铃铛对全员渲染，路由不能随菜单绑定） | phase5 E2E 补齐批三程（2026-10-25） |
| 000077 | 字典/通知配置写端点迁按钮行（G-26 对账收口）：system_dict 页面行 6 写 → `dict_write_btn`(dict:manage)、system_notification 页面行 8 写 → `notification_write_btn`(notification:manage)——两按钮行建行即空绑；含 000031 ② intent-preserving + 非管理角色残留写 casbin 清除。重扫后页面行挂 POST 仅余 ticket_list transition（000068 设计内「与既有操作同受众」） | phase5 E2E 补齐批三程（2026-10-25） |
| 000078 | 删 message_center 菜单行（G-23 收尾）：000076 惰性化留下的"幽灵项"在角色分配树可见可勾却无效；复核往返语义后补删（行在两次全量 up 终态均不存在=零漂移，000073 删叶子行先例）+ inbox:read 码随行退役；down 回种 000076 终态（visible=false 零绑定） | phase5 E2E 补齐批四程（2026-10-25） |
| 000079 | notify 动作默认路由种子：ticket_action_notify 模板 + ticket.action_notify 规则（cc 档收件人）——**翻案**「无种子默认静默」为接受偏差的 S3a 登记（2026-10-26 拍板：显式配动作而静默是坑；删规则即静默）；同批代码使动作 params.template 透传覆盖规则默认模板 | phase5 通知面收口批（2026-10-26） |
| 000080 | 存储用量越限告警种子：ops_storage_usage_alert 模板 + ops.storage_usage_high 规则（fixed+空收件人=管理员配置后生效，同 000064 惯例；事件源=storage_usage_sample cron 阈值跃迁） | phase5 收官观测批（2026-10-27，C-6/G-3/C-16） |
| 000081 | 设置恢复默认端点绑定：POST /api/v1/system/settings/reset 挂 system_setting_reset 按钮行（000048 惯例三件套：按钮行+menu_apis+role_menus admin/superadmin）+ 删 system_settings 覆盖行回 config 出厂值（幂等） | phase5 设置页走查批（2026-11-03，0081f2d——本行 2026-11-04 补登） |
| 000082 | audit_archive维护任务准入事实：核心预写不可改task/action/params/principal/批准窗口；不为旧task行回填授权、不表示执行成功 | F2a/AUTH-02/06存量窄修（2026-11-17，本地82对往返及253验收通过，未部署） |
| 000083 | C05 用户安全代际、Redis 投影确认水位、原操作回执及待同步意图 | 第 1–3 项隔离验收通过，基线 PG 版本 83 |
| 000084 | 不可变工单定义、稳定字段身份、发布指针和工单定义引用。可发布的 v83 类型保留切换时的建单规则，历史工单引用留空 | D01 |
| 000085 | 规则发布计划、回执、发布按钮与受权表单 API | D01 |
| 000086 | 可信旧票补绑证据摘要和不可变回执 | D01 |
| 000087 | 工单业务修订和证据转换幂等回执 | D02 |
| 000088 | 按工单读可用动作与绑定字段的 GET 授权 | D02 |
| 000089 | 风险来源、登记、核实历史与授权目录，隔离候选 | D08/D09 |
| 000090 | 个人派单目标、预览、批次回执与在办票唯一约束，隔离候选 | D10 |
| 000091 | 分派代次、首次接单与站内提醒持久意图，隔离候选 | B2 第 8 项 |
| 000092 | 逐项证据、复测、风险接受与原操作回执，隔离候选 | B2 第 8 项 |
| 000095 | 复测继任写入入口、当前复测责任、交接逐项历史及票修订 | B2 P1 隔离候选 |
| 000096 | 在办票到期风险接受接续按钮与写入目录 | B2 P1 隔离候选 |
| 000097 | 模拟目录批次水位、部门投影和运行回执 | D06 首切片已合入 |
| 000098 | 模拟员工和部门绑定及操作回执 | D06 第二切片已合入，第三切片复用 |
| 000099 | 两条改权操作的事务回执、不可变审计事实和补送租约 | 第 10 项候选，存在审计或回执时保留迁移 |
| 000100 | 模拟员工明确离职的来源标记，约束本地启用 | 第 10 项候选，沿用 C05 投影 |
| 000101 | 工单与清单任务原号回执、派发意图、清单事件收件及运行授权 | B3 第 12–14 项候选，部署开关默认关闭 |
| 000102 | 复核消息原事实关联、模拟渠道绑定、投递、尝试和提供方事件，含模拟模板种子归属与预览权限 | 第 15 项候选，已验隔离往返和模板依赖预检，有投递或复核历史时保留迁移并前修 |
| 000103 | 签名风险接入批次、钉版输入、原批和逐项结果，新增已应用观察的风险索引 | 第 16 项，存在接入回执时保留迁移 |
| 000104 | 风险误报限期抑制、授权读取和按钮目录 | 第 16 项，存在处置或抑制历史时保留迁移 |
| 000105 | 工单类型查看策略、指定角色、统计 API 授权 | 存量类型继承原范围，受限类型存在时阻断降级 |
| 000106 | 撤回资格、转办/撤回操作回执及按钮授权 | 已有 `cancelled` 规则或实例冲突时阻断迁移，有回执时也阻断降级 |
| 000107 | `risk_associations` 按有序双端 ID 唯一，`risk_operations.association_peer_id` 将确认回执绑定到该对风险。查询接口绑定风险列表，写接口绑定核实按钮。 | 第 21 项 B1 跨来源风险人工关联，持久关联或回执须保留。[回退条件与恢复实测](../ops/runbook.md#b1-risk-association-rollback) |
| 000108 | 工单配置晋级目标标识、不可变回执、配置读路由及独立导入按钮 | 不默认授予导入，存在成功回执时阻断降级 |

> **编号规则**：A2（2026-08-31）规定先启动的候选占用编号。新迁移从 `000089` 起核对实际占用和本表。 [候选验证记录](reports/phase6-b2-stage5-acceptance-2026-11-22.md) · [编号演进历史](archive/project-control-history-2026-11-08.md#迁移编号演进原文)

---

## 5. 测试与门禁体系（你的"一键验证"）

| 门禁 | 命令 | 覆盖 |
|------|------|------|
| 单元测试 | `make test-unit` | 默认build标签、全internal包、race；数量依受测快照，历史121函数为2026-09-14时点 |
| 集成测试 | `make test-integration` | 需 PG/Redis |
| 覆盖率 | `make test-cover` | 覆盖率报告 |
| **全量验收** | `make acceptance` | **四档链式门禁**（经 2c 脚本）：phase1（27组、当前124断言）→ 2a（68）→ 2b（26）→ 2c（35）；精确范围见本页当前测试基线 |
| 分档入口 | `make acceptance-2a` / `-2b` / `-2c` | 单档运行（-2c 含全部上游回归） |
| 其他 | `make lint` `build` `swag` `benchmark` | 静态检查/构建/文档 |

**用法建议**：完整适用门禁验证已有基线；同时审阅变更说明、开放缺陷和本批权限反例的红绿证据。`make acceptance` 绿色及覆盖率趋势不能单独证明权限正确，也不能关闭未进入产品回归的发现；所有者可据可审摘要验收，不必逐行通读代码。

---

## 6. 当前健康状态（遗留问题追踪）

<a id="b1-risk-association-evidence"></a>

### 2026-12-02 收口获选条件项：B1 跨来源风险人工关联

Core 候选 `a3c98e4` 在隔离环境用普通账号经实际 HTTP 接口确认一对风险，从两端各读回一条关联。正反同号重放及按操作号查询均取回原回执，数据库中只有一对关联和一笔确认操作。两侧风险、来源、指纹、负责人、工单、资产和证据的联合摘要在确认前后一致。撤去一端组织资格后，可见端返回空列表及 `total=0`，访问另一端、读取原回执和新号写入均返回 404，新号没有留下操作记录。

PAT 吊销后新请求被拒。JWT 登出后，持同一令牌的新请求也被拒。已准入并在等待风险行锁的请求则在取得锁后通过复核并提交。受控实库竞态测试通过 8 个 B1 用例和 9 个相邻用例，覆盖严格到期、等待原回执对端行锁及拒绝后的事务回滚。独立空库的 105 对迁移往返在脚本选定的表上零漂移。[000107 回退与备份恢复](../ops/runbook.md#b1-risk-association-rollback)

业务窗口 `d2e554a..a3c98e4` 的整窗 `commit-lint` 因浅历史无法建立精确范围而拒绝。正式全仓集成、四档验收、当前安全扫描、UI 组合及主线验证仍待分别核验。

### 2026-11-27 第 11–14 项复验修复

四仓第 11–14 项原交付已合入主线。Core 补修候选完善实际签名身份的原号对账和在途排空。工单预检与发布校验固定任务参数。B1 将服务认证失败归为依赖不可用，已准入的合同不符归为 409。原验收报告继续记录当时的制品和范围。 [修复计划](../planning/phase6-b3-b1-repair-plan.md) · [B3 停接操作](../ops/runbook.md#66-b3-停接与原号对账)

### 2026-11-26 B3 第 12–14 项候选

固定工单动作在版本化转换事务中保存原工单修订和待派发任务，按稳定任务号查询并补交。清单写入按当前准入与版本条件保存原号回执，监控类型的获权变化通过受控推送产生只读任务。完整接受范围以隔离运行证据为准。 [实施与验收计划](../planning/phase6-steps12-14-b3-plan.md)


### 2026-11-25 B2 Core 合入前门禁复验

Core 短分支更新了触发 GO-2026-6974 的 OpenTelemetry 依赖，并将串行竞态集成测试的包级时限从 10 分钟调至 15 分钟，GitHub Actions 作业仍限 30 分钟。首次远端复验通过 Core 源码和 Linux amd64 二进制扫描，33 个集成测试包通过，原超时包 `internal/service` 用时 10 分 38 秒。 [Core 草稿 PR #40](https://github.com/tracerbiubiubiu/zhuzhao/pull/40)

同次复验中，rclone 辅助工具的源码与镜像二进制扫描均在独立模块所选的 OpenTelemetry Trace `v1.45.0` 命中同一公告。本次将该模块的 Trace 和所需的 Log API 固定到 `v1.47.0`，保留 rclone `v1.76.0` 与 Go `1.27.4`。本机复跑源码扫描，并从按原 Dockerfile 重建的 Linux amd64 镜像提取二进制完成扫描，两项均通过。 [首次 rclone 扫描](https://github.com/tracerbiubiubiu/zhuzhao/actions/runs/45616549528/job/139213464516)

### 2026-11-25 Claude 两轮只读审查（风险抽样）

本次为只读审查，未改动产品代码，同日已按交叉复核修订。审查基线是 phase6 候选：主仓 `d9240575`、UI `7253992c`，其余三仓为各自的 main。

**已确认的事实：**
- **C05。** 作为对照的原 main `8bbe47d7` 的认证行写的是“C05 通过联合验收”。该提交的入口认证已按数据库事实拒绝已停用账号和代际不符的令牌。以下操作进入守卫事务后缺少本次凭据复验，涉及令牌代际、PAT 状态和有效期：
  - 账号停用、重新启用、删除和管理员重置；
  - 按原操作号只读查询。

  审查时，修复提交 `d7261c51` 尚未推送。该提交已包含在 phase6 候选 `d9240575` 和本次合并中。
- **B2 第 6–9 项。** 进入 phase6 的 PR 检查已经通过，但签收证据有缺口：
  - 验证树只有悬空提交指向，已推送的合并提交比验证树多改了 36 个产品文件；
  - 审查时，已推送合并提交与 11-25 补修组合分别缺准确签收记录。2026-11-25 后续复核已补齐 Core `d9240575` 与 UI `7253992c` 的本地隔离证据，所有者已确认签收该固定组合。早先合并提交仍按其各自的运行证据判断。
- **迁移缺号。** phase6 上迁移编号缺 000093–000094，没有登记。

以下为**审计建议，是否作为开工条件待所有者裁决**：
- **第 10 项开工前：**
  - 确认本批合入安排和最终签收人，核对合并树；
  - 按名称登记隔离栈和在途台账；
  - 逐个工作包追溯第 10 项的授权。
- **第 12 项开工前，补报告 §2.2 的 5 项：**
  - 任务动作白名单；
  - 服务间身份按路由区分，签名升级到 v2；
  - 后台服务主体的授权模型；
  - 最小 R01 与统一回执；
  - 堵住旧读入口的旁路，并给敏感写留下审计事实。
- **入网前：** 离线包和单例失格退出还不满足条件；回退已有手册步骤，缺带数据的回退演练。

[审查报告](reports/phase6-plan-and-five-repo-audit-2026-11-25.md)

### 2026-11-22 B2 隔离联合验收与工单规则接续

所有者确认优先准备人工漏洞整改（发布验收点 B2）。首批计划用同一模拟漏洞影响同一责任人名下两台资产验收一张工单，逐台提交证据和复测。增加同一漏洞不同责任人、不同漏洞同一责任人的分单用例。团队归属不作为分单条件。真实试用只办理本次按指定整改类型创建的工单。升级前已经存在的工单，另用合成记录在测试环境验证兼容。附件在需要时上传，两位主管共同批准延期留到后续。

首批只派给具名个人。按责任人的部门汇总时，当前待办取现在的部门，历史报表取派单成功时记录的部门。首批验当前待办归属并保留历史统计所需记录，完整历史报表随后续指标工作交付。[个人派单与部门统计](../planning/phase6-b2-kickoff-plan.md#个人派单与部门统计)

所有者批准第 1–9 项在独立测试环境实施，第 3、5、9 项分别验收。第 1–3 项已用 G04 准备的隔离资源实测。Redis 同步失败时，C05 从数据库认定已停用并拒绝旧凭据。C04 实测转派后原办理人可查看，保存被拒且业务记录保持原样。真实试用另批。 [联合验收记录](reports/phase6-b2-stage3-acceptance-2026-11-22.md) · [两张验收卡](../planning/phase6-b2-acceptance-cards.md)

第 4–5 项已合入并通过隔离联合验收，覆盖工单按绑定规则办理、可信旧票补绑、缺规则受权只读及证据原子提交。第 6–9 项继续在外部完成。 [第 4–5 项验收](reports/phase6-b2-stage5-acceptance-2026-11-22.md) · [接续计划](../planning/phase6-b2-kickoff-plan.md#风险登记到全链验收)

工单已能记住创建时的发布规则，并在转换时收齐证据。下一段补风险负责人按资产通过或打回，并验证风险接受由另一位获权人员批准、待批准时拒绝关单。两位主管共同批准延期归 E03，通用审批等 S3b 有真实场景再做。单路自动操作、限定审批、可复用的人工任务和并行流程各自评估。 [引擎能力与审批分期](../phase6/ticket-module-detail.md#11-常用流程能力与-b2-边界) · [产品升级方向](../phase6/ticket-module-detail.md#14-产品升级空间与演进方向)

### 2026-11-20 Phase 6 开工前设计债务

- **发布钉版与存量合同**。开工前，Create、Transition、ListAvailableTransitions 均消费当时的类型配置。本轮独立候选已改建单绑定发布版。办理与可办动作仍需接入绑定规则，所选旧单回填和旧端写策略继续按原合同验收。
- **带证据办理与复核**。转换已有状态/SLA/事件事务，字段补丁、有效附件、当前风险复核权与持久后继仍待本批接入。验任何必需环节失败零提交，逐项风险复核与票终态一致。
- **参与资格、域通知和真实接入**。补启用范围的独立 CC 管理、当前复核和收件资格。权限、待复核和证据在真实浏览器核对。完整来源、消息和生产门仍待实际提供方与环境验收。
- **后继工程账**。完整画布、条件路由、跨环境晋级、全站体验、指标和专业协作按现有包继续。同名状态最小迁版随 D01 定义交付，删状态完整迁版归 Phase 7。此次将原首版未计引擎子项前移，相关债务保持开放。 [设计与证据](reports/phase6-detailed-design-audit-2026-11-20.md) · [排期和扣重](../planning/intranet-uaa-release-schedule.md)

- **漏洞整改代表场景**。合成情报、CMDB、HR 和消息作为开发及隔离验收输入。一次接单超期、逐风险复测、派单依据和真实启用分门已补设计，定级策略、两侧主管延期和真实提供方仍待所选窗口定稿及产品验证。 [增量审计](reports/phase6-detailed-design-audit-2026-11-20.md#6-漏洞整改代表场景增量审计)
- **三项设计确认**。内网 adapter、数据与任务共同通道、漏洞整改权限的现状、设计归属与启用条件已归档。待交接线按各自验收窗口继续。 [审计交接](reports/phase6-detailed-design-audit-2026-11-20.md#7-三项设计确认与审计交接)

### 2026-11-20 内网试用和首发债务顺序

以下以[当前五仓基线](../planning/intranet-uaa-release-schedule.md#1-主线对账与剩余工日)为准。后续小节保留历史时点。

| 优先顺序与归属 | 当前已交和开放边界 | 关闭条件 |
| --- | --- | --- |
| 1 · P1 · C05 停用与会话投影 | 自助改密旧证明的条件写已交。`internal/service/user_service.go` 的 `UpdateStatus` 仍经 `AfterIAMCommit` 撤销会话，`internal/middleware/jwt.go` 的 `JWT` 依 Redis 撤销状态。停用已提交而撤销未收敛时，仍有旧会话通过的条件窗口。静态确认。 | 真实试用前验故障/重启下的 AT、RT、文件会话及适用 PAT，验证拒绝和安全恢复。持久代际、原子回执、重放与投影恢复沿 C05。 |
| 2 · P1 · C04/F017 当前授权与必需本地审计 | `internal/service/ticket/iam_command.go` 的 `withHTTPCommand` 已守现有选定 HTTP 写路径。实际凭据代际和策略 revision、风险新增写方及后台动作覆盖仍开放。`internal/service/user_service.go` 的 `SetRoles`、`internal/service/rbac_service.go` 的 `AssignMenus` 还须兑现 F017 同事务本地审计。 | 实开入口验撤权先提交、合法独立来源、当前执行资格、审计故障零提交及单实例恢复。全资源与多副本分别验收。AUTH-01/02/07 已交窄修按候选画像出复验证据。 |
| 2 · 启用条件 · D03/TICKET-D01 新增抄送 | `internal/service/ticket/cc_service.go` 的 `addCC` 已接守卫，仍保留旧自加读资格分支。独立参与人管理授权与 F019 的已确认行为还有差距。 | 新增（含本人）无管理授权时零写。已有合法关系保持，可按原合同退出自己的手工抄送。实际旅程不用该入口时按已批准条件在服务端关闭。 |
| 3 · 条件性 P1 · C03/F2b、TD/AD 的对象权与实际效果 | 维护资格、取消迟到副本、坏快照隔离、实际表补列和只读诊断已交。TR 通用路由和 AL 网关目前仍主要依路由授权及验签。受限对象的当下读/写、字段保护、效果未知和跨仓回执仍开放。 | 开放受限任务和清单前验不同组织/服务身份的路由及对象反例、所选写方重验、重启/重投零重复效果和 Q09 真实自动化批准。 |
| 4 · 正式启用阻塞 · D15/MH/MR | 站内信、现有规则校验及偏好/发送记录失败可见已有窄修。`internal/pkg/channelsender/port.go` 的 `UIPStubSender.Send` 在 release 仍缺实际 HTTP 实现，现行 hook 还需持久应发与对账。 | 实测一条真实渠道、合法收件范围、受理与送达的证据、失败/未知恢复及备用处置。 |
| G05/E09 与 Q12 目标发布 | 主仓及 TR 停机预算修复已交，AL 默认编排与目标组合停机仍需验证。已有代表性恢复和组件锁。 | 目标环境校验制品、安装/回滚、实际排空与接管、备份恢复和告警的可操作证据。 |
| B4 后仅 SSO、本地授权 | 已选为 UAA 研发主线并拆分四项任务；独立净估和真实认证条件待核。 | 本地核心稳定，合成登录及本地改权通过，内网实测身份绑定、会话失效、故障与退出并获批。 [验收计划](../planning/uaa-sso-local-authorization-plan.md) |
| B5 企业纳管（条件路线） | 公司要求纳管或所有者另行批准后立项；公共合同和离线 mock 可复用，产品 P/R、真实接入与切换未交。 | 已验本地核心稳定，按 R01–R11 得到真实测试、批准映射与应急退出、正式切换和观察。 |

非阻塞后继按原归属承接。配置旧客户端稳定 ID 的强制窗口、菜单集合变更后恢复同值的检测、附件历史归属回填、真实情报接入时的桩结果区分、仅有 API 的工单模板发起体验继续开放。随启用画像确有消费时进入对应 U04/U06、C02、U05 或发布复核。 [余项交接](reports/audit-remainder-2026-11-20.md#保留依赖与验收条件)

### 2026-11-20 全文审计余项

[逐项交接](reports/audit-remainder-2026-11-20.md)登记本轮现有写路由的守卫、配置消费者、消息处理、引用保护及前端旅程。完整身份凭据、策略代次、任务未知效果、持久通知、真实接入与恢复继续使用各自工作包的前置和验收。上一轮小节保留其时点与当时范围。

### 2026-11-20 Phase 6 Web 易用性复验

[两轮浏览器复验](reports/phase6-web-ux-audit-2026-11-20.md)登记待办链接刷新丢查询、工单回退丢筛选、键盘入口、覆盖层、窄屏与主题实测。发现待处理，工单日常界面和管理配置重设计分别沿 [U03/U04](../phase6/ticket-module-detail.md#6-u01u07-页面与状态详细合同)交付。U02/U07 承接共用界面与验收样板。

### 2026-11-20 审计修复续批边界

本批覆盖 C04 的 HTTP 工单更新、状态转换，以及 C05 自助改密的旧证明窗口。其余工单写面、后台动作、持久安全纪元与可靠会话投影仍沿 C04/C05 追踪。新界面传递工单配置稳定身份和版本、字典父身份及菜单原集合；旧请求保留兼容，菜单同值恢复不能由原集合识别。字典跨模块引用写方仍待协同。任务对账只观察持久账本与队列，业务效果未知时由属主人工核查，C03/F2b 原合同继续适用。存储异步水位通知保持尽力投递，可靠通知仍有独立出口。运行沿单实例，目标环境实际接管、HA 和发布门随原计划验收。

### 2026-11-20 存量修复计划主线复核

启动枚举窄修、任务执行代次与数据库优先取消、工单双端关联读取及提交快照均已合入。任务结果未知与迟到投递清理、C04 写侧撤权提交顺序、C05 凭据版本、F0 容器停止预算、字典引用写方协同、模块校验与可靠通知仍须按启用范围逐项验收。五仓源码、旧证据边界和同类发现见[全文复核](reports/audit-repair-ledger-recheck-2026-11-20.md)。

### 2026-11-19 五仓存量整改合入

四个实现仓的修复已合入各自 `main`。范围覆盖 AL 普通编辑保真与状态版本、全量导入文件尾校验、字典启停备注及删除目标版本、工单双端关联读取与附件引用、任务取消与投递账本的当前执行代次、补偿扫描及启动配置。Q09 已进入首版正式出口的机器条件，合成开发与人工风险试用沿各自准入。[本轮整改计划及验收证据](../planning/audit-repair-plan-2026-11-19.md#合入与验证证据)

C04 事务级撤权提交保证、字典引用写方协同、任务效果未知对账、G02 和正式生产准入继续跟踪各自合同和验收。

### 2026-11-19 F0失锁收尾

主仓将正常停止与所有权取消独立处理。检测到PG锁会话丢失即取消请求、判定日志刷盘、领域事件订阅与脱离请求的审计等尽力写入。正常SIGTERM保留HTTP及判定日志排空。Redis读取队首时登记批次令牌，裁剪时原子核对，已持久化行可由接管实例续消。复现含旧确认裁掉后继批次、直接失锁、SIGTERM中途失锁；接管以同一独占PG与Redis验证。普通档四阶段验收251项通过、82对迁移往返零漂移，默认语句覆盖率20.9%→21.5%。原始材料ID为`maintenance/f0-lost-owner-shutdown-20261119/`。PG已提交而尚未确认的行仍可重放，内存暂存和在途事件可能丢失。运行继续采用单实例和受控重启，HA与其余工作包按[前移计划](../planning/audit-repair-plan-2026-11-17.md)追踪。

[主仓 PR #23](https://github.com/tracerbiubiubiu/zhuzhao/pull/23) 已合入 `d25367c`，合并树与受测提交 `9f92807` 一致，分支与 PR CI 均通过。该次 main CI 的提交规则拒绝了 GitHub 默认合并标题，原失败记录保留，后续合并显式提供符合仓库规则的标题和正文。实际目标环境接管仍须按[部署约定](../ops/deployment.md)验收。

### 2026-11-18 UI错对象写入修复

本地UI候选 `259c61cb` 将 MyOrg 的名册和委托写入绑定组织、页码和请求世代，工单类型保存绑定编辑会话并隔离画布撤销历史，字典操作锁定当前类型、条目和已确认的写入目标。MyOrg和字典新增26项错序单测，原真实旅程保留。状态图新增真实浏览器错序和撤销场景，并回读两种类型的状态、元数据与版本。最终前端六件门禁通过，396单测、49项真实栈E2E，零失败、跳过或重试。供应链检查沿用已接受的picomatch单项例外。真实栈临时资源已回收，原9个运行对象对账一致。

提交复核续补 `55a85694` 恢复 MyOrg 当前卡片回读，补齐字典写后重读、同版本删除确认及失败时的草稿恢复，隔离状态图旧预检错误提示。最终本地候选再次全过前端六件门禁，含405单测、49项独占真实栈E2E，零失败、跳过或重试。复核红绿与清理收据归材料ID `maintenance/pass8-target-write-20261118/review-followup/`。

本批验证范围限于当前三个编辑入口和既有回归组合，后端授权与跨客户端并发仍归现有服务端合同。当时配置与 F2a 后继仍开放，已合入的窄修和当前待修边界见上方两节。Phase 6 后继仍按原工作包跟踪。F0失锁收尾见本节，分批完成条件见[分批承接](../planning/audit-repair-plan-2026-11-17.md#6-2026-11-18-同类复核与分批承接)。材料ID `maintenance/pass8-target-write-20261118/`，包含本地构建、红绿、真实结果、初次测试夹具超时及清理收据。

### 2026-11-18 UI交付与依赖风险

角色菜单整体替换已补双读取/精确回填就绪门及同角色重开世代隔离，本地370单测与完整48真实栈E2E通过，准确PR/main状态见当前摘要。`picomatch@4.0.7`的[GHSA-fc5q-39xc-vjpf](https://github.com/advisories/GHSA-fc5q-39xc-vjpf)由所有者接受为开发期`accepted_open`，并非修复；pnpm原生`audit.ignore`只列此公告，其他公告仍阻断。后续开发/构建时随正常依赖审计检查官方修复或兼容升级，可用即升级并去除此项，正式使用前复核；没有每日调度、额外回补/换库研发或日期硬阻断。详细范围归[UI测试指南](https://github.com/tracerbiubiubiu/zhuzhao-ui/blob/main/docs/guides/testing.md#开发期已接受的依赖公告)。本次不关闭审计70条总账，恢复后再次出现的单实例资格失效仍按上方运行边界保留开放。

### pass8复审补修与状态口径

当前已合baseline与新增补修分别记账。PLAT-R01/02、TASK-R01固定后台能力和SIB-R01维护提示/真实浏览器已完整验证本次出口；IAM-R02保留平台角色语义并验证授权矩阵，TICKET-R01验证显式清引用/替换，已删/required/归属约束保持。IAM-R01当前手动恢复SOP已真实演练，自动恢复机制仍后继。准确本地候选及远端承接分记见[pass8报告](reports/audit-pass8-followup-2026-11-17.md)。另保留一次owned app资格丢失退出的原始事实及根因未明边界，真实启用前补诊断，不当作已修复的机制问题。

机制仍开放但限制已验证：CF-01/08/09/10/49沿单实例画像，解除限制前重验多副本机制。CF-18中本批准确取证/独审归F6，远端保护、三节机器强制、全量CI自动化归原治理窗口；SIB-R02仅诊断误报具名后继，不能豁免实际记账丢失。完整IAM-C/C05、C03/F2b及未取用P2/P3保持原包，原审计70条没有整体关闭。

### 2026-11-15层级场景及实施门（历史；后继状态见下）

组织/角色/菜单树已经有基础实现，本轮补跨关系场景/已有修复和验收，不重新计算一套层级平台。HIER-01–12由C04/D03/D06及各启用域承接，必要薄UI随安全正确性前移；完整U06保持P6.3，UAA实际纳管P/R后继。原AUTH/RECHECK/C03均未关闭，历史RBAC文中的最近HR祖先自动迁挂已校准为B07批准映射，不复制角色或猜接管部门。

HIER-D01已由F017确认：停父组织暂停整子树组织派生角色/scope/组织委托，不改子状态；独立有效来源分别求值，重启不复活已撤/过期来源。两操作本地成功审计写失败回滚亦已确认；见[第一包](../phase6/iam-first-batch-design.md)及[后继F017](../planning/planning-followups.json)。政策已定，产品仍未实现；全版净价须按新子估扣重，未把完整来源台或OBS02自动前移。

本轮是设计/计划同步：规划闭合19项、排程31项及派生物检查通过；实际包价/依赖/相对资源窗与上版一致。runtime目录/脚本及依赖与上一轮已跑253验收/81迁移往返、覆盖率20.2%的main源码相同，本轮没有新跑产品全门禁或HIER行为验收，也未修改环境；不能据文档检查声称树停用传播/新场景已实现。

### 2026-11-17存量前置修复（已合入main，未部署）

所有者确认方向后要求实施。本批按实际启用画像交付F1/F2a/F0/F4/F3及必要F5，冻结输入、完整门禁、首次失败及后继边界见[正式报告](reports/audit-baseline-repair-2026-11-17.md)，准确映射/扣重见[计划](../planning/audit-repair-plan-2026-11-17.md)。本地实现、功能分支推送及main合入分别核验，三仓远端承接见[三仓合入记录](reports/audit-baseline-main-merge-2026-11-17.md)；真实环境未部署，下一次净剩余核算按已交出口扣重，25–45日原粗预留及97–151唯一总额不因此机械相加或臆减。

- **RECHECK-01/02/03**：直接角色往返不固化派生来源、保留停用直接绑定；薄UI隔离加载/失败/换目标；相同成员保留角色、scope、来源、到期、加入及主组织属性。真实PG/HTTP及UI相应专项、并发变异和完整回归通过。
- **AUTH-01/03及HIER-D01所需出口**：角色、菜单、scope和组织委托共用有效来源，实际父ID链停用/暂停生效，合法独立来源保留；恢复不复活已撤/到期来源。路径复用及移动仅作用实际ID子树。完整来源产品和跨副本传播未交。
- **AUTH-07及CF-06**：组织粗门按实际职责分开，组织赋角/解绑另需直接IAM资格和可分配档位；合法owner/admin委托仍在。敏感目标写区分actor直接资格与target当前有效强权拒绝，同事务核验当前路由/actor/target/来源；self、系统及最后超管分支保留。策略提交后投影失败拒绝旧缓存，完整C05/revision pair/会话原子回执未关闭。
- **AUTH-02/06**：独立默认空维护资格、临时覆盖及固定cron定义身份，覆盖Submit/Create/Update/Trigger/Retry/最终执行；可信principal及创建归因不取body。迁移000082不把旧任务行补造授权。实际无资格拒绝/合法执行/到期和摘要变化拒绝均通过。
- **C03当前启用子项**：同号异参、claim失败零执行、running/终态确认、Finish失败、精确JSON及稳定cron时隙/outbox恢复已修并验证；完整receipt/unknown及F2b仍开放。JSONL与PG非原子窗口可能重复，必须保留归档卷。
- **部署及当前旅程**：默认单实例资格及失锁关闭受理、release存储、普通办理者选人、状态图/SLA/事件/消息及字段文件引用的当前窄修均完成验证。40表实际PG逻辑恢复、S3及JSONL代表恢复通过，独占资源精确回收；不等于异地/PITR/跨介质原子恢复或HA。

在本段的历史窗口，RECHECK-04 旧头像、RECHECK-05 附件用途侧信道、AUTH-04 关联对端元数据、AUTH-05 条件性 PAT、完整 IAM-C/C05、C03/F2b、HA 及未取用 P2/P3 尚开放。RECHECK-05 与 AUTH-04 的现行窄修见上方 11 月 19 日合入和本节后继。真实UAA/企业消息及真实业务准入没有由合成证据自动满足；原审计70条发现没有整体关闭。材料ID`maintenance/audit-baseline-repair-20261117/`。

### 2026-11-15层级设计记录（历史时点）

上方2026-11-15层级段落记录合同及当时未实现状态；HIER-D01当前窄实现以本节2026-11-17候选为准。下列11月15日审计表保存修前现象和原归属，已交子项按本节覆盖，未列明关闭的条目仍开放。
### 2026-11-15第二轮权限/资源复验（修前快照，后继状态见上）

| 发现 | 已确认现状与边界 | 归属 |
| --- | --- | --- |
| RECHECK-01 P1 角色来源固化/丢绑定 | GET effective IDs→POST direct，正常admin原样保存后组织角色固化，移组仍可改用户；停用直接角色绑定又会丢 | C04当前正确性，正式使用前；不是重做角色引擎 |
| RECHECK-02 P2 编辑状态/目标错配 | 真实SFC五场景各8轮：pending/error可提交空角色，组织迟到或失败可把甲选择发给乙；API替身，非浏览器实写 | C04薄UI/U06安全部分前移，不等全站视觉 |
| RECHECK-03 P2 任职属性重置 | 真实相同组织/primary保存把admin/group变member/assigned；旧DELETE重插语义未续接新字段 | C04/D06集合差量，保留项属性不隐式重建 |
| RECHECK-04 条件性P2 旧头像归属 | 已知他人confirmed未绑定key可被退役；已绑定他人头像受保护，不称任意删活跃头像 | C02/C04随对象引用收口 |
| RECHECK-05 P3 附件用途侧信道 | 2026-11-19 已合入先校验工单与附件关联的处理。外票和未知 key 均返回 404，己票 inline 对象的用途拒绝仍返回 400。 | RECHECK-05 已修复。C02 其他切片按各自验收继续跟踪 |

原证据/回归与排除项见[报告](reports/permission-boundary-recheck-2026-11-15.md)。旧C02 Update文件引用、R06 EOF等不重计；TR retry候选因fake计数与固定Asynq不符排除。新增修复实施前按原包扣重复估，原净估不被此审计自动包干；本轮设计落档不关闭任何产品缺陷。

### 2026-11-15核心调用、可靠交接与私有接缝（修前快照，后继状态见上）

- C03既有六类现状风险经临时SQLite/HTTP/纯JSON探针各8轮确认：同号异参、双cron、claim失败执行、Finish失败仍nil、任意2xx/429语义、大整数舍入。仍属原C03待修，不因已有Redis队列改成完成；严格新业务启用前过原receipt/当前权限/occurrence出口。
- 存量Inbox只按recipient返回标题/total，未接新受限对象当前权限；不是无条件把个人收件历史报为IDOR，D15/C04/OBS迁移须保护当前内容并保留收件事实。NotifyDeadLetter原样error可重新记录query秘密，合成无网络探针已复现，挂OBS01具名去敏修复；未声称真实凭据曾泄漏。
- 设计已纠正通知唯一键source/event＋rule_id/version，私有读准入/在途撤权的非原子边界，standards的HMAC时间窗/Operator保证，以及P7整包不能遮住首版AL→TR子出口。旧adapter回归与外置配置按S1/MH01/Q1/Q2实施前扣重细化，完整导航/插件治理仍后继；不冒充原净估已全包新子范围。

依据、代码符号、正确控制/限制和各包最小门见[核心专项](reports/core-interaction-architecture-review-2026-11-15.md)。产品源码/迁移未改，不与下方权限缺陷混成修复收口；当前standards文字改正不代表签名wire已升级。

### 2026-11-15权限控制专项（修前快照，后继状态见上）

| 发现 | 当前证据与限制 | 修复归属与启用门 |
| --- | --- | --- |
| AUTH-07 P1 组织赋角提权 | 仅org:create的低档位custom角色经selfService绑定更强custom角色后，真实用户修改403→200且落库；系统角色禁绑仍有效 | C04/D06优先小修：组织管理≠IAM授予权；正式使用/普通组织写权开放前 |
| AUTH-01 P1 停组不撤派生权限 | 已有L1缺口扩展动态确认scope/组织委托，真实status=0后L1、读/list/total/update仍可；其它合法来源不应误撤 | C04/D06/D03同一修复，正式使用前；BK-20软删已结票档案政策单列 |
| AUTH-02 P1 业务任务触发审计维护 | task:submit可执行audit_archive并降低保留期；旧合成行迁出在线表且JSONL保留，不称不可恢复抹除 | C04与OBS最低保护先堵旧入口，业务任务开放前；CE03整包后继不延迟此修 |
| AUTH-03 P2 父角色停用投影 | 后端API已403，但父角色菜单/按钮仍下发；不是已证API绕过 | C04同源有效角色，核心试用前 |
| AUTH-04 P2 关联对端元数据 | 对端详情/评论404后仍回ID/关系/创建人时间，不含标题正文 | C04/D03双端当前read过滤，正式使用前 |
| AUTH-06 P2 创建者字段 | Job/消息新规则可由body声明created_by；HTTP审计真实actor仍在 | C04/CE01/OBS可信归因，构建对象权限前先修 |
| AUTH-05 条件性PAT加固 | 自定义失败Reader探针可签固定值；当前Go默认Reader无该返回错误路径，不列已证默认漏洞 | C05删除固定回退，随小修，不改PAT独立生命周期 |

来源、复现、具体源码符号及新旧设计取舍见[专项报告](reports/authorization-design-implementation-review-2026-11-15.md)。既有C04策略重载/多实例、C05 DB提交后Redis撤会话失败和D03类型策略仍开放，不因本表未重复列出而关闭。敏感任务启用须同时迁移旧GetTask/Runs/Jobs/Retry/DeadLetters等入口；仅新增receipt权限不够。已补当前实施计划及具名TDD，原估算/参考排程待实施窗口扣重补子估，不宣称审计免费消化全部修复。

### 2026-11-13能力互通与一致性补充

三条代表链经源码定向复核均有未闭合接缝：工单提交缺完整结果回贴，AL缺任务adapter/业务效果凭证及覆盖所有支持写入口的源变化事实。CE01–CE05为未实现、已扣重净估的准确候选，原C03/C04/R01/D12/R06等开放状态不变；订阅与自动化不得借签名/配置绕过当前授权。静态范围/链接/依赖复核只证明设计材料相容，不证明多实例、流控或业务链已验证。准确Schema、订阅水位/回放和事件时值已由三链详设及反例补齐；DDL/数值校准和真实故障链在对应实施切片验证，详见[增量册](../planning/capability-interconnect-supplement.md)。

### 2026-11-12近期补研究与执行排期

16项现状事务裁定、119触发逐源理由、MCP首工具/OAuth路径和AI调度确认已落档；13切片只组织实施先后，不授予全部未来功能实现权。新旧取舍、估算变化和未完成详设见[本轮报告](reports/near-term-research-and-schedule-2026-11-12.md)。实际业务/全站视觉/企业接口均未因此验收；本批静态与运行检查仍绑定准确输入，不冒用旧收据。

### 2026-11-11 全项目路线重规划

专业供给优先、mock保留、模型仅既有API和领域Agent双轨已落[现行设计](../design/platform-evolution.md)；首轮61包/494来源已由当前71包/511来源继续校准，实施/接入/取舍见[总账](../planning/planning-backlog.md)。C1–C3保持开放并重锚P6.0；R01可靠意图先于不可丢消费者。全站27页有设计迁移清单，尚未改造；模型部署/重复专业平台不在本轮范围；通用DAG自研与强制SOAR迁回的旧技术形式建议用更小协同替代，业务效果仍须承接/审阅。本轮现有实现回归已通过：主仓lint/233单测/531含integration测试、253验收与81对往返；UI244单测/42真实E2E。版本维护前默认tag单测覆盖率20.4%，仅作当次口径记录，不宣称因文档改动改善；Go1.27维护候选的20.2%及插桩口径差异见[版本维护记录](reports/version-modernization-2026-11-12.md)。当前没有新增API/权限/迁移或风险/AI实现。验证与未覆盖见[本轮报告](reports/pre-phase6-replanning-2026-11-11.md)。

### 2026-11-11 Phase 5 已收尾

阶段交付与当前工作区清理已完成，13 组余项及待验记录保持移交状态。清理 10 个测试容器、5 个空网络、5 个验证镜像、1 个空卷、45 项临时产物和 51 处隔离缓存。三库备份和原测试数据卷保留，当前 6 个 dev 容器及原生服务健康。完整证据在本机 `.codex/audits/phase5-final-closeout-20261111/`，后续进入全项目重规划。

### 2026-11-11 Phase 5 收尾整理与后续重规划

- 所有者已完成一轮前端初验，[12 号](../phase5/12-scenarios-and-tests.md) 保留 97 步的历史结果、自动补证和未验边界。自动复验固定快照主仓 0707e9c6、UI 3833ca2c 的 253/81 与 UI 244/42 通过，后续配置 29d78a69 的超时观察及发送模式另有定向证据。上一轮文档提交 ba02a8de 的远端 lint、单测、覆盖率、全量集成和提交规范检查通过。
- 按所有者后续指示，前次 13 组代码修复条件统一移交 Phase 6。C1 公式、C2 文件引用与归属、C3 回调响应及记账保留 P1 优先级，当前范围、后续核验线索和触发条件见 12 号 §8.2。延期项保持未修状态，C2 尚未证实越权下载，C3 需分别考虑实际执行成功、在途重放与记账失败。
- 本阶段先收口工作区、内容、文档位置及提交推送。五仓 8 个已注册工作区和 10 个本地分支的遗漏、脏文件及远端可达性已核对。Phase 5 收尾后进行全项目重新设计规划，旧接口、波次、方案和估算作为输入；配置晋级提案保留 proposal 位置，实施前再确认完整契约。

### 2026-11-10 Phase 5 走查修正

- 工单建单和自定义字段更新统一显隐与公式求值的字段快照。隐藏公式不执行，计算产物校验必填、类型、正则和最终大小。字典成功返回空启用集时只允许延续旧值，字段公式和显隐或流转的停用项查询分开。
- 字段配置只有成功加载当前版本与字段后才允许提交。设计和专家模式共享草稿，保留已有 MIME 白名单、静态选项值和未编辑元数据。流程编辑保留状态级 SLA，建单、分派与其他状态入口的截止时间收敛仍未修，按后续指示作为 K2 移交 Phase 6。
- 发起页切换类型时立即隔离旧字段，详情按当前工单与类型归属读取数据。活动列表全量替换确认绑定当前内容，过期或失败的文件读取不能提交旧内容。
- 本地修复快照通过主仓 lint、单测和全量竞态集成、四档 253 条验收和 81 对迁移往返。默认单测覆盖率按一位小数为 20.3%。UI 六件门禁通过，含 244 条单测和 42 条 E2E。走查缺陷记录与验收通过分列。硬删字典项后的公式兼容、文件字段更新绑定、回调成功状态等剩余问题继续登记。阶段决策仍按 [Phase 6 总纲](../phase6/README.md) 执行。

### 2026-11-08报告复核后修复

| 发现 | 当前状态 | 验证与边界 |
|---|---|---|
| RR-UI-01详情richtext缓存 | UI bebfe523生产修复、十条回归与独占联合门禁通过，代码复验关闭 | 两目标各八轮变异稳定红；gate240/41、253/81过，未推送/合main/部署共享服务；[复验报告](reports/zhuzhao-report-followup-2026-11-08.md) |
| RR-GIT-01提交规范 | 五仓自包含三钩与CI真实窗口已接线，本地各42反例通过 | 固定基线祖先不追溯；主仓另10+5回归；未推送所以远端CI未验证，canonical main仍未承接新门禁 |
| RR-DOC-01登记/事件词表 | UI 22d9fafa，S6 A.9补M-2/M-4/richtext事实，注释改指真实位置，词表14键一致 | 新guard旧红/修绿、等数量错键红、缺源失败；第三批原gate241/41及253/81通过，无新端点/迁移；未push/main/部署 |
| 依赖/归档收口复核 | utils远端引用保护已登记；23文件/22批号及B01/03/04、B17/B22归属已补；镜像线索未冒充实证 | 冷下载/38源码、五仓11笔严格窗口及本机147392成员校验、13件恢复/5旧bundle通过；原Go四门禁/253验收/81往返通过，20.4%；最新候选恢复另留收据，同盘非异地；不改矩阵/迁移/pin |

### 2026-11-06全面审计承接

以下分支验证与主线/生产承接分开；不将后面的历史底座行理解为当前全项目零缺陷。

| 审计组 | 当前验证状态 | 主线/运行边界 |
|---|---|---|
| B02撤权/B09过期成员，B06业务 | dc3含F13–F20等后笔已固定正常门禁、253/81和真实13/15专项；对应代码关闭 | 保留test已承接最新60ad/ALb3ed/TR69d/UI152组合（B27）；主线未合/生产未发，旧专项/已接受边界逐报告保留 |
| B07 AL/TR | test实际ALb3ed/TR69d；主仓/AL正式pin cd759，AL60全PG/race196通过，新组合253/81过，F10关闭 | utils仅codex分支已推；main/tag不动、生产未发；AL不使用出站Transport及TR不升无关依赖的边界保留 |
| B08前端 | 原14项限定范围关闭；最新test UI152/60ad六件+41首过及Chrome代表走查通过 | 本轮UI阶段0HTTP429；W5旧概率性负控边界仍见B18。dev旧实例已更新运行源，不把它继续记为旧F08开放实例；未合main/生产或全站认证 |
| B11当前L1矩阵 | 19主体八轮25840请求/5440交叉差异0，catalog反例有效 | 限L1到达与认证分类，业务L2/L3看各批；不复用旧14号为当前证明 |
| B12错误码契约 | 77当前定义补全，AST定义/清单/登记/消息/HTTP双向守卫，4da89fa固定专项和四类各8轮变异有效 | 只改登记与测试，无生产HTTP变更，已dc3完整门禁关闭，内容完整性/路径归一分列；主线仍待承接 |
| B14资料/安全状态 | f917c64原/修复/变异及原生专项过，最终dc3完整门禁/253/81通过，代码复验关闭 | 保留test已承接最新60ad组合，未合main/生产；头像同类F20的原专项同轮关闭，不扩成所有未来并发安全保证 |
| B13环境/启动 | dev保卷恢复4宿主服务，test固定版本在线，真实Chrome代表走查已核；启动候选760a583固定679文件零差异、19桩回归过/五类变异各8红 | 端口表准确登记test33334/UI48081/RustFS59000及第二dev33335须核归属；候选真实启停/构建与完整门禁边界保留，未合main，不以healthy/命令桩代替验收 |
| B15横切边界 | 原四P2中工具sum/回滚前置已B18准确CI复验，W5已b5cbf15专项验过；B19存储输出ID统一string并接生成类型，真实HTTP/JS与8轮变异、Go及253/81通过 | ID wire为破坏性变更，两仓已同步test承接；初版B20画布失败已修，最终41与准确主4db/UI152 CI通过，仓外numeric消费者仍须协调。down79的23503保全业务数据但可留dirty，P1候选撤销；不把预检等同回滚许可，详B15/B18/B19 |
| B16五仓安全验证 | UI生产依赖本轮0报告；首轮34 GO-ID已分层复验，F01/P2以bcdf133专项/稳定变异及完整门禁关闭，test配置源已切正确模板 | 主/AL stripped仅模块精度，TR符号不等于调用图；两fix提交元数据缺项已如实补录，不改已推历史，main未动 |
| B17安全依赖修复 | 主603/ALdb6/TR1e31/utils5637准确CI、原253/81、新3ELF/4source复扫、最低版本96次ABA均过；Go1.26.10及net62/quic59.1，主另Excelize2.11.1/compress1.20.2 | F02在代码/test关闭，F03已升依赖、唯一OpenPGP模块提示按未导入边界保留；保留test与原生dev均已承接Go1.26.10，main/生产未切，无新正式发布 |
| B24冷启动TCP就绪 | 三仓6 Compose/8 pg_isready补显式TCP；默认/全profiles展开、8轮旧误绿/新真实AL ready对照及三仓准确CI通过 | 本机5PG已同卷承接，生产模板未现场部署；不改变重启/时序/数据，不以TCP替代迁移和应用ready |
| B25归档持久化 | prod/test app增加JSONL专属卷；真实导出3+2旧行、替换容器及PAX→fresh卷恢复内容/元数据一致，395天mtime边界专项过 | 原目录均0文件，未证明已丢数据；test已接归档卷，备份/作业未自动启用，不改保留期或taskrunner执行日志；源规范/专项与组合夹具门禁分列 |
| B20前端反馈 | UI15225863：badge实际订阅、画布重复load后撤销重做、附件失败恢复；最终29/230与41/41原样门禁通过，实际0retry/flaky/skip | 初版40过1失败及尾钩缺helper保留；UI0个429，三认证读均负控，外部testutil生命周期变化分列，准确UI152 CI及test/Chrome代表承接已B27核 |
| B26字段软提示 | G-14完整值集合/radio/字典切换与读取不确定提示，正式354源完整Go及新60ad组合253/81通过 | 原故障策略和非阻断保存不变，同字典项外部变更无历史快照；准确4db CI、UI批和dev/test均B27承接；不混入通用dbtx试点 |
| 文档与历史债 | B10五组校准、130篇全文基线及最终差异、101编号债逐行映射均已核；B21/L-5两主体已按固定源码回填并经独立语义/链接复核 | L-5主体在Phase5文档分支关闭；跨文件P2/P3与L-1～4搬树仍各有边界，其余未来/已接受取舍不当当前回归；Go源码/真实ELF补扫已B16/B17完成，许可证/完整供应链认证不扩大 |

### 历史底座记录


> 状态基准：2026-08-29 静态验证；权威清单见 `docs/review/archive/10-phase2-comprehensive-verification.md`。

| 编号 | 问题 | 状态 |
|------|------|------|
| CC1 | Close TOCTOU（UpdateStatusTx 无条件） | ✅ **已修复**（`WHERE id AND status=$2`） |
| CC2 | Assign TOCTOU（UpdateAssignedToTx 无条件） | ✅ **已修复**（`AND status<>'closed'`） |
| CC3 | DeleteOrgDelegated 非原子 | ✅ **已修复**（`DeleteVgWithOwnerCleanup` 单事务） |
| HC3 | CreateTx 未映射 FK 违规（raw 500） | ✅ **已修复**（`MapForeignKeyViolation`） |
| MC2 | Org Move 未级联 ticket_templates.org_path | ✅ **已修复**（Move 含 templates 级联） |
| MC3 | IsAncestorOwner 未用 ticketOrgPath | ✅ **已修复** |
| P0 | RemoveMember 不清理 owner_user_ids | ✅ **已修复**（owner 三处同步清理） |
| **HC1** | Comment/Note 不写 ticket_events（无审计事件） | ✅ **已修复（2026-08-31，A4）**：CreateComment/CreateNote 事务化并同事务写 comment/note 事件；TestHC1_CommentNoteWriteEvents |
| **TC1** | delete 成功路径断言 | ✅ **已闭环（2026-08-31 A7，本行 2026-09-22 回标）**：`TestTicket_Delete_AdminSucceeds` 已入集成基线（此前「Go 层仍缺」表述与 §8 A7 已完成状态同文件矛盾——十九批治理修正） |
| **TC2** | 缺 relation 集成测试 | ✅ **已补**（`TestD9_CreateRelation`：正向 / 同向 409 / 删后建联 400） |
| HC2 | Delete 无 "deleted" 事件 | ✅ **已修复**（000014 SET NULL + Delete 同事务写 deleted 事件，随库存活；回归断言通过） |
| EC1 | Swagger 未重新生成 | ✅ **已修复**（orgs/owners 等 2c 端点已入 docs.go/swagger.json） |
| **OP1** | org_path 快照竞态（Create×Move 并发 → 旧 path 快照） | ✅ **已修复（BK-11 ①，2026-08-31）**：`OrgRepo.FindByIDForShareTx` 事务内 FOR SHARE 锁 org 行 + `ticket.Service.Create` 重构（org 读取移入事务）；回归：锁窗口阻塞验证 + Move×Create 锤击（变异验证去锁必失败）。② 已拍板（2026-08-31）保留镜像列，JOIN 备选弃用 |
| **BK-12** | `org_roles` / `roles.parent_id` 写侧管理接口缺失 | ✅ **已实施（2026-08-31）**：org_roles 绑定/解绑/列表（仅全局管理员，系统角色禁绑）+ parent_id 写侧（单调 child ≤ parent + 环检测）；BFS 源 2/3 全闭环。2026-11-20 绑定与删除共享组织、角色存活锁。仍有未软删对象绑定时拒绝删除，合法删除时精确清理本对象指向已软删对象的存量绑定。批量存量盘点沿 IAM 后继。详情见[组织模块](../modules/organization.md#3-当前写操作)。 |
| **BK-13** | 工单可见性默认方向：兄弟虚拟组透明可读 vs 业务要求「默认只看自己 + 可配置」（`project_isolated`） | ✅ **已实施（IW1，2026-08-31）**：迁移 000017 + org update 配置 API + **L2 委托轴** + D12/委托轴测试；详见 00 §9 |
| **BK-14** | 成员 scope（`ticket_scope`）无配置面（AddMember 仅收 org_member_role，无任何 API 写 scope） | ✅ **已实施（IW1，2026-08-31）**：AddMember 扩展 + /orgs/members/scope + scope=all 仅全局管理员 + 审计；详见 00 §9 |
| **BK-15** | 代码卫生：UpdateAssignedTo 死包装 + Delete/UpdateAssignedToTx 叠注释（旧「admin only」过时） | ✅ **已修复（2026-08-31）**：删死代码 + 注释合并更正 |
| **BK-16** | ~~Delete 不校验 RowsAffected~~ | ⚪ **误报关闭（2026-08-31）**：校验自 Phase 2a 即存在（66e2c39），审计读码截断所致；详见 00 §9 |
| **BK-17** | 角色展开每请求双查（中间件 + service 各一次 BFS SQL） | ✅ **已实施（IW1，2026-08-31）**：request context 透传缓存（RolesFromContext + GetRoleCodesByUserID 命中即返回）；详见 00 §9 |
| **BK-18** | 类型/字段/模板管理闭环（只读 API，增删改仅 SQL；custom_data 无 schema 校验） | ✅ **已实施（IW3，2026-08-31）**：迁移 000018 + 7 管理端点 + G2 schema 校验 + TestBK18×2；前端照 12-frontend 施工（另排期）；详见 00 §9。随手项：~~类型/字段/模板三表无 version 乐观锁（并发编辑可互相覆盖，2026-09-01 登记）~~ → ✅ 已由 **并发-P1-3** 收口（迁移 000027，2026-09-11）；字段级加密评估不做（触发条件驱动） |
| **BK-19** | 工单 handler 层零 Go 测试（TC-1，中） | 🔶 **已登记（2026-08-31），随工单封版后置（2026-09-02 §23）**——工单现状封版，handler 测试不再作为主链前置；翻案/对接时再评估（~0.5–1 天：httptest 绑定/L1 拒绝/正常路径）；详见 00 §9 |
| **BK-20** | 禁删有未结工单的组织（守卫）+ 软删组织委托残留处置（2026-09-02 登记） | ✅ 守卫**已实施（2026-09-03）**（ErrOrgHasOpenTickets 50013→409 + 集成 TestBK20 + acceptance D6 三断言；全门禁绿）；残留部分**登记不修**——已结工单的委托可见性=档案连续性（三处委托 SQL 无 `deleted_at` 属设计内，显式断开杠杆=删除前 SetOwners 清空）；语义 SSOT = design-decisions §21；详见 00 §9 |
| **BK-21** | IW4 护栏未泛化：fail-closed 哨兵 + AST 守护仅覆盖 ticket_repo 一处，新资源接 L2 时漏接 GetFilter 仍=静默全量（2026-09-08 OPA/ReBAC 复核清点，11-authz §9.3） | 🔶 **已排位（2026-10-27 回填——原「触发驱动」已被 phase6 Week 0 基建显式排位[2026-10-26 拍——时点为四件，后扩七件]超越：BK-21 泛化随 Week 0，R1 开工前落地）**（哨兵泛化 registry 层或 AST 守护扩展至全部 repo.List 调用点）；详见 00 §9 |
| **BK-22** | 路由↔menu_apis 一致性对账：menu_apis 迁移行与 router.go 实际路由靠人工对齐，接错=混权（有路由无码=裸奔、有码无路由=死策略）；RuoYi-Go 双项目核验实锤同款痛点（Kun 版 120 条路由权限串硬编码与 sys_menu 种子人肉同步） | ✅ **已实施（2026-09-09）**：internal/router/catalog.go 双向审计（豁免集+网关前缀跨仓边界）+ wire 层启动 fail-fast（缺口拒启）+ 集成发现跑（真抓出 audit/logs 权限面缺失 → 000025 补菜单/audit:read/绑定）；Form B 时转上报校验器（design-decisions §26.2）；详见 00 §9 |
| **RT-1** | RT 轮换重用检测：提交**非当前槽位**的签名有效 RT（含已轮换旧 RT）→ `GetDel` 删除该键（**连带使当前有效 RT 失效**）→ hash 不匹配 → 401；含多标签迟到提交误伤代价 | ✅ **设计内（2026-09-11 定性；2026-09-15 错误码状态拆分）**：旧 RT 被重放本身即盗用信号，拒绝并使当前会话失效、强制重登，符合 OAuth BCP / Auth0 / Google 的 reuse detection 最佳实践；作用域**单设备（用户+deviceId 单槽位）**，不跨设备、不涉数据正确性；多标签误伤属已知代价（触发驱动评估宽限窗口/family_id）。**衍生观察（2026-09-18 登记，触发驱动不修）**：20015 命中当前不落审计事件/WARN 日志（安全信号仅存在于响应码，运维侧不可见），且多标签良性迟到提交亦命中 20015——加观测须先有降噪前提（宽限窗口/family_id），届时同框评估。**对外码 2026-09-15 起三态分离**：重放 hash 不符 → **20015**、密码纪元不匹配（C3）→ **20014**、解析失败/空槽/账号状态（防枚举）→ 20004。详见 `docs/phase1/02-auth.md` §RT 轮换流程 |
| **并发-P1-1** | 回调幂等栅栏 TOCTOU：`EnsureCallbackRow` INSERT ON CONFLICT DO NOTHING + 独立 SELECT 两段式，并发同 task_id 回调全部读到 submitted → handler 重复执行（真机 8 并发 → 副作用 8 次） | ✅ **已修复（2026-09-11）**：单语句原子抢占 `ClaimCallbackRow`（`INSERT ... ON CONFLICT (task_id) DO UPDATE SET status='running', claimed_at=NOW() WHERE status IN ('submitted','failed') OR running 陈旧` RETURNING）；迁移 000026 补 `claimed_at`（陈旧 running 10 分钟可重认领自愈）；集成测试 8 goroutine 锤击仅 1 次副作用 |
| **并发-P1-2** | 工单关联反向判重缺失：`uq_ticket_relations_pair` 方向性唯一索引 + service 层事务外预检 → 并发 A→B / B→A 双双入库（真机 59/60 轮 2 行残留） | ✅ **已修复（2026-09-11）**：迁移 000028 规范化对部分唯一索引 `uq_ticket_relations_normalized(LEAST,GREATEST,relation_type) WHERE deleted_at IS NULL`（先软删历史重复行再建索引）；23505 → `ErrConflict` 409；集成测试 60 轮并发零残留 |
| **并发-P1-3** | 类型/字段/模板并发编辑 lost update：三表无 version，后写静默覆盖先写（BK-18 随手项 2026-09-01 登记的正式收口） | ✅ **已修复（2026-09-11）**：迁移 000027 三表补 `version`；`UpdateTicketType` / `ReplaceTypeFields`（以父类型 version 为权威谓词）/ `UpdateTicketTemplate` 支持**可选 version CAS**（nil = 旧 patch 语义；携 version 命中才写，0 行 → 409 `ErrConcurrentModification`，ErrNoRows 区分 404）；集成测试 lost-update 场景验证 409 |
| **并发-P2-1** | 组织软删 × 成员插入竞态窗口：软删 UPDATE 取 `FOR NO KEY UPDATE` 与 INSERT FK 检查 `FOR KEY SHARE` 不冲突，单侧加锁无法闭合（实测证伪「仅守卫 FOR UPDATE」「仅 AddMember 侧」两方案）；软删不使 FK 目标行失效 → 迟到 INSERT 仍成功 | ✅ **已修复（2026-09-11）**：**两侧锁协议**（无迁移）：Delete/DeleteVgWithOwnerCleanup 守卫前对 org 行取 `FOR UPDATE` 事务性认领（随提交/回滚释放，勿加 deleting 列/勿复用 status）+ AddMember 侧 4 处 `INSERT INTO user_orgs` 同事务取 `FOR SHARE` 复核 `deleted_at IS NULL`（`org_repo.go` AddMember/AddMemberWithRole/SetUserOrgsTx/SetOwnersTx；**严禁改用 FOR KEY SHARE**——与软删 NO KEY UPDATE 不冲突）；集成测试 25×2 轮并发删除×加成员零残留 |
| **BK-23** | 迁移 up/down 验证方法盲区：现行 down 验证只断言「down 过程不报错」，**无 up→down→再 up 的 A/B 数据快照比对**（批 29 全链 down 验证 31 对→0 仍抓不到 D-1 类问题=实证，code-audit-2026-09-26）；同系触发驱动盲区=blind-spots-2026-09-22 **B-1**（回调幂等栅栏租约无心跳/无执行时长上限——长任务跨 10 分钟窗口可被并发重认领双执行，`audit_archive` 首跑积压必踩）/**B-2**（49 个 CREATE INDEX 非 CONCURRENTLY，在线迁移锁表维度零登记）。**provenance 盲区补记（2026-10-12 000042 B/C 二次实证）**：快照 roundtrip 对「授权来源类」缺陷**结构性盲**——down 误删他源规则后再 up 会原样重建，快照零漂移判 PASS（000041 down 误删/000042 首版两缺陷均实测过环）；辅助手段=down 守卫语义对拍（menu_apis 来源维度）+ AssignMenus 重放测试（已随 000042 重写批落 `role_repo_integration_test.go` 为常态门禁） | 🔶 **已登记（2026-10-10，文档审计循环收口批）**，触发驱动：BK-23=下次迁移窗口或迁移规范修订时补「快照比对」验证法并接入门禁；B-1=长回调任务/归档积压场景出现时补租约续期+时长上限；B-2=大表索引/在线迁移诉求出现时按 blind-spots §B-2 建议实施 |
| **BK-24** | GET /orgs 读面超陈述（0373011 复核批挂账②）：非 admin 开放组织树读后，响应携带 `owner_user_ids`/成员计数等管理面字段——信息暴露面大于「发起工单选组织」所需。收窄方式待设计拍板：非 admin 精简 select 分支 或 响应脱敏（字段白名单） | 🔶 **已登记（2026-10-12）**，触发驱动：进内网前安全审查时收口（与 M-UAA 批同窗，随数据最小化一起拍板）；L3 行级面不变（B13 盲区 #3 定性维持） |
| **BK-25** | utils 下版窗口（v0.4.3）小批（2026-10-15 全仓审计挂账）：README 依赖边界声明滞后（response 实依赖 aksk，:25 仅称 errcode）/错误消息包名前缀统一（jwt·redis·postgres·jsonutil 无前缀，aksk·compat 为范本）/aksk·compat 两 gin fail() 码值字面量补 why 注释/crypto·errcode·logger 三包零测试（CheckDummyPassword 时延语义无回归保护）/jwt AT 过期哨兵用例/response 补限流 429 信封助手（zhuzhao ratelimit.go 手拼 gin.H 随批收编） | ✅ **已实施（2026-10-15 清欠批，utils `1c27ca2` + zhuzhao 同批）**——main 直提不动 tag（消费方 pin v0.4.2 零影响），随 v0.4.3 发版收编；429 助手一项豁绝：现有 `response.Fail(c,status,code,msg)` 已支持任意状态码+request_id，无需新增助手，ratelimit.go 直接收编 Fail+Abort |
| **并发-P3-1** | Create 事务窗口嵌套池取死锁：`fileFieldKeys`/`keyGen.Next` 在 `Begin` 后再向连接池要第二个连接，锤击（3 Create+1 Move）在 4 连接池（pgxpool 默认 `max(4,GOMAXPROCS)`——CI 4 核即 4、本地多核 ≥8 永不复现）构成池耗尽循环等待——2026-10-24 起 CI 15 run 挂 7 笔（`TestBK11_CreateVsMoveHammer` 20m 挂死签名）；**生产 4 核部署 ≥4 并发 Create 同样可永久挂死**（B1-6 批1 `50f40a5`/S6 补遗 `f055c60` 两批引入嵌套点） | ✅ **已修复（Create=2026-10-26 `039aca6`；Update 同类残留=2026-10-27 随批）**：Create 两池调用提事务外 + testutil 池钉 4 + 锤击 30s 兜底（先红后绿）；**Update 残留**（`validateCustomData`/`applyFormulas` 在锁内窗口走池读——6 并发×MaxConns=4 自闭环死锁，外审核出+锤击实证 round 0 即挂）同批修：repo 增 `RowQuerier`+`ListTicketTypeFieldsTx`（pgx.Tx/池双满足），两 helper 接取数通道参数（Create 传池/Update 传 tx），`TestBK11_UpdateHammer` 先红（ctx deadline）后绿（0.12s）；复盘 SSOT = [13 号](./13-bk11-pool-deadlock-2026-10-26.md)。**后续状态**：dbtx ticket域试点已于2026-10-28批准、传播器与推广仍未实施；请求deadline未单独批准，随试点评估；humankey表化/schema缓存仍挂账。`resolveClosedOrMissing`及表达式q/ctx残留已由B06/B23独立修复，不能把它们继续计为未修或扩称传播器已落。有效决议见[13号§8](./13-bk11-pool-deadlock-2026-10-26.md#8-决策状态)。 |

---

## 文档整理历史快照

> **2026-11-08文档二次复核**：按原始要求重核迁移消费者、内容一致性、现行状态、示例前置与阅读体验，修正初轮遗漏并补说明；本轮验证进度与覆盖边界见[二次复核记录](reports/documentation-recheck-2026-11-08.md)。无业务代码、配置、依赖或迁移变化。

> **首次归位快照**：原225份文档逐项审读/处置，当轮274份Markdown、2532处本地引用检查零问题，11张图解析渲染通过；初红、默认skip及当时未推送边界保留在[首次整理记录](reports/documentation-reorganization-2026-11-08.md)。随后按所有者指令推送17笔，五仓精确HEAD CI通过；本轮二次复核另判，未合main或更新共享运行服务。维护约定见[documentation.md](../documentation.md)。

## 7. 文档导航（docs/ 体系）

```
docs/
├── README.md / documentation.md  # 阅读入口 / 五仓维护约定
├── standards.md                 # 生态工程公约
├── planning/                    # 当前跨仓范围、依赖、估算与决策
├── toolkit/                     # 方法索引 / 空白模板 / 开发提示词
├── design/ / adr/                # 架构解释 / 已定架构决策
├── modules/                     # 跨阶段模块说明
├── proposal/                    # 方案；secops-platform保留研究与已拍来源
├── phase1/ … phase9/            # 阶段状态、实施边界与启动条件
├── api/ / ops/                  # 调用契约 / 可执行运维说明
└── review/
    ├── 11-project-control.md    # 当前能力、迁移、健康状态
    ├── 13-bk11-pool-deadlock-2026-10-26.md  # 复盘及有效dbtx决议
    ├── audit-playbook.md        # 可复用审查方法
    ├── reports/                 # 正式固定时点证据
    └── archive/                 # 历史审查、计划和旧流水
```

Phase5当前收口与main/生产承接看顶部和§6；Phase6实际启动须遵“Phase5收口→经授权合main并核验→从main切出”顺序。Phase7–9是后续总纲，不能从目录存在推断已立项。各阶段具体状态回到其README，原周数和日历说明已保留在历史记录。

**掌握流程**：遇到能力问题 → 查本文件矩阵定位模块 → 按需深入 `modules/` 对应文档 → 变更后回填本文件。

---

### 7.x B13 权限覆盖矩阵（2026-09-26 完成）

| 文档 | 状态 |
|------|------|
| [12-b13-permission-matrix-2026-09-26.md](reports/12-b13-permission-matrix-2026-09-26.md) | ✅ point-in-time 快照：79 端点×三层全对账；8 项盲区/不对称定性（审计/用户/组织读=管理面全局视图设计内；orgs update 不对称注记；users/orgs 建议 W3 后补 org 侧校验）；BK-21 泛化未到触发点；IAM 四平面边界清单（§26.1 输入交付） |

## 8. 遗留问题分类：Phase 3 前置 vs 随行（历史来源）

以下保留历史分类与关闭依据，不再承担现行排期；所有仍开放项与触发条件已在[总账](../planning/planning-backlog.md)及来源映射重锚，不能据旧“随手/按需”无限搁置。

> **历史分流（2026-08-31至09-02）**：本节保留当时「下一步」清单及后来处置出处，**不是当前全部开放债清单**；B3等后继已由Phase5交付，不能因下表仍保留原计划而重开。当前状态先看§6，再看Phase5/6权威台账。本节当时将事项归入两档：**A 档 = Phase 3 启动前/启动时完成**（门禁与拍板，不做会让启动本身踩坑）；**B 档 = 随 Phase 3 对应子能力一起**（提前做无收益）。代码级 backlog 详情见 [phase2/00 §9](../phase2/00-implementation-plan.md)。**Phase 3 启动时从 [phase3/00-startup-checklist.md](../phase3/00-startup-checklist.md) 进入检查流程**（本节 + §6 是其数据源）。
>
> **Phase 3 执行结构（2026-08-31 确认）= Wave W0–W4**（详见 [phase3/README §2.1.0](../phase3/README.md)）：**W0** 启动门禁（本节 A 档 + 检查单 IW1/IW3）→ **W1** 可运维基座（Step 1/2/3；[02-multi-instance](../phase3/02-multi-instance.md) 已编写，含 Casbin Watcher 移植方案）→ **W2** 工单业务（Step 7；[10-ticket-business](../phase3/10-ticket-business.md) 已含 7-0 决议，前端规格见 [12-frontend](../phase3/12-frontend.md)；本节 B 档为其随行项）→ **W3** 加固收尾 → **W4** activelist 集成。
> **⚠ 2026-09-02 重定位（design-decisions §23，推翻 §22.5）**：工单自研暂缓（内部引擎优先），Wave W2 工单业务闭环暂缓自研（10/12 号转对接参考）；现行主链 = **M-E 事件/任务总线 → M-A activelist 独立实现 → M-HR HR 同步 → M-Mig 迁移准备**（W1 随部署形态 🚦；排期见 [13-implementation-plan](../phase3/13-implementation-plan.md) §1）。B 档中工单随行项（B1/B3/B4 等）随 §23 后置/暂缓，审计归档（B11②）改随 **M-E** 首个预置任务。

### A 档：Phase 3 启动前/启动时完成

| # | 事项 | 说明 | 量级 |
|---|------|------|------|
| A1 | **文档修正包** | ① phase3 README §1.4 前置矛盾（2b-ext 延后项列为「2b 验收」前置）、§5 状态行（10/11 已编写仍标待编写）；② **review/10 C1–C4 处置**（2026-08-31 逐条核验）：C1「Step 9 应为 8-10」三次裁定驳回维持（wontfix，注记防再犯）、C2 `NewResource` 三参签名已修（注记闭环）、**C4 §2.2 ScopeResolver 接口段与现行实现不符（真开放）**——按 `ReadAnchorPaths`/`ResolveScope` 重写、C3 `docs/ops/deployment.md` 缺 → 归 B10；③ 09 合集抽查回注：F-01/02（VISION 措辞/迁移现状）、F-03（activelist 链）、F-18（Redis requirepass 经 compose 注入）经核实**均已修**（09 行未回标属历史文档常态，此处记录防重复排查） | 半天 | → ✅ **已完成（2026-08-31）**：README §1.4/§5 已修正、review/10 C1–C4 处置注记全落
| A2 | **迁移编号 000017 归属拍板** | 2b-ext 附件（phase2/00 §Step 6）与 Phase 3 SLA（10-ticket-business §2，占用 000017–000021）都规划 000017。规则建议：**谁先启动谁占用，后者启动时整体重排**——✅ **已拍板（2026-08-31）**：谁先启动谁占用，后者整体重排 | 已关闭 | 决策 |
| A3 | **BK-11 ② 数据结构拍板** | `tickets.org_path` 保留镜像列（FOR SHARE 已兜底）vs 去列改运行时 JOIN + write-once `created_org_id`；已登记 [phase3/README §4](../phase3/README.md)，✅ **已拍板（2026-08-31）**：保留镜像列；`created_org_id` 留 Step 7e 按需 | 已关闭 | 决策 |
| A4 | **HC1：comment/note 补 ticket_events** | 事件流是 Step 7 SLA/通知/报表的统一输入，补全属地基（唯一遗留的 §6 未修项）；service 层两处 + 事件常量 + 测试 | ~半天 | → ✅ **已完成（2026-08-31）**：comment/note 事件已补（TestHC1_CommentNoteWriteEvents）
| A5 | **BK-5：relation 反向判重** | DB 唯一索引只挡同向，A→B 与 B→A 可共存；报表/SLA 引用关联数据前收口数据质量（应用层 EXISTS 检查） | ~1–2h | → ✅ **已完成（2026-08-31）**：ExistsRelationBetween 双向判重 + TestBK5_RelationReverseDedup
| A6 | **散落决策落档与断链收口**（2026-08-31 全量扫描 phase1/2/3 新发现） | ① **SoD 延后决策未落档**：11-authz-architecture-review §4 已给结论（「延后 + 届时优先动态 SoD」）但从未写入 design-decisions；且其建议编号 P2-D7 已被 00 计划的三轨拆分复用——落档时用新编号并注明别名；② **phase2/12·13 号断链**：14 号文档 5 处引用 `12-phase1-backlog-and-phase2-review.md`、`13-project-plan-multi-round-verification.md`、`13-plan-remediation-actions.md`，文件从未入库（git 历史无删除记录）——修正引用为实际归宿（review/09 等）或加「已并入」注记；③ review §7 item6「DB 错误注入 → 拒绝」测试用例未落（顺手项） | ~1h | → ✅ **已完成（2026-08-31）**：SoD 落 design-decisions §20、14 号断链注记、错误注入用例落 02-authz §4
| A7 | **TC1-Go：补全局 admin 删单成功集成测试** | 现有 Go 覆盖为委托删（vg owner/vg admin/ancestor owner）；全局 admin bypass 删单成功仅 2c 脚本覆盖（SAT 建删删）——补 Go 层测试进 `make test-integration` 基线（CI 可跑）。AGENTS.md 遗留节已同步校准（TC2/HC2 标已修） | ~15min | → ✅ **已完成（2026-08-31）**：TestTicket_Delete_AdminSucceeds 已入集成基线

> 其余待决策点（K8s vs Compose、Redis/PG HA、部署级分离时机、审批流引擎选型）已在 [phase3/README §4](../phase3/README.md) 维护，启动时逐项过表，此处不重复。

### B 档：随 Phase 3 对应子能力一起

| # | 事项 | 随哪个子能力 |
|---|------|-------------|
| B1 | **Step 7 设计期拍板清单**：① SLA 暂停态语义、通知「主管」定义、邮件通知矩阵（原评估 B1/B3/B6）；② **10 号文档设计深度缺口（2026-08-31 外评证实）**：§2.5「标记+Enqueue 同事务 vs 只 Enqueue」二选一（SLA 正确性核心）、§7.2 signal 双写二选一、responded_at 是否含内部备注、`min_level` 职级数据源（users 无 level 列，悬空）、§5 分派深度（keyword 算法/同优先级/target 从属/无命中兜底/Hook 事务边界）、§6 报表深度（权限码/缓存失效/指标口径/分页）、§8 TB 负向用例（§2.5 四必坑 0 覆盖）；③ **2026-08-31 生态调研吸收**：发起人撤回（Revoke）业务设计缺失（eflow WITHDRAWING 栅栏模式可对标）、`workflow_definitions` 版本/发布快照（编辑版/发布版分离）、审批人策略模型 `Assignee{rule,values}`（部门领导/分管规则替代职级，解 min_level 悬空） | Step 7 设计期逐项拍板 |
| B2 | 权限码 seed：ticket:approve / notification:* / workflow:manage 均未设计 | Step 7（与 7c/7d 同步设计 + seed 迁移） |
| B3 | in_progress / pending_verify 状态推进端点（BK-10 已拍板归 Phase 3） | Step 7 工单业务深化 |
| B4 | BranchedStateEngine 引擎本体 | Step 7c（~~**硬交付**~~ **随 §23 暂缓**：工单自研暂缓（2026-09-02），引擎本体不再实施；翻案恢复见 design-decisions §23）。设计期消费 A6 的 SoD 延后决策（审批流互斥优先**动态 SoD**） |
| B5 | BK-11 ② 实施（去列 JOIN 或保留快照的落地） | 随 A3 拍板结果，在 Step 7 动工前实施 |
| B6 | ~~BK-12：org_roles / parent_id 写侧~~ | ✅ 已实施（2026-08-31，IW3 附带）：绑定/解绑/列表三端点 + parent_id 单调规则 + TestBK12；HR 同步启动时无需再补写侧 |
| B7 | CORS AllowAll 转轨收紧（09 合集 F-21） | Step 5 security-enhance + 上线检查单 |
| B9 | 文档补齐状态：**已编写（2026-08-31）**：01 / 02-multi-instance / 10（含 7-0 决议）/ 11 / 12-frontend；**已编写（2026-09-02，原 5 份待编写全部补齐）**：03-audit-l2（含 B11①②）/ 06-ha / 07-security-enhance / 08-ops + **ops/deployment.md**（B10）/ 09-platform；另 13-implementation-plan（执行计划，里程碑/人日估算/🚦 触发项/⚠️ 不确定项）同日建档 | 全部文档就绪，启动时按 Wave 取用；**M2 硬依赖 = Asynq 底座（2026-09-02 §22.1 修订，M1 降 🚦）**；**参考实现**：02 的 Casbin Watcher 直接移植 eiam `ioc/casbin.go`（redis-watcher + StartAutoLoadPolicy 双保险）、Asynq 任务建模仿 etask（RetryConfig 指数退避/补偿器/job 化 Wire 注册） |
| B10 | `docs/ops/deployment.md` 补编写（ops 骨架 README 已在，review/10 C3） | 随 Step 6 ops / 部署文档批 |
| B11 | **审计治理两件（2026-09-01 go-wind-admin 调研吸收）**：① **L2/L3 策略评估日志**——判定日志表 + `resource.Authorize`/`scope_resolver.resolve` 埋点（actor/资源/动作/scope 轴/结果/原因/trace_id），补 L2 拒绝无留痕盲区；② **审计归档**——audit_logs + 判定日志表超期导出 JSONL、导出成功后删行（保留期默认 180 天等保口径、可配置） | ①✅ **已实施（2026-09-04，E-①）**：迁移 000020 + EvalHook 埋点 + L2 writer（管道拍板 2026-09-03 异步）+ request_id 三列贯通；②✅ **已实施（2026-09-04，E-②/E-③）+ 已按周期跑通（2026-09-14 E 阶段收官：cron 任务定义 + AL5 真数据闭环——超期行导出 JSONL 并删行；故障演练四项全过）**；**B11 全闭环** |
| B12 | **BK-21 IW4 护栏泛化**：fail-closed 哨兵 + AST 守护从 ticket_repo 泛化到 registry 层通用机制（或 AST 扩展覆盖全部 repo.List 调用点）；导出功能为高危场景（绕过分页全量拉取）必须接 L2（2026-09-08 OPA/ReBAC 复核清点，11-authz §9.3） | 随首个新资源接 L2 / 导出功能（新资源经 Builtin/手写 Resource 接入时一并落）——**2026-10-27 回填：已随 phase6 Week 0 基建显式排位（2026-10-26 拍，先于触发到达）** |
| B13 | **权限覆盖矩阵审计（提议待拍板，2026-09-08）**：全端点 × 三层 × 「设计内豁免 vs 遗漏」逐行对账，产出覆盖矩阵 review 文档；顺带产出 ① IAM 平面边界清单（design-decisions §26.1 三步走①的输入）② 全文档 `internal/*` 路径引用对现状核对（F-1 路径腐烂教训推广） | 半天–1 天，doc-only；拍板后排期 |
| B14 | **BK-22 路由↔menu_apis 一致性对账**（启动期/架构测试双向 fail-fast；Form B 能力目录时转上报校验器，design-decisions §26.2） | 随批次 B（activelist API 入 menu_apis 同批落地），~半天 |

### 独立窗口（已触发，Phase 2 范畴，不属于 Phase 3 前置或随行）

| # | 事项 | 说明 |
|---|------|------|
| IW1 | ~~多虚拟组可见性场景闭环：BK-13 + BK-14~~ | ✅ **已实施（2026-08-31）**：000017 CHECK + org update 配置 API + L2 委托轴 + scope 配置面全链 + D12/委托轴测试（原编号 W1，随 2026-08-31 编号治理改 IW；详见 00 §2.3） |
| IW2 | **2b-ext 剩余两件**（附件 / auth-enhance；**HR 同步已升 Phase 3 主链 M-HR**（原 M2.5），2026-09-02 §22.2/§23.2） | 附件 / auth-enhance 按需独立启动（附件先于 Phase 3 启动 → 按迁移号规则核对 A2）；HR 同步随 M-HR（预留接口版 HRFetcher + 引擎 + mock adapter；⚠ 2026-09-22 勘误：**三件均未落码**，全仓无 HRFetcher——对接时一并开工），**两个待设计项随启动拍板**（hr-directory-sync.md §3.2/§4.3 的 2026-09-01 场景登记：离职在途工单处置策略、部门撤销 × tickets.org_path 级联完整性）。**2026-10-08：附件/存储件收编为 Phase 5 S5 实施载体**（SSOT=[phase5/README](../phase5/README.md) §P5-S5，迁移号启动时按 §4 对账占用——原预留 000034 已被 P4-3 字典占用，000058 = is_system / 000059 = message_rebind / 000060 = message_rules_version / 000061 = message_rules FK（v3 审计 Y-3），该历史时点下一编号 000082（现行以§4为准；000079 = action_notify_seed 2026-10-26；000080 = storage_usage_alert 种子，C-6 观测批 2026-10-27；000081 = settings_reset_bind，设置页走查批 2026-11-03））；auth-enhance 维持本窗口触发驱动 |
| IW3 | ~~BK-18：类型/字段/模板管理闭环~~ | ✅ **后端已实施（2026-08-31）**：迁移 000018 + 7 管理端点 + G2 校验 + TestBK18×2；前端照 12-frontend 施工（另排期） |
| IW4 | ~~行级过滤护栏（fail-closed）~~（2026-09-01 go-wind-admin 调研吸收） | ✅ **已实施（2026-09-01）**：`resource.Filter.Unscoped` 显式豁免（admin bypass / ticket_scope=all 两处显式化）+ `ticket_repo.List` 入口 fail-closed 哨兵（无谓词且未豁免 → 报错，漏接 L2 从静默全量变测试期报错）+ `TestGuard_TicketRepoListCallSites` AST 守护（repo.List 调用点锁定 ticket 包）+ 测试 4 个；全门禁绿（lint / 13 包单测+集成 `-race` / acceptance 27+66+26+32 FAIL=0） |

> **随手项（任意时点）**：BK-9（测试死代码清理）、A6 ③（错误注入测试用例）、09 F-31④（relation 越权负向用例——现有 `TestD9_CreateRelation` 只覆盖正向/同向 409/删后 404）、09 F-32（audit/user service 分支级单测，低优——集成已兜底核心分支）、可选 Q5 组织赋角注记（11-authz §5 Q5 不变量补一句「组织赋角（org_roles/parent_id）使 token 快照原理上不可行」，doc-only，2026-09-01 登记）。**新增（2026-09-08）：在线用户管理面（触发驱动；触发条件 = 出现强制下线/会话审计运维诉求——安全事件响应或账号共享治理，或 M-UAA 上线引入多端会话管理；两条件均未出现前不动，2026-09-09 补写触发条件对齐「暂缓 ≠ 搁置」纪律）**——会话吊销原语全现成（`user:disabled` + SCAN `refresh:<uid>:*` + `blacklist:at:<jti>`，session_revoke.go / auth_service.go:326），缺的仅管理端点：基础版 GET/DELETE `/monitor/online-users` + 权限码 seed，0.5–1 天；按设备精确强退需 RT value 改 JSON 存 AT jti（+1 天）。**新增（2026-09-11 审查修正批，文档体系低优治理）**：① **ADR 覆盖不足**——现仅 3 篇（事件机制/Asynq/activelist 集成），建议补 5–8 篇重大不可逆决策（三层鉴权、ltree 选型、双 Token + 黑名单、迁移编号治理、ticket_visibility、虚拟组）；② **体量偏重**——`docs/` 约 2.6 万行 > 代码 2.3 万行，`design/architecture.md`（1,899 行）/ `design-decisions.md`（1,414 行）建议按职责拆分（对齐 standards §4「单文件 >200 行评估拆分」精神）；③ **RT 重用检测的多标签误伤**（触发驱动；触发条件 = 出现多标签体验问题的真实反馈）——届时评估**宽限窗口** / **family_id** 方案；未触发前不修（注意「先 GET 比对、命中才 DEL」会削弱盗用检测，须权衡）。详见 `docs/phase1/02-auth.md` §RT 轮换流程 / 本文件 §6 RT-1。

## 日期化变更记录（历史）

下列保留整理前的日期摘要和旧时点原文，含旧价格、待推/待启用及旧成熟度；当前事实只以上方摘要、对应JSON和准确源码/收据为准。历史数字不参与当前投影机检。

### 2026-11-16整理前的页头记录

> **2026-11-16分档门禁实施**：F020承接所有者再次确认，五仓同步`document/reference/ordinary`分类、本地入口和常驻CI汇总；说明文档轻量检查，注册参考加定向验证，业务/运行输入/测试/规则及未知完整适用门禁。代码测试先行保留，首次工程规则改动仍执行原完整门禁。G03实现与工程PR验收仅覆盖此切片，双模式/装配守卫及G02远端保护不因此完成；无新业务、迁移或部署。准确结果见本批PR及[开发指南](../guides/development.md#4-交付前验证)，旧收据仍保留原来源。

> **2026-11-15模块细化收口及F019确认**：[入口](../phase6/module-detail-index.md)已补五模块接线、公共参考、互通/消息/审计、八组页面及四早门；F017两政策继续有效，F019三项后继政策均已确认，本批待答归零。公共IAM形状/C05编码及[净分配](../planning/iam-net-allocation-2026-11-15.md)已补，首版本地核心95–148有效日仍为工程候选。未实现业务、真实集成或关闭缺陷；公司绑定、增强逐项选择和生成产物/验收仍按窗口。

> **2026-11-15权限差距入计划**：[AUTH-GAP-01–07](../design/authorization-model-and-engine-choice.md#8-差距补齐动作与实施计划所有者要求落档)把本项目必须补齐的正确性/共同路径/集合一致、独立预期与有限解释，以及性能/多实例证据、引擎必要性复评绑定既有包和窗口。补机器动作索引、首版本地WBS与交接出口；不另建通用权限产品、不换引擎、不新增父包。子估须扣重，原工日仍候选，不用“已有归属”承诺免费；所有产品缺陷与真实证据状态仍开放。

> **2026-11-15权限模型复评**：[RBAC/ABAC/ReBAC/PBAC与成熟工具](../design/authorization-model-and-engine-choice.md)确认三层为检查职责，当前是角色＋关系/属性混合授权。建议首版保留Casbin＋领域资源策略，优先修来源/撤权与多出口一致；修正旧“PBAC/ReBAC不演进、OPA不生成SQL、集中PDP不可能、零迁移成本”等论证。Cerbos/OPA/Cedar及OpenFGA/SpiceDB按真实成本有界评估；未新增加引擎、WBS/工期、产品修复或owner选型批准。

> **2026-11-15层级设计落档**：[组织/角色/菜单/数据范围§8](../design/rbac-inheritance-and-cascade.md#8-层级关系场景合同与实施归属2026-11-15候选)固定12项代表场景，分清单父树/继承、全局功能角色与目标组任职、菜单导航、scope/类型交集和多来源撤权。P6.1 C04/D03/D06主责，本地首版及必要薄UI取实际出口，完整U06和UAA-P/R后继；HIER-D01父停用整子树暂停已确认、按本批验收。只改设计/计划，未修AUTH/RECHECK、未实现新权限语义或增加父包/工期承诺。

> **2026-11-15第二轮边界复验**：[后继报告](reports/permission-boundary-recheck-2026-11-15.md)新增3组主要现状问题：角色编辑将派生授权固化direct、角色/组织编辑未绑定加载成功及目标、组织归属原样保存重置任职；另列头像旧键归属和附件用途侧信道两个窄边界。均未修产品；原AUTH/C03开放项保持。C04/C02/D06与薄UI补具名回归，人工重试错误前提已排除，不靠确认探针PASS扩大发现数。

> **2026-11-15核心交互专项**：[统一调用/回调/队列/审计/私有扩展复核](reports/core-interaction-architecture-review-2026-11-15.md)确认现有C03完成/幂等/cron风险仍待修，消息inbox存量读面与Webhook error去敏须纳入接线。补事件source＋rule身份、跨库撤权边界、HMAC真实保证及整包/首版出口说明；首版复用TR/Redis队列＋本库可靠意图，不增broker/万能callback/完整插件宿主。只修设计，未实施业务或改原报价。

> **2026-11-15权限专项**：[现状/实现/计划复核](reports/authorization-design-implementation-review-2026-11-15.md)确认6组当前问题、另有PAT条件性加固；组织赋角提权、停组仍授权、业务任务可触发审计维护为优先修复项。这里只补设计和开放状态，未修产品；三层架构、本地/UAA双模式保留。C04/C05/D03/D06及任务适用子出口增加具体反例/旧入口门，当前源码完整门禁绿不覆盖这些安全反例，也不代表首次正式启用条件已满足。

> **2026-11-15详设再复核**：[遗漏与复杂度结论](reports/phase6-design-recheck-2026-11-15.md)补AL常规读取/合法空投影、父包外OBS01/02及E02/E03/E04/E06本期决策门，统一工程/跨仓执行锁序。将L1策略重载与L2资源变化分开，私有只读ref不建永久表，creator/assignee从现有权威字段计算，完整治理/多维预算/HA不挡单实例首发。44父包覆盖只是一个分母，当前补充出口另在[详设入口](../phase6/module-detail-index.md)及机器表列明；未改产品、迁移、净估或排程，真实配置/原审计政策待决不被代拍。

> **2026-11-14 Phase6模块详细设计**：[五模块入口与变化](../phase6/module-detail-index.md)将现行44个P6父包（含两项已交维护）、LS01–LS04及首版本地前移子出口逐项映射。补typed DTO/逻辑DDL、事务/当前三层授权、正常异常/恢复、薄UI与具名TDD，修旧稿可见性待拍、风险指纹/复核、批量标签等冲突；无票AL只读后继补严格参考Schema。设计成熟度以[机器表](../planning/planning-design-status.json)最新后继为准；未实现新业务、未领迁移号、未改净估或实施波次。准确产品/真实公司契约仍按各模块启用门验，不以候选文件或离线例子代实现。

> **2026-11-14升级后main再次核验**：[五仓复核](reports/main-verification-2026-11-14.md)对账已授权合入候选、当前17项CI及本地完整门禁；补测发现TR真实E2E的40秒预算不足，以及`TaskService.RetryTask`队列pending/active竞态误报500。后继按既有409合同修正、补双状态等待/有界夹具与真实Redis回归，并将TR真实投递/cron纳入CI；原失败和修复红证据分开保留，最终提交/门禁以PR/main准确记录为准。主仓默认标签覆盖率20.2%；utils仍按已验pin消费，后续G05/R07升级及Redis包装hook启用前置见报告。没有因此实施新Phase6业务、UAA或真实消息接线。

> **2026-11-14本机运行环境后继**：所有者另行批准回收旧容器并重建新版开发/测试环境；实际运行Go1.27.4/Node26.13.1、PG18.6/Redis8.2.11/RustFS1.0.5，dev4000/API33333、test48081/API33334。两套各253验收/81对迁移往返、开发UI42 E2E及两套各18项AL/TR回调/附件实链补验通过；dev/test新卷隔离，原66卷保留。23个临时演练及6个旧环境容器已回收，详见[runbook §7](../ops/runbook.md)。本批只更新运行承接和运维交接，不新增功能/迁移/权限，也不是生产或真实UAA/UIP接入；下方此前“未切共享栈”保留原授权时点含义。

> **2026-11-14 F014 主线同步与本轮复核**：[关键模块与阶段复核](reports/plan-mainline-readiness-2026-11-14.md)未发现阻塞级遗漏或实质阶段冲突；待确认留逐模块详设。所有者明确批准五仓规划＋此前已验证升级一起经PR合main，实际集成及CI以各PR/准确提交记录为准。排期仅作可调整参考；未启动新业务开发、部署或共享栈切换。

> **本日收尾与模块入口**：今天七条来源已逐点对账；发现最近“转模块细化/context收敛”只在口头，本轮补[六条接缝＋权限/UAA交接](../phase6/module-design-handoff.md)。[收尾报告](reports/daily-closeout-2026-11-14.md)分清已落档、仍待DTO/DDL/净估及真实联调、提交发布和清理。当前五仓候选已建立草稿PR；旧“未推”是各历史时点，未自动合main/发版或启动业务开发。

> **F013首版本地正式先行／质量优先**：公司允许先用本地账号正式运行；风险/工单/TR/AL/消息与完整本地三层权限先交，UAA-C来源/稳定合同先留、完整P/R核心稳定后交。1月试用为争取窗口，不勉强原2月1日日期。[阶梯](../phase6/first-usable-release-plan.md)与[68–104工程日净估候选](../planning/local-core-release-estimate.json)分清正式本地/纳管出口、已含试用修正及外部条件；[变化对照](../planning/core-release-change-comparison.md)承接原功能。实际业务接线仍未开发，完整新增Phase6不等于首版本地核心。

> **基础先行（2026-11-14）**：[交付边界](../design/foundation-release-boundaries.md)明确B0现有底座入网开发试验、B1本地业务和一个query adapter/参考私有应用接缝，后续按实际使用增强。完整UAA、插件治理、全站改造和多实例均非B1统一前置；实际企业激活仍验公司要求。机器依赖/优先级已同步，76父包原总工程量保持，不能当基础版报价；F004/OBS所选基础增量在B1开工前补净估，其余在对应实施窗口细化。[本轮核验](reports/foundation-boundaries-2026-11-14.md)只交设计与排程，没有开发或启用。

> **后继F006确认与新增要求（2026-11-13）**：所有者明确确认F004五组＋Q01–Q06六组已展示方向；[工单运营](../design/ticket-operations-supplement.md)、[议程](../planning/owner-decision-agenda.md)已分开方向与实参。UAA先交[公开合成mock](../design/examples/uaa-reference-mock/README.md)，公司文档不可导出不阻公共准备；真实认证/接管仍待内网验收。[统一日志审计](../design/unified-observability-audit.md)补既有slog/HTTP审计与领域事实的缺口、分期和扣重，产品机制未因此实现。新增范围不默含旧总价，OBS有界22–33日候选及F004净估出口见[后继估算册](../planning/post-baseline-scope-estimates.json)，准确来源见[后继索引](../planning/planning-followups.json)，本轮交付/验证见[报告](reports/uaa-reference-and-audit-design-2026-11-13.md)。

> **F004/F005实际交付边界**：F004五组方向已于F006确认，实际配置/新增净估和正式排程整合仍未全部闭环。F005五仓中英文README/社区资产已本地验证，不等于远端发布、在线体验或品牌确定。现有项目测试栈/卷可按授权重建；原65条/93点审计保持其截止。真实AL敏感数据提前启用前先交所需最小权限纵切并计价/排程，不将X03私有mock无条件绑整个R06。

> **原有界全会话复验（2026-11-13）**：[65条输入/93点矩阵](../planning/conversation-reaudit.md)保留其截止及计价/状态/产能/E10修订证据；后继11组方向现已确认，Q07–Q13及其实际企业/生产配置仍待材料。B09和原B/UX/K2保持，参考模型与产品/真实内网证据继续分列。

> **用途**：核当前能力、迁移与开放债；改动后回填。**权威**：准确源码/运行收据及对应合同，设计与实现状态分列；旧流水见[历史记录](archive/project-control-history-2026-11-08.md)。本页不是所有者日常逐篇阅读清单。

### 当前摘要（2026-11-14）

- **整会话补齐复核（2026-11-13）**：62条用户原话＋1明确目标、93核对点已逐条追溯；六组实际缺口按[对账](../planning/user-requirements-reconciliation.md)补研究/合同/净估/验证，独立反例修正知识引用失效、MCP桥归属和PR规则漂移。[闭环册](../planning/planning-closure.json)绑定实际证据，不用条目数证明完成；未实现的业务和真实激活仍分列。

- **文档与当前效力**：五仓各自docs/分类、短协作入口与主仓SSOT继续维护；新旧时点分开。当前全量排程纳入CE/LS/六项基价复估，旧71包/UAA冻结数字作历史基线。统一PR/单维护者已同步有效规则，远端保护/分档尚未启用，未改名。

- **测试先行与单维护者质量继承**：回核standards §9/§11/§12、审计及UI测试指南，保留原五步、当前批全量正/负/边界/权限先红后绿、并发至少8次稳定红验牙、完整门禁和准确候选。补有效红例、测试/CI削弱显影、独立验证及[三节短审阅卡](../phase6/implementation-handoff.md#单维护者短审阅卡)，不新增平行质量平台或自动启分档。详见[现行公约](../standards.md#11-开发工作流先框架--先测试--分批实现)和[单维护者闭环](../design/engineering-governance.md#单维护者的最小质量闭环)。
- **详设深度按模块分列**：[收口概览](../planning/planning-closeout.md#各phase和模块细化到哪里)从机器表投影原71包：P6有28详设/5组件原型/2逐页范围/7边界，P7有2详设/14边界，P8–P10为边界；总计30/5/2/34，这是原包成熟度口径。后继CE已补三链精确候选/Schema及有界计价；旧Phase原稿未全部逐篇重写，未来逐包DTO/DDL/测试与真实Provider仍按开工窗口冻结，不能以规划落档直接开工。F004新增细项另列补估，不由CE旧价包干。

- **共同执行路径约束已明确**：同一能力/合同版本的API、内部、手动、工单、计划/事件及MCP入口必须进入同一受控应用层执行入口和领域实现；同步本地直接调用，异步提交/执行分阶段且执行前复验当前授权。不得复制业务实现、绕过权限或因换入口重置预算。见[调用合同§2.1–2.3](../design/capability-invocation-contract.md#21-同一能力只有一套受控执行路径)；属于CE02/O13澄清，当前有界CE范围已计价入排程，运行路径仍未实现；新增超出范围继续独立补估。

- **能力互通/准确候选**：[逐操作库存](../design/capability-operation-catalog.md)18模块/176绑定/298导出service/135 UI调用与158能力候选，运行共同路径仍0；[三链详设](../design/capability-interconnect-detail.md)/精确Schema和源事实SQL反例已验证，CE净52–80日。现行任务/AL基础保留，三链产品未因此实现。

- **本次仅提交设计阶段快照（2026-11-13所有者最新指令）**：仍有场景待补充，当前不急开发；设计/补估/参考排期继续作为可追加的文档基线。单席产能口径保留但T0未启动；后继F012已授权并发布候选分支/草稿PR，不执行业务开发、共享环境切换或主线集成。文档静态核验不等于业务或真实UAA验收。

- **首版本地净估（2026-11-15细化后继）**：原raw67.5–103.5/展示68–104保留历史；IAM及所选AL读取净分配后为raw94.5–147.5／约95–148有效日（18.9–29.5有效周），中低置信。含UAA-C、真实消息映射、必要UI/标签与生产验收，不含完整P/R及外部等待；末尾修正/RELEASE已计，不重复加价。正式后真实UID/业务/附件/审计/receipt/intent/任务保留。见[估算](../planning/local-core-release-estimate.json)及[分配说明](../planning/iam-net-allocation-2026-11-15.md)；旧76包长期价/DAG不机械叠加此子范围净额。

- **单席相对排期已按所有者口径更新（2026-11-13）**：1有效席位×每周5工程日、尽快启动、无严格截止，实际开工日记T0。[完整排期](../planning/execution-schedule.md)保留原71父包，当前含CE共76父包/17正式子出口、LS6附加任务及13切片；UAA公共实现25–39、条件真实增量13–22，真实进入/产出/pre_apply/收口分阶段。预算与日窗静态一致不表示业务或真实接入验收；F004新增细项尚未全部计价，资源原则不再待问。

- **UAA与双模式估算**：C2–3/P25–39/R13–22保持，R真实供给/等待单列；P共享X02-F和最小UI/运维已扣重。LS06另计MCP既有AS与主体/同意桥，不混淆UAA网页登录。完整独立IAM不等企业R；当前公共/企业UAA业务接线仍未实现。

- **UAA/双模式全路线再审**：[再审报告](reports/uaa-dual-mode-roadmap-review-2026-11-12.md)修订8组交叉冲突/遗漏：来源与账号门、C04复用、企业/独立生产门、最小前端/运维、后继AI撤权、决策与设计窗。仍71父包/13切片；当轮P/R尚未计价的状态已由上行补估取代，运行和真实接入仍未验收。O11/O12已确认，UAA-P01先核公司约束再按场景确认。

- **UAA指南重核（2026-11-12）**：公司接入含统一认证及权限治理，现行[合同](../design/uaa-governance-integration.md)修正旧“全部本地自管/零影响/换配置”承诺。正式支持完整独立模式与私有adapter企业模式：独立模式保留原账号/角色/菜单授权及权限管理，不依赖UAA配置/MQ；企业受管范围按来源接管，双模式分别验收。E01-UAA-C/P/R分别前置身份授权合同、公共mock实现及真实联调，公司UAA纳管的企业模式首次正式激活必须单独验收；三源授权/多实例撤权未实现，真实契约和新增投入待对应出口核验/复估。公司原文及真实信息不入仓。

- **真实前端首组（2026-11-12）**：24图命中6个代表状态×亮暗×两视口，复现普通Logo→404、亮色代表文案/表头低对比及规则页4次初始化console error。新增BL-FE-003→U02，粗估4–6日、P6.1开工先修，未修复；[首组报告](reports/frontend-first-baseline-2026-11-12.md)保留4轮过程/依赖限制和未覆盖。FD07仍部分，未全站验收。
- **当前排期与研究**：[执行排期](../planning/execution-schedule.md)由仓内模型与唯一估算源复算；76父包/17正式子出口及LS6附加任务；1席×5工程日、T0未启动。FD03/06/08参考模型、FD07全27路由/真实Vue样板与FD05真实SDK回环已补，细节及真实边界见[后继状态](../planning/research-supplement-status.json)。
- **截至前32条的研究深度核验（2026-11-12）**：回读32条真实用户输入，65核对原子中51项有实质规划、10项部分深入、4项合理后置。规划纳入与材料交付不等于全部等深研究；当前耦合、旧触发合理性、全站视觉、领域Agent/NL计划/MCP/skill及事件职责授权的8组补研究见[深度报告](reports/concern-depth-verification-2026-11-12.md)与[逐点证据](../planning/focus-depth-verification.json)。未实施新功能或重开已决原则。
- **工作边界**。Phase5已于2026-11-11验收收尾并整合五仓main；代码基线主仓5c0e248d/UI73a18d39/TR340c7a6/AL93ecbcb/utils b027089。本轮重规划以原6–9功能为基线覆盖全部后续路线与新增能力，Phase6只是近期切片；首轮及本批详设已在独立codex分支落档，功能尚未实施。本轮审计/全路线编制、决策回填与规划交接收口；未来逐包详设未全部冻结，功能均未实施；[收口状态](../planning/planning-closeout.md)区分五步与逐包成熟度。资源清理终态见 [12 号 §8.4](../phase5/12-scenarios-and-tests.md#84-环境数据与工作区收口2026-11-11-已完成)。
- **测试与证据**。11-11 固定快照四档 253/0/0、81 对迁移往返及 UI 244 单测/42 E2E 通过，范围和旧代码对照见 [12 号 §7](../phase5/12-scenarios-and-tests.md#7-结果汇总2026-11-11-收尾复核)。主仓 114762d1 与 UI 3833ca2c 准确提交 CI 已成功，关闭状态文档的最终提交另留收据。清理后开发主应用、UI 与两上游健康检查通过。
- **问答确认与细化**：ENG-D02默认追加上传/保留旧文件、用户明确删除，EXE-D01按本地业务不变量同事务/独立后继异步均已确认。C03/I03按任务错失策略已细化[恢复合同](../design/schedule-recovery-policy.md)，数值仍候选，超限hold已获EXE-D03确认；C03基础6–10日/I03恢复与跨仓观测9–15日，粗估以总账为准；见[决策册](../planning/planning-decisions.json)。
- **首页方向已确认（2026-11-12）**：UX01默认单侧栏+身份顶栏、页签/页脚不默认占首屏；UX02按当前处理/明确复核责任统计，与列表/角标同源去重，发起/CC不自动计，任务/消息按权限保留。原R3未保证改assigned_to，不为统计自动改派；U01先入口、U02普通责任、D10同批复核。UX01–03方向均已确认但未实现；UX03采用左右栏、选历史回填后明确重查，首期本机记录/当前结果时间，跨端历史TI接入时评审；见[领域合同](../design/business-lifecycle-contracts.md)。
- **交接默认已确认（2026-11-12）**：B06按批准继任映射逐项复验后自动交接；B07预览确认接管plan后批量迁挂。无映射/目标或不能合法直接转则待处理，不猜上级/祖先、不复制原部门角色，历史不重写。仅方向落档，未执行HR同步或权限迁移。
- **全路线与渐进承接**：O10确认以现有规模尽可能承接、优化扩展原6–9及更远能力；[169条连续性审计](../planning/roadmap-capability-continuity.md)补U08/I05/D17/D18等有限出口，主入口为[全项目路线](../roadmap.md)。
- **门禁纪律**：下列为原规划批完整验证；ENG-D01b后继已获准五仓三档工程实现，首次仍按完整门禁，后续按本候选适用档位。原专属环境主仓253验收/81对往返、UI42真实E2E及原生检查、三Go兄弟真实适用链均通过，首失败/修正/重试另留记录。新增防虚假收口脚本仅做结构与证据核对，不能代替原话语义终审。
- **类型查看范围**：B01新类型参与人/旧类型现有范围、B02合法CC读评论均已确认；B03普通scope=all不越过类型范围、B04独立授权管理参与人/抄送均已确认；B05风险组职责/受限派单方案已确认：获授权管理者派已配置类型/组织，只读不能派单，不额外授通用建票权；SOC事件另按职责。风险权限/桥尚未实现。“敏感类型”不是新增is_sensitive字段，详见[领域合同](../design/business-lifecycle-contracts.md)。
- **组织赋角补核**：虚拟组可复用org_roles；现有角色展开尚未按组织status/deleted_at过滤，停组不等于已撤派生L1。C04/D06统一生命周期撤权与回归，详见[领域合同](../design/business-lifecycle-contracts.md)；未在本批修源码。
- **能力与债**：§1列已交付能力，§6区分代码验证和运行承接。dbtx ticket域试点已批准但未实施；新资源L2护栏、通知增强等按[Phase5债台账](../phase5/s6-s5-debt-ledger.md)与[Phase6启动批](../phase6/05-launch-batch.md)取用。B23/BK11表达式修复不等于通用dbtx已落地。
- **数据与文档（原规划时点）**：当时迁移81对、下一编号000082；该编号后被维护准入迁移占用，现行82对/下一000083以[迁移地图](#migration-map)及磁盘双核。正式证据统一到[reports](reports/README.md)，已拍规划来源在[secops-platform](../proposal/secops-platform/README.md)，原始过程材料仍只在ignored `.codex/`。维护规则见[documentation.md](../documentation.md)。
- **追溯入口**：[B27最终运行与安全收口](reports/zhuzhao-ecosystem-audit-b27-phase5-closeout-2026-11-07.md) → [11-08后续复验](reports/zhuzhao-report-followup-2026-11-08.md)；首次全量覆盖与固定基线见[11-06总报告](reports/zhuzhao-ecosystem-full-audit-2026-11-06.md)。原失败、NOT_RUN、旧HEAD及未部署表述保留其时点含义。

---

**B09后继确认（2026-11-13）**：SOC状态暂不可刷新时，当前仍获授权的协调者确认陈旧并填写理由后可以手工本地协作；自动派单暂停，专业封禁/隔离权及UAA授权边界不变。仅政策落档，D14仍7–11日/P6.E，未实现/启用；来源和验收见[后继索引](../planning/planning-followups.json)。此前整会话审计固定截至U63，后继答复不冒用其原始来源覆盖证明。

### 既有阶段定位与延后记录

### 未实现 / 延后（明确不做）
- ~~**附件**（file_objects/ticket_attachments）— 2b-ext 延后，迁移编号启动时按 A2 取下一可用号（现 **000026**；000017 已被 IW1 占用）~~ **✅ 已交付（Phase 5 S5——000045 file_objects / 000046 ticket_attachments / 000047 owner 列 / 000049 部分索引；2026-10-19~21，见 §4 地图与 [phase5/05 号](../phase5/05-s5-object-storage-richmedia.md)）**
- **✅ Phase 3 收口（2026-09-15，口径 A）**：项目内工程收口——M-E/M-A 交付、~~M-HR(预留) 交付~~ **M-HR 未落码（2026-09-22 勘误：预留接口三件全无，对接时一并开工——见 phase4/00 §2.3 行内勘误）**（见 §1 矩阵各行）；M-UAA/M-Mig 🚦 外部前置待触发。剩余可观测性/多实例/高可用/安全增强/ops/前端 = **随部署形态或上线触发**（非工程在办项；**2026-09-27 注：前端已转 Phase 4 主动线且 W2 壳层已交付——见 §1 前端行，本句仅存 Phase 3 时点史实**）；执行结构 = **Wave W0–W4**（README §2.1.0，2026-08-31 确认，历史结构）。**文档已全量就绪（2026-09-02）**：01 / 02 / 03 / 06 / 07 / 08 / 09 / 10（含 7-0 决议）/ 11 / 12 / 13-implementation-plan（执行计划）已编写；ops/deployment.md（B10）已补齐（见 §8 B9）
- **⚠ 2026-09-02 重定位（design-decisions §23）**：**工单自研暂缓（内部引擎优先，自研兜底）**——项目将迁移公司内部并对接内部工单平台/引擎，Phase 2 工单现状封版（仅保数据安全修复，如 BK-20）；工单业务（SLA/通知/审批流/分派/报表）、BranchedStateEngine、7a–7e、B3 推进端点、审批/报表前端**全部暂缓自研**（10/12 号转对接参考）。**Phase 3 主线 = M-E 事件/任务总线（taskrunner，Asynq + 审计归档首预置动作）→ M-A activelist 独立实现 → M-HR HR 同步 → M-SSO 单点登录（🚦，§24）→ M-Mig 迁移准备**（排期见 13 §1）；M1/M5 随部署形态 🚦。工单对接形态与 Phase 2 资产处置 = 迁移时拍板（🚦）；翻案条件见 §23。**✅ 2026-10-09 §23 翻案**（dd §29）：工单自研恢复为主线；S3 拆 S3a（转换级语义+分派+动作库，排基线交付后）/S3b（审批流，等场景）；M-UAA 立项（SSO+MQ 数据面）
- **⚠ 2026-09-02 SSO（design-decisions §24）**：登录对接公司 SSO，**OAuth2.0 授权码模式**预留接口版（`SSOProvider` 接口 + `/auth/sso/login`·`/auth/sso/callback` + 身份映射对账键同 HR + 登录审计 method）；**鉴权三层零改动**（callback 签发自有 JWT/RT）；JIT 默认关（仅限已同步账号）、本地密码兜底并存。排位 **M-SSO→M-UAA**（13 §1，🚦→**触发达成已立项**，公司指南下发对接形态明确；蓝本=[phase3/17](../phase3/17-uaa-integration.md)，量级 3–5 周全含=MQ 数据面 2–4 周+SSO 件 2–3 人日，17 号 §7 引用规则） **2026-11-12修订**：本行仅保留历史立项/估算；当前E01-UAA-C/P/R、条件数据属性及企业撤权要求见上方现行合同，不再承诺零改动或无期限最后授权。
- **⚠ 2026-09-03 activelist 职责收敛（ADR-003 修订）**：activelist 收窄为**动态数据模型平台**（类型注册/Schema 演进/动态校验/CRUD/存储），**事件与审计移交 zhuzhao**（事件 = zhuzhao Asynq 业务操作点显式发布；审计 = zhuzhao 侧记录），进程 3→1，**独立部署保留**；业界对标确认同类开源（NocoBase/Teable/Twenty 等）均连带事件/审计/UI，自研薄层合理；**共享 utils**：zhuzhao `internal/pkg` 抽独立共享项目（`crypto/errcode/jsonutil/resource/validate/response` 零依赖直抽；`jwt/logger/postgres/redis` 需 config 解耦），zhuzhao 与 activelist 共用，M-A 前置 🚦（详见 ADR-003 修订节 + 13 §9 U-B）
- **微服务拆分 / gRPC / CQRS / RS256** — 明确不做（无需求）；~~AK-SK~~ ✅ **服务间 AK/SK HMAC 签名已拍板并实现**（2026-09-03/04：utils `aksk` 包 v0.2.0 已发布（2026-09-08），内部服务通信用；外部 M2M AK/SK 管理面仍 🚦，见 09 号分层注记）

---
