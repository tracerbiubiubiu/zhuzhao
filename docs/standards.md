# 平台工程公约（zhuzhao 生态）

> **适用范围**：zhuzhao / taskrunner / activelist / zhuzhao-utils / **zhuzhao-ui（前端——§3 API 契约的最大消费方）** / 后续所有内部项目。各项目仓库的工程文档引用本文件，**不必在各自文档中重复约定**。
> **地位**：跨项目工程公约的 **SSOT**。§25（design-decisions）为权限架构决策 SSOT；[16 号 §9](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase3/16-external-integration.md) 为服务实例化落地表（允许差异/对齐清单），与本文件冲突时**以本文件为准**并回改本表。
> **修改纪律**：改公约 = 所有者拍板 + 本文件更新 + 受影响仓库文档同步（各仓变更记录留痕）。
> 建档：2026-09-04，由 16 号 §9 基线升格扩编而来。

---

## 1. 项目定位与分工

| 项目 | 形态 | 职责 | 权限 |
|---|---|---|---|
| **zhuzhao** | 单体（IAM 内核 + 统一网关 + 通用能力底座） | 认证/鉴权/用户/角色/组织/菜单/审计/事件发布；对外统一入口（网关） | 三层鉴权全量（L1/L2/L3）；权限管理面 |
| **taskrunner** | 独立仓库 + 独立部署 + 独立 Redis + 独立 PG | 事件/任务总线：调度、重试、死信、记录、看板（通用调度，**不做业务判定**） | 无用户权限模型；服务间 AK/SK |
| **activelist** | 独立仓库 + 独立部署 + 独立 PG | 动态数据模型薄层（类型注册/Schema 演进/数据 CRUD/导入导出） | 用户侧零权限（网关挡）；服务间 AK/SK |
| **zhuzhao-ui** | 独立仓库单页应用（Vue 3 SPA） | 前端控制台：消费 zhuzhao 网关全部业务 API（含 `/al` 反代与 taskrunner 代理端点），零权限判定（真实边界在后端三层，显隐仅体验层） | 纯消费方——遵 §3 全部 API 契约；权限码仅作渲染决策（2026-10-01 增行） |

- 微服务拆分不做（无多团队/M2M 需求）；**抄模式不抄架构**。
- ~~工单模块已封版~~（**§23 已于 2026-10-09 翻案**[§29 工单自研恢复主线]——下句封版范围注存史实）。**状态注记（2026-10-01，§12-3 断言对账）**：「封版」指 §23 对接评估与审批翻案线挂起；基础工单域已于 Phase 2 交付、P4-W4 前端消费面上线——封版范围不含已交付的基础 CRUD/评论/关联面。

### 1.1 开源定位与公司信息隔离基线（2026-10-09 所有者定，全仓强制）

> **背景**：项目已从框架搭建进入**具体业务实现**阶段，所有者难免以公司内部文档举例/参考；但本项目定位为**开源项目**，且实现者将在公司内网完成公司特化部分。以下基线对**文档与代码同等强制**。

1. **公司信息零出现**：本仓（docs + 代码 + 配置 + 测试）不出现任何公司内部专有信息——内部系统名/接口契约/报文格式/组织与人员信息/内部文档内容。存量决策记录（dd/roadmap 等）中的"公司内部平台/内网迁移"属**定性背景描述**，保留不改写；**增量文档一律以通用抽象表述**（如"企业统一认证""内部工单平台"级抽象，不落到具体产品/系统/接口）。
2. **对接一律预留接口，不在本仓实现**：所有公司内部对接场景（认证/消息/情报/HR/取数等）= **Port + Adapter + config 挂点 + 桩实现（未配置 fail-fast）**，公司特化 adapter 在内网仓库实现。公共产品名（钉钉/飞书等）作渠道**示例**不受限，但不得绑定为本仓实现目标。**本仓 config 默认值与文档示例一律占位符化**（`example.com`/`<ENDPOINT>` 等）——真实内网地址/凭据只存在于内网侧配置（env/内网仓库），不入库；公司特化 adapter 的注入机制（多实现注册/构建期替换）随首个对接实现定型，本仓不预建。
3. **测试全 mock，数据全合成**：依赖外部系统的测试一律 mock 方式（本仓不持有、不模拟真实公司凭据与报文）；**mock 数据必须合成构造，禁止使用脱敏的真实公司数据**（脱敏不等于不可关联）。
4. **示例纪律**：以公司文档举例产出的设计，落档时必须**脱敏为通用抽象**（举例特征不得残留）。
- 违反处置：视同敏感信息泄漏处理（发现即修）；code review/审计将该基线列为检查项。

## 2. 服务间通信与鉴权

| 项 | 约定 |
|---|---|
| 协议 | **HTTP + JSON**；gRPC 不引入 |
| 服务间鉴权 | **AK/SK HMAC 签名**（utils `aksk`：按调用方发 SK、env 注入、常量时间比较、默认 ±5min 时间窗）+ **专用 network 双防线**。时间窗仅拒绝过旧请求，**现协议无nonce去重、query不入签，不能承诺窗内不可重放**；效果重放由operation/receipt等用例幂等承担，安全参数放签名body，新增协议逐用途评审，不暗改现有签名串 |
| 身份断言 | `X-Operator`纳入签名仅证明**受信发送服务的声明未被途中篡改**，不是用户认证或授权证明；缺失`"system"`只作旧归因占位，不产生系统权限。代用户入口走可信Context/短期请求引用和当前三层授权，后台走登记的受限服务主体。AT透传验签（方案A）不自动启用 |
| 密钥管理 | 内部服务 = env 静态 SK；外部 M2M 平台凭据（api_keys 表/签发吊销）🚦 随调用方出现（09-platform，算法复用 `aksk`） |

## 3. API 设计约定

1. **方法仅 GET / POST**——平台自有 API 继续保留现有方法、路由和权限绑定约定，不引入 PUT / DELETE / PATCH；资源与动作语义由路径、权限码（`resource:verb`）和版本化合同共同描述。**2026-11-13范围校准**：消费方包含前端、内部扩展、任务、其他系统及后续MCP适配器，原“前端唯一消费方、无外部API自描述诉求”的理由不再适用；所有产品能力均应有受权、可发现的对外合同，并通过统一调用接缝进入同一领域用例，详见[能力调用合同](design/capability-invocation-contract.md)。保留GET/POST是既有生态兼容和迁移成本的选择，不限制OpenAPI/schema、机器调用或幂等动作；是否可重试、是否产生副作用由用例合同声明，不能只从POST推断。方法面调整仍须对网关、menu_apis、SDK/前端封装及存量端点统一评审。**辖域界定（2026-10-15 所有者拍板，继续有效）**：本条辖**平台自有 API 面**——第三方组件/协议规定的动作方法不属辖域（我方出站调用第三方时其协议要求的方法，如 S3/MinIO 预签名直传 PUT、HEAD 探测；第三方回调我方时其协议固定的方法，如扫描器/SIEM webhook、OAuth backchannel），按协议实现，**不算违约、无需豁免**。护栏三条：①**隔离**——出站经 adapter/client（utils aksk.Transport 先例）、入站挂专用路由组（`/internal`、`/compat` 先例），协议方法不得进入业务 API 命名空间，域内代码继续讲 GET/POST 语义（防腐层）；②**登记**——每个第三方协议面随段设计稿口径注或落 §3-5 豁免清单，防例外常态化；③**禁反向援引**——不得以第三方协议方法为由变更平台自有端点的方法设计。首批应用例 = [phase5 S5（05 号 §3/§4）](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase5/05-s5-object-storage-richmedia.md)；**业务自有 API 新端点一律按本约定，不适用任何新例**。
2. **POST URL 不携带业务信息**——资源标识/动作参数全部在请求体（GET 的 path/query 参数不受限）；
3. 响应结构统一 utils `errcode` + `response`：信封 `{code, message, data, request_id}`——**code 为业务码（0=成功），不放 HTTP 状态码**；分页固定 `PageData{list, total, page, page_size}`；业务失败直接映射 HTTP 状态码，是否可重试依错误/效果合同判断，不能一概按“4xx不重试、5xx可重试”：429可按限额/退避恢复，写入超时/5xx若效果未知，已接操作凭证的用例须用原`operation_id`查询/对账；尚无凭证的历史写入保留`request_id`并按用例核查，不能暗示没有副作用或直接整笔重试。状态码不证明可以安全重复写；**信封顶层不重复添加HTTP状态字段**（data内领域state/status按用例合同保留，不能因此删除receipt状态）；**创建类端点统一 200（不使用 201/204）**；handler/middleware 不直接 `c.JSON`（探针 `/healthz` `/readyz` 类豁免）；**信封字段增删改 = 破坏性变更**，须评审并同步全部消费方（前端拦截器 + 测试断言）；
4. 错误处理走 errcode 映射，**禁止 raw 500 泄漏内部细节**；错误消息优先引用 errcode 常量，避免内联裸文案（无法与 docs/api/errcode.md 对账）；
5. 存量豁免：zhuzhao 工单管理面 5 处 PUT/DELETE 已随 P4-W1 BK-18 整改为 POST（000030，2026-09-26——豁免消灭，仅留痕）；**taskrunner `/tasks/cancel`·`/tasks/retry` 动词段豁免**（同构违反 §3-2 但性质不同——纯内部 M2M 语义动词段，B 案/W5 已按此形态设计，改=推翻已定契约收益低，业界 RPC-over-HTTP 常态；2026-09-29 P4-W5 前置批注记）；**zhuzhao 侧 `/api/v1/tasks` 组的 `/cancel`·`/retry` 为该豁免契约的镜像路由（透传 taskrunner，2026-10-15 补登记）**；**activelist 数据域 `/:typeName/:id/update`·`/:id/delete`「URL 标识 + 动词段」同条豁免（2026-10-15 清欠批补登记）**——先于 C10 整改批的存量形态、与已上线 ui 消费契约耦合，对端 implementation-plan §4 头部注记在册，整改范围不追溯；activelist 三端点参数段（`/:typeName/deprecate`·`/:typeName/schema`·`/:id/restore`）已同批整改为标识入 body（zhuzhao 迁移 000032 同步 menu_apis）；新端点一律按本约定；
6. **列表端点必须分页**：page/page_size 服务端钳制 + 确定性排序键（通常 id DESC）——禁止无分页全量返回；分页形状统一 `PageData`（offset+total，管理台消费）；**游标/keyset 仅用于机器全量迭代链路（同步/导出），不进响应信封**。**特例在册（2026-10-15 全仓审计立约）**：activelist 列表端点为 keyset 游标分页且 `next_cursor` 进响应信封——动态表百万行量级下 offset 深翻页不可用、zhuzhao-ui cursorPager 已消费该契约；属 offset+total 形态不适用的领域特例，新端点勿援引。时间线备查（2026-10-15 git 考古）：keyset 设计 09-03（activelist `47e3644`）早于公约建纲 09-07（`c4e30b4`——建纲版本条仅要求"必须分页+钳制+确定性排序键"，keyset 实现对当时条款合规）；禁止性扩写 09-09（`f854e35` 三仓信封收敛批）晚于实现 09-08（activelist `dad1b12`）一天且未对存量对账——禁止性条款为既成实现环境后写，非先在约束。建档日期口径注：头注「建档 2026-09-04」与 git 首笔落库 09-07（`c4e30b4`）并存，本文档时间线采用后者（git 实证口径）；
7. **int64 ID 一律字符串序列化**（`json:",string"`）——规避 JS Number 精度丢失；
8. **时间统一 RFC3339**（传输）+ TIMESTAMPTZ（存储）——容器 TZ 统一（§4）；
9. **新增错误码必须登记 docs/api/errcode.md**，编号沿用既有分段，不私造新段；**跨服务（taskrunner/activelist 等）自有错误码使用跨服务段 100000–109999**（activelist=100000–100999、taskrunner=101000–101999 预留；通用语义错误复用 10000 段现有码）——经网关/代理对外暴露前完成映射，6 位码与 zhuzhao 域内 5 位码数值可区分。**段位现状（2026-09-15 四仓审计对账）**：activelist 段已启用；taskrunner 段**预留未启用**（错误量级小，走 typed error + 通用段，见第 10 条，启用属触发驱动）；
10. **错误定义三形态与选择标准**（2026-09-15 审计定版）——按业务码量级三选一：① 码较多（≥5 个）：errcode 集中定义（zhuzhao 模式：`ErrXxx = util.New(码, "中文文案")` + docs/api/errcode.md 登记）；② 需结构化 detail 上下文：apperr 结构体模式（activelist 模式：`Error{HTTP, Code string, Msg, Detail}`，detail 按键序折叠进 message——信封四字段约束下的既定解法；将 detail 升为信封字段仍须走破坏性变更评审）；③ 错误极少（<5 个）：typed error + `errors.As` 映射 + 复用 10000 通用段（taskrunner 模式）。**统一的是选择标准与纪律，不强制统一实现**；
11. **错误码引用纪律**：响应/映射处码值一律引用 errcode 常量（如 `errcode.ErrInvalidParams.Code`），**禁止内联码值字面量**（与 docs/api/errcode.md 对账的前提，第 4 条文案纪律同理）；**服务端验签中间件不得各仓自研**——一律 `utils aksk.GinMiddleware` + `response.AKSKFail()`（2026-09-16 服务间验签统一批：统一信封 + 分档中文文案，归因键 caller/operator 由中间件统一写入，失败现场落 `Verifier.Logger`；aksk 包自带的零依赖默认响应 `{code,message,detail}` 仅限生态外独立使用，**detail 豁免就此撤销**）；**归因键消费方一律引用常量 `aksk.ContextKeyCaller/ContextKeyOperator`（v0.4.1），禁裸字符串**——键名漂移必须编译期可见（2026-09-16 三仓常量化批）；**存量协议兼容层豁免（2026-10-13）**：utils `aksk/compat` 为本条登记在册的唯一例外（承接存量 `x-auth-*` 调用方，独立重实现而非自研中间件复辟）——只挂专用路由组、不与 `aksk.GinMiddleware` 混挂，存量调用方迁移完成后整包删除（[02-auth §存量迁移翻案追记](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase1/02-auth.md)）；
12. **字段格式补充（2026-10-01 四仓联合验证批）**：① **date-only 业务字段传输 `YYYY-MM-DD`**（如工单自定义字段 date——后端 `time.Parse("2006-01-02")` 硬校验），不适用第 8 条 RFC3339；发送侧须按字面格式产出（前端曾以 datetime 控件直发 ISO 时间恒 400，实测教训入册）；② **ID 数组元素与标量同规**——发送侧一律字符串（第 7 条）；`jsonutil.Int64Slice` 双形态兼容仅为**收方宽容**，不构成发送 number 的许可（存量 `.map(Number)` 属违反本公约的欠账）。
13. **500/内部错误必须留痕（2026-10-12 首例驱动：首页统计卡 `GET /tickets` 瞬时 500 事后无迹可查）**——① 未分类错误（非业务码）由 zhuzhao `writeServiceError` 中枢统一落 ERROR（`request_id/path/err` 明细，service error without http mapping 同规格）；② 服务源头**禁止吞错不落直接返回 ErrInternal**（存量零容忍：notification list 为首例补修；新增即审计项）；③ panic 不占本条——既有 Recovery 中间件口径（slog 堆栈 + PanicSink 指纹聚合落库 + 指标计数）；④ 前端/反代错误体归口各端点（blob 错误体解析属前端请求层职责，zhuzhao-ui 请求层已实现）。
14. **JSON 序列化形态公约（2026-10-14 三仓契约审计批立约；审计明细随 zhuzhao deliverables）**——① **同概念唯一 wire 形态**：同一业务概念在列表/详情/请求/响应各面编码必须一致（反面在册：taskrunner params 转义字符串 vs JobView 原生对象双形态——升级为 ui 协同决策项收敛）；② **「无值」按语义分组单表达**：关系指针类（`parent_id` 等文档拍板形态）出 `null`，回填/enrich 类（`*_name/*_no/last_*`）值类型 + `omitempty`（空即字段消失）——同组字段禁混两形态（反面在册：Ticket 回填四字段、Role.ParentID 偏离方已修）；③ **bool 恒出、数组恒不 null**：`false` 不得被 omitempty 吞（反面：Field.Sensitive 已修），空数组出 `[]`（`jsonutil.Int64Slice` nil 亦编 `[]`）；④ **零值有语义的数值禁 omitempty**（attempts/count/duration 类，反面：死信载荷 Attempts 已修）；⑤ **写响应回显规范化后的持久值**（Create/PATCH 响应与后续 GET 必一致，反面：relation_type 已修）；⑥ **PATCH 显式设计 null 语义**——指针/RawMessage 字段对显式 `null` 必须拒绝或明示忽略，禁直通落库（反面：taskrunner params 已修为 400）；⑦ 出站 int64 ID 恒 `,string`/`Int64Slice`（含分页游标/回显数组，反面：after_id、role_ids 已修）。**新增跨 HTTP 字段先对表本条**。

15. **周期任务归属（D18 调度分工口径，2026-10-20 双审计立约 / 2026-10-21 补录）**——进程内 CronScheduler（zhuzhao `cron_scheduler.go`）**仅承接平台维护型扫描**：超期 / 到期 / 终态对账 / GC 这类需同进程 DB 事务、单实例 advisory lock 的内务任务；**业务任务、脚本、连接器拉取、及一切需要重试·死信·审计·UI 可见的周期工作一律 taskrunner**。判据=任务性质而非大小：属业务域或需独立可观测/重试语义 → taskrunner；属平台自身维护且需与业务写同事务 → 进程内。护栏：新增周期任务先对表本条（归属歧义=评审必问）；CronScheduler 不再承接业务任务（存量无违例——audit_archive/GC/timeout_scan 三任务均维护型）。

## 4. 工程结构与代码组织（Go服务基线）

以下为Go服务的共同职责与既有骨架，不要求五仓及后续仓库物理同构。公共库、UI、contract/private-connector按[G06仓库profile](design/engineering-execution-design.md#g06仓库规格与规则同步)采用适用规则；有实际职责才建目录。跨语言共同语义、允许差异和验证见[生态一致性合同](design/ecosystem-consistency-contract.md)，不因本节标题批量搬现有模块。

| 项 | 约定 |
|---|---|
| 分层 | handler → service → repository（handler 禁 DB、service 禁 HTTP、repository 禁外层依赖）。**判定口径（2026-10-15 审计成文）**：禁令禁的是能力越界（handler 触 DB 连接、service 发 HTTP、repository 依赖上层）——非越界用途的 stdlib 类型引用（如 `http.MaxBytesError` 判型、`sql.NullTime` 扫描）不判违；handler 引 repository 查询 filter 结构体属灰区，以 `architecture_test.go` 白名单制管理 |
| 目录结构 | Go服务既有骨架：`cmd/<server>/`入口、`internal/app/`（wire装配）、`internal/`内的handler/service/repository/model/middleware职责、`internal/pkg/`（服务内纯机制构件，**升格zhuzhao-utils须满足§5边界**）、`configs/ migrations/ scripts/ docs/`；同名目录跨服务职责一致，具体目录仅在实际需要时建立；领域隔离布局可随模块演进 |
| 依赖注入 | google/wire（装配收敛于 `internal/app`） |
| 配置 | yaml + env BindEnv 覆盖（viper；env 前缀各服务自定：`APP_`/`TASKRUNNER_*`/`ACTIVELIST_*`）；敏感值（SK/密码）env 注入不入库不入 git；`${VAR}` 插值展开为可选增强（activelist 已实现，非强制） |
| **命名约定** | 文件名 snake_case（repository=`<域>_repo.go`、handler=`<域>_handler.go`）；package 名小写单词与目录同名；构造函数 `NewXxx`（包内单主类型可裸 `New`），wire provider `provideXxx`；接口定义放**消费方**（最小接口）+ `var _ Interface = (*Impl)(nil)` 断言；sentinel error 命名 `ErrXxx`、消息带包名前缀小写英文（`"store: job_run not found"`）；常量就近定义于使用包（不设集中 consts 文件），导出 CamelCase / 非导出 camelCase，禁 SCREAMING_SNAKE（2026-09-15 四仓审计将事实惯例升格成文） |
| 优雅启停 | 信号处理 + 依赖关闭顺序；**防孤儿进程**（先核监听进程归属，只停止本会话所有的目标进程；占用不明时拒启，禁止按端口杀他人服务） |
| 门禁 | 统一 Makefile：`lint`（vet + gofmt）/ `test` / `build`；zhuzhao 另有 `test-integration`（-race -p 1）与 `acceptance` 四档链；**前端仓（zhuzhao-ui）另立六件门禁**（lint/typecheck/test/audit/build/test:e2e——E2E 打真实五栈不用 stub，规格见 phase4/01 号 §7），分仓各跑互不掺和 |
| 健康检查 | **zhuzhao**：`/health/live`（存活）+ `/health/ready`（检 PG/Redis 硬依赖）；**子服务（taskrunner / activelist）**：`/healthz` + `/readyz`（检各自硬依赖：Redis/PG） |
| 时区 | 容器固定 `TZ=Asia/Shanghai` |
| **代码注释** | **关键函数必须注释**：导出符号有 doc comment（说什么）；复杂逻辑/安全相关/非直观分支注释写**为什么**（不复述代码）；对外 API 带 swagger 注记。惯例：中文注释 |
| **文件规模** | 单文件 **超过 200 行即评估拆分**（按职责/子域切，不机械按行数硬切）；新增文件尽量低于该阈值。存量豁免：已冻结模块（ticket）与历史大文件不做突击拆分，触碰时顺手拆 |

### 端口分配纪律（2026-10-26 立约）

全生态端口分配唯一权威 = [ops/port-allocation.md](ops/port-allocation.md)——新增服务、新增端点、新增测试基础设施**先查表登记再取号**；固定端口从分配表取、动态端口走 testcontainers 随机分配；冲突用环境变量覆盖（`APP_PORT` / `BASE_URL` / `E2E_API_BASE` 等既有变量），不改脚本硬编码。跨仓（taskrunner / activelist）端口在同一张表登记。

## 5. 公共包（zhuzhao-utils）

- 清单：crypto / errcode / jsonutil / jwt / logger / postgres / redis / response / validate / aksk / aksk/compat（**11 包**）；**版本以各消费者go.mod为准**（2026-11-08核对：主仓/activelist pin v0.4.4-0.20261106080630-cd759a040245，taskrunner仍v0.4.2；历史v0.4.2发布内容如下，不代表五仓同步升级）——v0.2.0 含 aksk、v0.3.0 含 RefreshClaims.Pwe、v0.4.0 验签统一批（AKSKFail/归因收编/Verifier.Logger）、v0.4.1 归因键常量 + AKSKFail 文案修正、**v0.4.2**：aksk/compat 存量协议兼容层（签名+验签+gin 中间件+出站 Transport，独立重实现、零新依赖、与内部 aksk 零耦合，见 [02-auth §存量迁移翻案追记](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase1/02-auth.md)）+ jsonutil.Int64Slice 补 MarshalJSON（发送侧 ID 数组一律字符串）+ jwt ParseRefreshToken 过期错误 ErrTokenExpired 哨兵 + postgres 移除 MaxIdleConns 口径误映射；各仓 pin 去 replace（临时 replace 仅限联调窗口）；
- **抽取边界：只抽无数据依赖的纯工具**——绑定 zhuzhao 库 schema 的构件（如策略谓词）不进 utils（design-decisions §25.3）；
- 版本策略：语义化版本，发版后各仓 pin（去 replace）；临时 replace 仅限联调窗口；
- **新增第三方依赖必须说明理由与替代方案**（go.mod 铁律）；公共能力优先沉淀进 zhuzhao-utils 而非各仓自引。

## 6. 可观测性

| 项 | 约定 |
|---|---|
| request_id | `X-Request-ID` 头进出全程透传；zhuzhao 生成（`req-`+32hex）→ 透传下游 → 回调带回；与既有业务request_id及旧trace_id显式映射。旧trace_id不因此成为W3C trace/span身份，也不作为业务效果幂等键 |
| 访问日志 | 统一中间件出口，每请求一行，行名统一 `access`；**标准字段**：method/path/query/status/duration_ms/request_id/operator/auth/caller（仅服务间验签场景）/ip；**`auth` 身份平面**（jwt/aksk/none，2026-09-16 归因口径拍板）：operator=谁在操作（username→签名透传 X-Operator→anonymous），auth=以什么形式接入——两维分列避免「未登录人类」与「服务动作」语义混叠，M-UAA 后 auth 可细分为 jwt:local/jwt:sso；**适用范围：仅多身份平面服务（zhuzhao 网关/IAM）需要 `auth`，单平面子服务（taskrunner/activelist 纯 AK/SK）可省略**；`caller` 三仓恒出（无验签场景空串占位，行结构稳定供 ES 索引）；耗时字段统一 `duration_ms`（2026-09-15 统一：zhuzhao 原 `latency`、taskrunner 原 `cost_ms` 已改名）；query 超 4KB 截断；网关对 proxy 路由**跳 body** |
| 审计 | 已有主仓请求级audit_logs、显式登录审计和部分业务操作点；统一业务审计查询/治理归主仓，来源服务仍拥有本域事实及可靠交接凭据。原“服务零业务语义日志”不禁止来源持久执行/数据变更事实，也不允许服务猜主仓业务结论。跨入口可信审计与跨仓汇集尚待OBS实施 |
| 判定日志 | L2/L3 判定落 `policy_evaluation_logs`（B11①，E-① 已实施）；归档超期导出 JSONL 后删行（B11②/E-③，保留期 180 天可配置） |
| 日志框架 | utils `logger`（slog + lumberjack，JSON Lines，字段稳定命名供 ES 演进） |

**2026-11-13统一日志审计补充（新增设计、存量待实施）**：准确现状、字段profile、写入/查询权限、失败与保留策略、净增及出口归[统一日志审计合同](design/unified-observability-audit.md)，跨仓一致性见[矩阵](design/ecosystem-consistency-contract.md)。上表已有访问日志字段和截断不证明存量已完成敏感值脱敏、可信归因或跨实例可靠投递。

- 运行诊断日志、可信业务审计、领域事件/执行历史分别承担排障、责任留痕和业务事实；HTTP 200、trace或审计表不能代替业务receipt、outbox和状态机。
- 页面/API、内部、工单、计划、事件、Agent/MCP与私有adapter进入同一受控用例时，沿同一可信上下文记录；服务身份、实际操作者、代表的主体和来源分别归因，未验证头部不能作为已认证操作者。
- 日志只允许必要字段，先按schema/字段白名单脱敏再截断；code、token、密码、私钥、cookie、原始公司报文与无权字段不进入普通query/body/error日志。OBS01处理已有query/body记录缺口；新增入口不能以4KiB截断替代保密。
- 对**已批准纳入原子强审计的操作**，成功审计随本地业务写同事务持久化；SetRoles/AssignMenus两试点的本地成功审计失败回滚政策已由F017明确确认，当前仍未实现；不自动扩大到其它操作。跨服务由写主保存事实/交接凭据后受控汇集；外部采集不可达不应丢失本地必需证据，也不能变成无界排队。普通日志/trace可按预算丢弃或采样并显影，获准强审计不得因此采样掉。
- 审计查询、导出、关联跳转和保留管理分别授权；类型业务管理权与个人待办不自动取得全平台运维日志或审计权。持久审计的范围与导出沿当前授权，变更留痕；追踪信息不附送资源读取权。
- 既定永久执行记录、判定日志既有归档与未来生产保留政策分开；统一采集不偷偷删除原运行历史。独立模式不依赖企业日志平台、外部collector或企业UAA才能启动。实现继续先冻结预期、取得目标红例再转绿，验脱敏、伪造身份、审计失败、跨入口及多实例恢复反例。

## 7. 权限架构（SSOT：design-decisions §25；三层详设：authz.md）

> **2026-11-15模型复评**：[权限模型与引擎选择](design/authorization-model-and-engine-choice.md)区分RBAC/ABAC/ReBAC、PBAC治理和L1/L2/L3检查职责。首版继续现有Casbin＋领域资源策略，旧“ReBAC/PBAC不演进”“行级决策逻辑不可能集中”等绝对论证退役；不等于批准外置引擎迁移或放宽当前授权边界。

> **2026-11-12企业治理补充（目标、未实现）**：本地三层判定不代表所有分配都由本地管理；企业模式的账号/受管角色和绑定、条件纳管数据范围按[UAA合同](design/uaa-governance-integration.md)确定写主。目录语义由核心/扩展所有者维护，中央结果写入受限本地投影；直接/组织/继承的有效来源和会话/策略撤销均须验证。独立/mock模式保留，本地应急不自动放开公司认证或中央管辖授权。

1. **PDP/PEP 分工**：独立模式的身份/角色/组织管理与企业模式的本地执行投影**集中一份**（zhuzhao库；企业受管分配权威仍在中央，不建设第二个分配写主）；资源所属模块负责落实对象检查/查询过滤，策略决策可进程内，也可在后继评估集中引擎。**本项目当前网关**做认证、路由级授权和身份断言透传，不承担全部对象判定；不能据此推断业界不支持集中PDP；
2. **三层**：L1 功能资格（当前HTTP由Casbin角色×path×method执行）→ L2 对象/数据范围（builtin或领域Resource，Registry接缝）→ L3 对目标的动作授权。是检查职责，不是与RBAC/ABAC/ReBAC竞争的模型；状态/证据等业务不变量仍由领域执行。共同用例补强按C04/CE及能力合同实施，未接入口不能视为已经受同一守卫；
3. **平台策略库**（触发驱动）：`org-member`/`owner-only`/`role-gated` 三内置 + `Builtin()` 一行注册；**适用前提 = 资源表在 zhuzhao 库**；跨库资源走参数级组装（E-⑤ 模式）；
4. **Q5 禁令**：L2/L3 判定每请求实时查询，**不缓存**；任何缓存提案必须连同失效级联方案评审；
5. **引擎按实际成本评估**：首版保留Casbin＋领域策略，不自建通用图/策略语言；PBAC可与角色、属性和关系规则共存。规则复用/独立治理困难时比较Cerbos/OPA/Cedar，关系复用/跨域查询困难时比较OpenFGA/SpiceDB；参见[模型复评§6](design/authorization-model-and-engine-choice.md#6-分阶段处理保持既有核心排期)，旧11-authz §5为历史参考，不是排他的门槛。实际接缝是`resource.Resource/Registry`的`Authorize/GetFilter`，SQL过滤及事实同步仍有迁移成本，不承诺仅换实现零返工；
6. 角色自定义全链（角色 CRUD / AssignMenus / org_roles 组织赋角 / BFS 三源展开）为平台本职，所有服务共用。
7. **权限码命名与注册**：码 = `resource:verb`（K8s verb 规范同款，禁复合码）；服务 API 的码↔路由绑定一律迁移申报（声明式，与代码同版本，design-decisions §26.2），运行时只开放菜单/角色绑定管理，**不开放 API 绑定编辑**。
   - 存量例外注记（2026-09-09 对码盘点；2026-09-11 泛化）：**层级子资源三段形（`resource:subresource:verb`）按同口径允许**——适用 `ticket:type:manage`（000018，早于本公约）及 activelist 权限面四码 `activelist:type:read|manage`、`activelist:data:write|read`（000024）——语义为层级子资源而非复合动词，保留不改（改码 = 破坏既有角色绑定）；`role::superadmin` / `role::admin` 为 Casbin 角色名命名空间，非权限码，不在本公约范围。

## 8. 数据与迁移

| 项 | 约定 |
|---|---|
| 迁移文件 | **up/down 成对**；编号**全局唯一**（zhuzhao 仓内按 A2 规则：谁先启动谁占用，后者整体重排）；**各独立服务迁移编号自成体系，与 zhuzhao 无关** |
| 写法建议 | 优先幂等（IF NOT EXISTS / ON CONFLICT / DO $$ 判列）；zhuzhao 集成测试容器按 testutil **显式清单**重执行——**新迁移必须同步登记该清单**，漏登 = 测试容器缺列全包炸 |
| 建表基线 | id 自增 / version 乐观锁 / created_at·updated_at / 软删 deleted_at（唯一索引配 `WHERE deleted_at IS NULL` 部分索引）；业务唯一键语义固定后建部分唯一索引。**taskrunner 豁免在册（2026-10-15 登记）**：schema 代码内嵌无版本化迁移文件（其 docs §10 条件登记——演进频率上升再评估）；job_runs/jobs 为任务域状态机表，无 version/created_at/软删属状态机语义而非业务实体，基线不适用 |
| 事务与并发 | 跨表写**必须同事务**（检查+写入同事务，防 check-then-act 窗口，B4-5）；悲观锁按场景选用（FOR SHARE 防写锁窗口读旧快照 / FOR UPDATE 队列竞争 / advisory lock 串行化长操作，BK-11/B3-2 模式）；**全表带 version 乐观锁**（并发写 → ErrConcurrentModification）；失败路径必须整体回滚不留部分写 |
| 跨库边界 | 服务间**不直连对方库**；身份数据需要时走事件同步副本（契约由数据接收方定义） |

## 9. 测试约定

| 项 | 约定 |
|---|---|
| 三档分层 | **单测**（无 build 标签，plain `testing`，不起容器）/ **集成**（`//go:build integration` + testify + `-race`，共享 PG 容器）/ **acceptance**（bash 黑盒 API 验收，四档链式——与 Go 测试互补：前者测权限语义，后者测端到端流程） |
| 容器与迁移 | 集成测试共享 PG 容器（testutil）+ **显式迁移清单**——新迁移必须同步登记该清单，漏登 = 测试容器缺列全包炸（000019 教训） |
| 数据隔离 | fixture **每跑唯一化**（uniqueSuffix）；清理用 `t.Cleanup`（软删释放唯一索引/删行）；跨测试残留数据 = 隔离债，修 bug **必带回归测试** |
| 负向用例 | 权限类功能**强制三断言**：可见 / 不可见→404 / 越权→403；错误注入（DB 错误→拒绝不留部分写） |
| 隔离复验 | `-count=1` 为门禁基线；`-count=2` 作数据隔离的复验手段（隔离债的探测探针） |
| 测试包选择 | 默认**同包**（可测非导出符号）；对外契约/集成行为验证用 `_test` 外部包；同仓允许两种并存、单文件二选一（2026-09-15 成文，四仓现状即混用） |
| 并发回归测试纪律 | **每个并发竞态 bug 的修复必须附带能复现该竞态窗口的回归测试**（F-B1/F-A1 先例）——纯逻辑修复无回归 = 可静默回归；`-race` 只抓测试实际触发的交错（运行时检测器非静态分析），"开着 -race"≠并发安全 |
| 并发测试形态 | 栅栏同步（`<-start` channel 确保 goroutine 同时发射）+ 少量 N（3–5 个即可暴露丢键/竞态；>10 在集成池+`-race` 下排队超时）；确定性构件级测试优于概率性端到端（如 F-A1 的 `DeleteRowIfPending` 返回 false 守卫，比模拟完整 GC×confirm 交错更可靠） |
| 测试即验收 | 测试 = 可执行的验收标准：写不出测试说明设计未想清（回 §11 设计阶段） |
| 验证覆盖三防 | **往返比对**（版本切换/格式转换类断言 round-trip 结果一致，非仅断言操作成功）、**负向校验**（必填/唯一/边界在服务端断言；唯一性优先 DB 部分唯一索引而非"先查后写"）、**接线检测**（配置存在 ≠ 已接线——装配遗漏以启动 fail-fast / 路由对账兜底）——"验证方法覆盖不到"是空壳/静默失效类缺陷的共同根因（2026-10-26 外部平台系统性教训回填） |
| 集成测试数据保留 | 引擎/流程类长链路集成测试**默认保留现场**供人工查验，显式开关（env）才清理；测试实例号/键名带唯一前缀防跨跑冲突 |

## 10. 安全基线

| 项 | 约定 |
|---|---|
| 登录 | 失败锁定（Redis Lua，fail-close）；登录事件显式审计（含 method=sso/local） |
| 密码 | 复杂度策略（网关化后=门户责任，待实施 C）；HR 同步账号密码为占位值，SSO 上线后默认禁账密（`auth.local_password_for_hr`） |
| 限流 | API 级限流（网关职责，复用 Redis Lua 基建）；登录限流 fail-close |
| 会话 | AT/RT 双 token；Logout/改密吊销；SSO 后 `source=hr` 禁账密旁路 |
| MFA | 未立项（触发驱动） |

## 11. 开发工作流（先框架 → 先测试 → 分批实现）

**设计原则：对齐业界实践**——实现可以先不完整，**设计思路必须与业界成熟形态一致**。设计评审的必答题是「业界怎么做」：说不清就先调研，有对照再动手（现有对照范例：PDP/PEP = NIST 框架、投递语义 = at-least-once、服务签名 = AWS SigV4 式 HMAC、可见性 = tag-based ABAC、组织树 = ltree；总方针 = **抄模式不抄架构**）。「业界没有先例」多数情况说明问题定义有误。

**标准节奏（2026-09-04 所有者拍板）**：

1. **决策面清零再动工**：动工前把拍板项/语义规则全部关闭并写进设计文档（参照 M-E 的 P1–P7 流程——决策清零后「剩余均为实施项」）；跨仓库的契约变更**先改契约文档、联调冻结前提出**（C11 教训）；
2. **先搭框架，不急着实现**：接口/类型/路由/装配/迁移骨架先立起来（保持编译通过），行为留空或显式返回「未实现」（如 501/`ErrNotImplemented`）——**禁止静默空实现**（半成品被误当完成是最难排查的坑）；
3. **测试先行**：按设计把测试用例**全量**写完（正/负向/边界/权限拒绝路径），先跑出红——测试就是可执行的验收标准，写不出测试说明设计还没想清；
4. **分批实现**：按设计分小批填肉到绿，**每批结束保持全门禁可过、主干可交付**，不留跨批次的半成品；
5. **小步快跑提交**：一个逻辑批次一个 commit（中文提交信息 + 验证证据），**禁止一次提交大段代码**——提交粒度以「可独立 review」为锚点（参照 b4cfe96：16 文件为量级感知上限）。

**2026-11-13单维护者/AI协作补充：上述五步继续有效，不以“AI生成快、独立审查或门禁绿”替代测试先行。** “决策清零”和“用例全量”针对当前获准实施的模块/逻辑批及必要前置：先冻结其业务预期与正向、负向、边界、权限拒绝用例，再实现；远期Phase仍按设计窗口深化，后续新增行为须先补设计与红用例。尚未写出可检验预期的部分不得以“已有规划”直接编码。

- **红的含义**：先确认测试因目标业务行为缺失/错误而失败；缺依赖、语法/编译、数据库不可用或夹具错误不算有效红例。缺陷修复先复现旧错误，再修复到绿；新扫描/运行时守卫按适用规则做变异验牙，§9及§12-10的并发回归/至少8次稳定红纪律保留。
- **红绿证据与提交**：红→绿发生在隔离工作树，保留输入、候选、命令/退出码和关键断言；不要求先提交失败测试。每笔提交仍遵本节及§12全门禁绿、文档回填和三节说明，禁止把红测试单独合入main或用skip掩盖。
- **预期独立于实现**：测试预期来自已确认业务合同；未经明确业务理由，不得删断言、加skip、降低阈值或改预期来迁就实现。合理需求变化可以调整测试，但须说明前后业务语义，并将测试/fixture、CI、阈值、豁免及协作规则变更在评审说明中单列。生成类型或schema一致不代替真实效果验证。
- **小批与审查**：一个可独立验收的行为为一批，包含关联测试和必要接线；无关重构/升级分开。实现与新上下文审查分别消费需求/合同、实际diff及原始证据，审查者不能只复述作者摘要。每次复验绑定准确源码/运行组合；多agent同意不作为安全保证。三节说明可用一页短卡呈现，字段和样例归[实施交接](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase6/implementation-handoff.md#单维护者短审阅卡)，不新增平行长报告。
- **测试分层及启用边界**：大量合成mock、contract与real分列，关键真实授权/数据/服务链仍须实证。分档门禁不改变代码变更测试先行原则；现行`document/reference/ordinary`规则以[ENG-D01b](design/engineering-execution-design.md#eng-d01b分档门禁合同)及`quality-gate.py`为准，五仓同步。说明文档执行本候选轻量检查，隔离参考另跑定向验证；业务/运行输入/测试/CI/豁免及协作规则仍走完整适用门禁，混合取最高档且保留参考检查，未知从严。本机制首次引入走原完整门禁，不追溯免测；AI建议、文档检查及旧SHA绿色均不替代适用的新候选验收。
- **原话与完成声明**：新增要求、纠正及确认先回填来源索引，简短同意绑定明确前文；交付分别报告审计/设计成熟度、范围计价、实现、运行与部署。每轮收口先从原始输入和实际产物独立回查，再运行`make planning-check`检查来源截止与遗漏/重复映射、未完动作、检查身份及来源/估算摘要绑定、缺证据/NOT_RUN、未计价增量与mock/real矛盾。该检查只拦结构性虚假收口，不能自动判断原话是否被正确拆解或证据内容是否充分；真实语义仍须新上下文审阅。检查通过不得替代本节及§12的适用门禁，亦不证明远端required checks保护已配置。

**配套纪律（本项目实测教训）**：

- 收口/替换类操作用 grep 全量清点对账，**不凭记忆宣告完成**（setupD9 漏网教训）；机械批量替换（sed）后必须全量 grep 残留并逐行核对（多行 VALUES 曾被吞括号）；
- 基础设施登记与代码**同批**：新迁移 → testutil 迁移清单 + 迁移地图；新端点 → 权限码/menu_apis + SSOT 索引；
- 改 API 契约后**重启常驻进程再验收**（acceptance 打 33333 常驻 server，旧进程 = 过期 API 假绿/假红）；
- 门禁未绿不算完成；门禁失败如实报告，不掩饰不跳过；
- 完成（DoD）= 门禁绿 + 文档回填（SSOT/变更记录）+ 变更评审说明三节。

## 12. 工程与协作纪律

1. **提交**：中文提交、分批提交（一个逻辑批次一个 commit）、**先验收后提交**（全门禁绿才可提交）、push 单独指示；
2. **变更评审说明**：任何 `internal/ migrations/ configs/ cmd/ docs/` 改动附带三节——改动摘要 / 影响面 / 验证证据；未跑门禁必须如实说明；
3. **文档体系规范（2026-11-16整理）**：五仓各自以 `docs/` 为唯一人工文档维护根，分类、命名、状态、Git保留、创建/收尾和迁移检查只维护[文档维护约定](documentation.md)，各仓AGENTS作为必读入口。ADR记重大架构决策，design-decisions保留演进拍板（编号不回收），modules解释长期能力；每份SSOT含变更记录，断言与实际代码/迁移对账。当前规划统一在主仓planning，实现合同/指南归实现仓；必要正式时点报告归review/reports，保留准确基线、原失败及后续回链。可复用方法、空白模板和开发提示词从[工作资料库](toolkit/README.md)复用，原件与执行实例分别保存；产品运行输入和工具识别位置按真实消费者保留。原始材料与收据按[材料目录](materials.md)归仓库外档案，ignored `.codex/`仅作执行工作区；停止跟踪前保留独有结论/必要输入、原件及恢复依据。不得在src下另建散落长期知识库；本条不改变工程门禁、业务规则或操作授权；
4. **编号 namespace**：W（Wave）/ IW（独立窗口）/ BK（backlog）/ E/D（16 号配套）/ P（待拍板）/ F/C/AB（各评审文档本地）——引用前必查归属；
5. **触发条件驱动**：暂缓 ≠ 搁置——未命中的能力不提前实现，触发器写清（冻结的工单模块同此纪律）；
6. **跨仓库契约变更**：先改契约文档（双方仓库同步）→ 再改代码；契约冻结（联调开始）后变更成本陡增。**改 wire 形态（字段类型/omitempty/指针化/序列化行为）五点必查（2026-10-14 契约审计批立约，三例在册：MaxIdleConns 跨仓破坏/A5 镜像 struct/schema.d.ts 三方矛盾）**——① 消费端 Go struct（grep 四仓字段名）② 测试侧镜像解码 struct ③ swagger 表达（数组 ID 字段带 `swaggertype:"array,string"`，CI 有 swagger 新鲜度守卫）④ zhuzhao-ui codegen 触发 ⑤ 文档口径（含「待发/已发」类措辞）；
7. **分支与版本（2026-11-13按所有者确认更新）**：五仓以main为稳定主线，全部改动使用短分支经PR合入，完整适用检查通过后允许单维护者自行合入；取代旧“小批直接main”和兄弟仓≤1–2批直提豁免。独立写任务使用独立worktree/运行环境；跨仓改动互引批次及准确消费者组合，不强制兄弟仓常驻同名phase分支。阶段集成分支只按已确认需要设置，合流和删除按实际授权执行。zhuzhao-utils按语义化版本另行发tag，消费者各自pin；合main不等于发版或部署。远端保护/required checks须G02/G03实际配置与故障反例证明，不由本条文字宣称生效；默认不自动push、合main、release或切共享环境。

   - **历史顺序记录，已由Phase5五仓main承接完成（2026-11-07原指令）**：主仓、zhuzhao-ui 的已验收审计候选已正常合流至各自实际 `phase5`，后续修复直接基于该阶段分支；taskrunner、activelist、zhuzhao-utils 没有常驻phase5，继续使用Phase5用途的 `codex/phase5-audit`。旧来源分支经逐项审核、完整archive ref和bundle备份后移出本地heads，固定hash及工作树目录保留，详B16报告。该时点任务仅Phase5检查、审计、修改及工作区收尾，不合main、不准备main PR、不提前创建Phase6；这是历史顺序，不覆盖当前统一PR政策。后续须先将Phase5按授权整合进main、核验五仓承接基线，再从main切Phase6；10-28允许从phase5先切的例外被取代。分支push不自动要求tag/正式release，utils现有不可变pseudo-version继续供本轮验证，正式main/tag发布按既有规则另定。

8. **CI 红窗纪律（2026-10-14 立约，10 月四例归因驱动）**——main 单主干下 CI 红窗即主干破损：① **push 后验绿再收工**：push 会话必须确认本轮 run 结论（`gh run list` / Actions 页）才算交付闭环——push 不是终点，绿了才是（§12-1「先验收后提交」的自然延伸）；② **红窗禁叠新批**：发现红先归因修复，修复提交信息引用失败 run 并注根因分类（契约未同步 / 门禁漏跑 / 依赖环境 / flaky）——分类积累方能识别真 flaky；③ **同 HEAD 重跑即绿 = 疑似 flaky**：登记后排查，禁止无归因 re-run 当修复；④ **拆笔不破主干**（细化 §11-4）：同批拆多笔时每笔独立可过门禁，类型/契约类双侧变更（类型定义 + 发送侧）禁拆笔；⑤ **跨仓契约变更双仓同窗推送**（§12-6 配套）：生产端先推、消费端后推的窗口期必致消费端红窗，契约批两仓提交齐再一起推。

9. **提交信息格式（2026-10-19 立约，所有者观察驱动——Conventional Commits 1.0 骨架 × 中文适配）**：
   - **结构**：`type(scope): 摘要` 主题行 → **空行** → 正文（分点自由）→ 可选 footer。主题行与正文之间**必须空行**——`git log` 短格式只取主题行；
   - **type 枚举**（小写）：`feat` 新功能 / `fix` 缺陷修复 / `docs` 文档 / `refactor` 重构 / `test` 测试 / `chore` 构建·工具·杂务 / `build` 构建系统·依赖 / `ci` CI / `perf` 性能。不确定时取主要意图，**一笔提交一个 type**；
   - **scope**（可选，小写）：域或模块——`auth` / `ticket` / `storage` / `jobs` / `audit` / `org` / 文档组如 `phase5` / `standards` / `review`。跨域批次取主落点或省略；
   - **主题摘要长度：去掉 `type(scope): ` 前缀后 ≤50 字符**（2026-10-30 所有者拍板放宽，原 ≤40；2026-11-08明确按既有扫描器的摘要计数口径，非含前缀的整行长度——四兄弟仓纪律审计实证 ui 30/30、taskrunner 17/20、主仓近 20 笔 66–107 字系统性失守，规则长期背离现实即形同虚设）；**摘要只写「改了什么」一句话级**，细节（论据/级联清单/修法对比）全部进正文——主题行是索引不是正文；祈使语气、结尾不加句号；
   - **正文**：分点或分节自由；建议含「为什么改」（一句话）+ 变更要点——与 §12-2 变更评审说明三节的关系=**commit 正文是评审说明的持久化锚点**（回复中的评审说明随会话消逝，commit 不消逝）；**改动摘要多条时编号（①②③…）、单条不编**（2026-10-20 所有者立：三收益——逐条可引用[与批次 B5-1/拍板 S5#1/外审发现 P0-1 的编号生态同构，评审/回归时可直接指「摘要第 N 条」]、完整性可对账[编号缺号一眼暴露漏写，与 git diff 逻辑块数对账]、①式与段稿变更记录内嵌编号同形且 grep 友好）；
   - **修复批「同类扫描」行（2026-10-29 立——BK11 四连/GC 三连/转义四连等六条接力链复盘立法）**：fix 类提交正文改动摘要末尾须含一行 **`同类扫描：已扫 X/Y/Z，无同类残留`**（或列出发现的同类点及其处置）——修复时扫同类点成本分钟级，漏扫的返工成本是接力修复链（每链 2–4 笔）；文档批同等适用（改状态词先文件内全文搜索该词——「改 A 漏 B」族防范）。
   - **披露一致性（2026-10-23 立——v3 审计实证四次同型错位后成文）**：提交正文的改动摘要与实际文件集**必须一致**——声称「XX 文档同步/修正」则该文件必须在 `git show --stat` 文件集中；代提交/并行会话代入库时代码件与正文归属错位须在正文显式声明（「代码件经并行会话随 <hash> 入库」）；多变体提交（如 fix+docs 意图）取主 type 单枚举，文档面改动在正文分点列明。动因=dc9acd7「review/11 同步」声称落空、33b42a7/b101cc6 代码件归属错位、b743c7f 未含 errors.go——披露失真直接误导审计对账（登记 vs 实态双向核对的成本随每次失真放大）；
   - **push 决策点扫描（2026-10-20 立——发现链第 1 道）**：所有者下 push 指令前必跑 `make commit-lint`（默认先用当前分支的本地 origin 跟踪窗口，未跟踪时按下文判定 Core 首推；`make commit-lint RANGE=HEAD~20` 扫指定范围），违例先本地 `git rebase -i` reword 再推——**本地历史是可改窗口，push 后才是不可改线**；并行会话的提交随主线 push 连带上远端，故扫描对象是待推送全窗口而非单会话自身提交；已 push 存量不追溯；CI 对推送范围校验为第 2 道兜底（发现及时但已不可改）；动因=格式违例屡次在被后续提交覆盖后才被人工发现（rebase 代价随覆盖深度增长），机械发现点必须前移到唯一的人眼决策时点（本条即下行「push 前置三件」①的细则）；
   - **push 前置三件（2026-10-20 立——push 闸门完整形态；同日补细则二条——功能批判定机械口径+报告钉窗口）**：① `make commit-lint` 全绿（格式层，细则=上行扫描条款）；② 窗口内功能批次（含 API/迁移/安全面变更）验收/审计状态明确——已收口、深读审计已核验、或所有者明示带风险直推；**功能批判定机械口径**：窗口内提交触及 `internal/` `migrations/` `configs/` `cmd/` 即功能批，混合批次从功能面判定；纯 `docs/` `scripts/` 提交为豁免类；③ **窗口核对**——待推送集合=已检查集合（并行会话 push 连带效应：窗口混入未审计新提交时先补查再推）；**报告钉窗口**：验收/审计报告记录固定端点和新增 OID 集合，已有目标记录旧 OID，Core 首推另记录已发布 main 和启用基线，push 时按实际目标核差集，差集非空即先补查；commit 照常批批走不冻结（本地可塑），push 才是统一检查的闸门；
   - **footer**（可选）：`BREAKING CHANGE: <说明>`（破坏性变更必标）/ `批次: P5-B5-1`（phase 批次关联）/ `Refs: <文档锚点>`；
   - **AI辅助署名（2026-11-18所有者确认）**：Author/Committer沿现有身份配置如实记录，AI参与按实际角色人工记录，共同作者身份须可核实；从新提交起执行，不追改已推送历史，不新增自动署名守卫。账户署名不证明本人亲写或已经理解，不替代三节评审说明或扩大操作授权。具体格式、工具名称和示例只维护在[贡献指南](contributing.md#提交元数据与ai署名)。
   - **元数据说明的效力边界（2026-11-18）**：贡献指南的元数据说明不具有新增、覆盖或豁免测试、授权、职责及准入要求的效力；无运行消费者的独立说明修改走文档检查，控制台混改保留规划检查。实质规则变更必须同步AGENTS、本公约或开发指南等受保护权威，并按完整候选走普通档；本次首次仍完整验证。保留现有三档、GOVERNANCE及helper判定，不加整文件白名单、区块解析或按文案自报降档。
   - **五仓机械检查（2026-11-08 RR-GIT-01）**：各仓纳管同源 `scripts/commit-policy.py`（Python3标准库）与三钩，`commit-msg`在旧重题保护的早退前检查拟提交原文，兼容既定 `-F` 路径提交的字面Markdown；`pre-push`读取Git stdin每个ref的真实旧/新OID，CI独立job读取push before/after或PR base/head，均不猜`HEAD~20`或使用合成merge HEAD。初推检查新增祖先，Core 首推按下条核对已发布边界，force push按目标旧对象检查替换窗口，删除无新增提交；浅历史/缺对象/非法载荷必须失败，CI仅可按精确OID补fetch。所有新增提交（含merge）均要求规范主题及非空正文，合并时显式提供规范消息。
   - **固定启用基线与安装作用域（RR-GIT-01）**：各仓 `scripts/commit-policy-baseline` 固定本次承接前完整SHA，自动窗口始终排除其祖先，启用水位固定；显式历史审计仍严格，不改已推历史。Go四仓`make hooks`、UI`pnpm hooks`调用同源installer，只写当前worktree的`core.hooksPath=.githooks`，保留common fallback，避免尚未承接的main丢原钩子。仅真正从仓外借用钩子且本仓无core/启用基线时WARN沿旧行为；本仓钩子缺检查文件必须失败。未承接main不被宣称已有新门禁。
   - **Core 新分支首推窗口**：仅推送到 GitHub 的 `tracerbiubiubiu/zhuzhao`、目标为 `refs/heads/*` 且目标并非 `refs/heads/main`、旧 OID 为零且新 OID 非零时，才在固定启用基线外一并排除远端已发布 `refs/heads/main` 的祖先。默认 `make commit-lint` 优先用当前分支的本地 `refs/remotes/origin/<branch>` 作为旧 OID，完全离线。未跟踪时，仅在能确认单一 Core 非 main 分支目标时查询目标 ref 和 main。远端已存在目标时仍扫描固定启用基线之后的历史。已跟踪的本地窗口可能滞后，原生钩子和 CI 各自按 Git 实际目的 ref 和旧 OID、或事件 before/after 复核。
   - **首推权威校验**：钩子依据 Git 提供的实际目的 URL、远端名、目标 ref 和旧 OID。CI 仅对带首推信号的 Core 非 main 分支声明，严格核对事件与 GitHub runner 的仓库、ref、完整 OID、创建/删除/强推字段和本仓 `origin`。任一侧声称 Core 首推且另一侧不一致、字段缺失或权威来源不可验证时阻断。合法的非 Core 首推仍扫描固定启用基线之后的历史，既有分支（含 main）更新、强推、删除、标签、新建 main 和 PR 沿原 before/after 或 base 窗口，显式 `RANGE` 保持严格。远端 URL 重写或多个 push URL 无法共同证明为本仓时，本地沿原检查窗口。
   - **Core 主线取样时点**：在窗口枚举前执行一次远端只读 ref 查询，验证返回的 main 完整 OID 及其真实 commit，打印 UTC 取样时点和固定 OID，再以该对象计算祖先。取样是一次读取，主线或目标之后仍可并发变化。默认扫描发生在拟推送前，钩子在 Git 写入远端前，CI 按自身执行时已发布的 main 取样。若同批包含 main 更新，钩子还须确认 main 取样与 Git 给出的旧 main 一致，main 更新始终按自己的旧至新窗口审计。CI 的新分支事件可能已经看到同批发布的 main，main 的 CI 事件仍按自身的 before/after 审计。确认本仓首推后，远端主线缺失、零值、类型错误或对象不可用均阻断。本地只读 ref 且不 fetch，CI 仅沿现有机制从 `origin` 取所需完整 OID。
   - **检查分层（RR-GIT-01）**：①–⑤由五仓core共用（空摘要/纯空白正文也拒绝）；主仓`make commit-lint`保留⑥Swagger与⑦披露/⑧同类扫描/⑨三节WARN。Swagger 按选中提交的模型和 handler 路径变化触发，合并以第一父为差异起点，生成器失败或产物漂移均 FAIL；通用hook/CI不对别的HEAD重生成当前工作树。主仓正常CI另以`make lint`校验生成物。拟提交文本之后仍可能被Git cleanup修改，因此pre-push/CI必须再次检查实际存库消息，不能用本地钩子替代最终窗口检查。
   - **修复正文与发现追溯（2026-11-04 增补）**：新 `fix:` / `fix(scope):` 提交正文必须按「改动摘要 → 影响面 → 验证证据」三节填写，各节有实际内容（纯文本/Markdown 标题均可）；同类扫描沿用既有条款。审计派生修复必须带 `Refs: <发现编号>`，跨仓各笔互引仓库/批次与对应报告，非审计修复不虚造发现号。验证节记录修复前基线、复现/回归/必要门禁结果与限制；**本提交完整 hash 在提交后写入复验报告**，不要求正文循环引用自身 hash。模板见 [审计指南 §9.1](review/audit-playbook.md#91-修复提交与复验记录)。`commit-lint` 规则⑨机械检查三节存在/非空/重复，**先 WARN 观察，未升为 FAIL**；现有空正文等硬门禁不变，历史提交不因新结构要求改史。结构检查不证明证据真实，缺失 Refs/证据失真仍由评审核实。
   - **示例**：
     ```
     docs(phase5): S3a 升格排期（W13–15 纳入收官）

     所有者拍「升」：条件段→排期段，响应事件驱动统一模型+phase6 前核心引擎目标。
     - 11 号：Wave 表 W13–15 新行/§2.9 批次细化/台账 S3#4
     - 03 号：头注段属性/演进路线三处翻✅
     - README/review-11 级联五处
     收口口径：一期 12–13 周不变，含二期+引擎 16–17 周。
     ```
   - **存量不追溯**（§3-5 同口径）：既有长主题行提交留痕即史，不重写历史；**本条自立约后提交起生效**。

10. **全面检查类型学（2026-10-19 立约——本会话多轮检查实践沉淀，使检查可复用可比较）**：
   - **三档分层**：① **锚点抽查**（计划断言 vs 代码 grep——分钟级，随问随查）；② **横切一致性扫描**（跨文档口径轴：命名/计数/排期/分支/变更记录宿主引用——半小时级，phase 启动批与里程碑收口各一次）；③ **深读轮**（逐镜头代码审查，镜头清单固化：并发与事务边界/错误处理一致性/输入验证与安全面/迁移完整性/分页与契约/命名/场景覆盖/边界定义/演进平滑——每轮持一镜头，多轮成全面检查）；
   - **可复用检测模式**（已沉淀两条）：变更记录错位行 =「行无宿主结构引用」检测（本文件行应含 §引用，段稿行应含本段章节锚）；级联残留 =「批次→触碰文件映射」对照（`git log --name-only` vs 各文件 changelog 行）；
   - **发现分级与处置时限**：P1 设计缺口 = 对应批次启动批前必须落档 / P2 级联残留 = 随下一文档批 / P3 登记项 = 触发驱动；发现编号标注报告来源（A-1/B-3 式）可回溯；
   - **外审截断规则（辖域分流，2026-10-19 立——双钻复盘产出）**：外审两类勿混辖——①**规划抛光轮**（对已收敛文档的再审计，10-09 收口教训辖域）：开工前声明终止条件，本轮发现全为 P2/P3 或措辞记账级即终轮、剩余只记账不深修——判定锚=发现**性质**（结构性错误 vs 措辞精度）非轮次序数；②**实施期设计核验**（随批外审）：**不适用截断**，按上行分级处置执行（P0 随批修 / P1 随段启动批 / P2·P3 记账）——2026-10-19 P0×4（timeout 三方矛盾/执行端点缺失）即实施期外审高价值实证，截断若混辖必误伤；
   - **触发时机**：phase 启动批 / 里程碑收口 / 所有者问询 / 外部依赖变化（兄弟仓发版/上游契约变更）；
   - **产出归档**：按 §12-3 入 docs/review/reports/ 时点报告；检查结论（含"未发现"）同样留痕；
   - **分级修复闭环（2026-11-04 增补）**：确认的 P0 先固化证据、登记并尽快开独立修复批，不等全面扫描结束；P1 随当前模块/批次收口后按根因与同类路径组织修复，已有启动前置时限仍须满足；P2/P3 统一记账按依赖与触发排期。设计取舍先裁定再实施。**审计窗口冻结，修复与复验另钉完整提交窗口**；有修复提交只记「待复验」，原复现、同类/边界与必要门禁复核后才关闭，发布/部署状态另列。单纯审计不改实现、不跑验收；进入已授权修复批后按正常开发门禁和显式路径提交，push 仍单独指示。原报告保留时点事实，复验另档并回链控制台/债台账，不用 commit message 或环境冒烟代替关闭证据。具体执行方式见 [审计指南 §7.1](review/audit-playbook.md#71-授权修复批与审计并行)。
   - **并行会话收尾互检**（fe720e1/c293f06 两次写冲突实证）：并行会话提交前必须回读自己写入的行仍在（grep 校验本批次锚点词），发现被覆写立即重做并最小窗口提交。
   - **历史操作前必查 HEAD 归属（2026-10-28 立——dcf005c amend 吞并实证）**：`amend`/`rebase`/`reset` 等任何改史操作前，必须核对 HEAD 是**本会话末笔**（`git log --format='%h %ad %s' -1` 对照本会话最后提交主题与时间戳）——共享工作树上并行会话随时可能在头顶落笔，HEAD 非本会话所出时 amend 会吞并他人提交对象（内容卷入己方树、双方披露错位）；非本会话所出 = 停手，改走普通新提交（不改史零风险）。改写待推送历史（重题等）只在树静窗口做（push 前链式改写即此纪律的应用形态）。
   - **提交只带本批路径+禁 `add -A`（2026-10-28 立——1418f33 索引互扫实证）**：并行会话共享同一索引，他人 staged 的文件会被己方 `git commit`（全索引快照）扫入；提交一律显式路径（`git add <files>` + `git commit`，或 `git commit -- <paths>`），提交后 `git show --stat` 回核文件集=本批清单（与 §12-9 披露一致性条款联动）。**执行工具（2026-10-30 增——所有者拍「组合一」）**：`scripts/zz-commit.sh <msgfile> <paths>...`（`--amend` 同语义）四步校验——①只 `add` 声明路径；②**暂存集 ⊆ 声明集硬校验**（不等即拒——他人 staged 内容混入即暴露；钩子不知「声明集」，此硬判定唯包装器可做，与下行机械守卫条的在途显影软信号互补）；③pathspec 提交（`--only` 语义）；④自动 `show --stat` 回核。等价裸形态 `git commit -F msg -- <paths>` 仍合规。
   - **会间交接注（2026-10-28 立——三起同类事故后成文）**：两会以上并行时，各会话**收尾**在 [runbook §7 在途台账](ops/runbook.md) 落一行（会话主题/在途文件/未推送笔数/时间），收口清行；**后继会话开工先读台账**——fe720e1 覆写/1418f33 索引互扫/dcf005c amend 吞并三起事故的共同根因都是「不知道对方在途」。
   - **机械守卫（2026-10-28立，2026-11-08 RR-GIT-01补齐）**：`.githooks/` 三钩，Go仓`make hooks`/UI`pnpm hooks`按§12-9只安装当前worktree，**新环境/新会话开工第一步**。①`pre-commit`=在途显影与>15文件宽面提示；②`commit-msg`先检查消息规则，再保留跨主题纯重题amend拦截（暂存树==HEAD树且新旧type(scope)不同即阻断；`ZCODE_ALLOW_RETITLE=1`仅豁免重题保护，不豁免消息规则）；③`pre-push`按Git提供的每ref旧/新OID检查新增窗口。CI另按事件SHA兜底，均不替代显式路径提交与`git show --stat`归属复核。
   - **并发回归测试须过变异验证（2026-10-21 立——F-B1 变异验证实证）**：`-race` 全绿 ≠ 测试能抓 bug——竞态测试不触发该交错则一行不报。并发回归测试收口前须做变异验证：临时移除修复 → 连跑 ≥8 次 → 须**稳定变红**方可信为守卫；时绿时红 = 假守卫，靠**加轮数**（而非加并发数，受集成连接池约束）堆命中率直至稳定红。实证：F-B1 单轮 3 并发漏守率 25%（6 红/2 绿）→ 串行 6 轮后 8/8 全红（详见 docs/review/reports/zhuzhao-batch-audit-2026-10-21.md §七）。

## 13. SSOT 索引

| 主题 | 权威文档 |
|---|---|
| 进程内事件面与可靠消息适用边界 | standards §14；不可丢后继：[跨仓执行合同 R01](design/cross-repo-execution-contract.md#r01-最小-durable-intent-先于自动化消费者) |
| 生态一致性：统一内容、允许差异与验证 | [生态一致性合同](design/ecosystem-consistency-contract.md) |
| 产品能力目录、统一调用及关联标识 | [能力调用合同](design/capability-invocation-contract.md) |
| 权限架构（PDP/PEP、网关、策略库、ReBAC 触发器） | design-decisions §25 |
| 软删组织委托语义 / SoD / Phase 3 重定位 / SSO | design-decisions §21 / §20 / §22–24 |
| 服务实例基线（允许差异、taskrunner 对齐清单 C 系列） | phase3/16 号 §9 |
| taskrunner 设计 / API / job_runs | taskrunner 仓库 docs/design/taskrunner.md |
| activelist 契约 / 存储模型 | activelist 仓库 docs/adr/adr-003-integration-contract.md |
| 当前阶段与后续排期 | roadmap.md → phase5/README.md、phase6/README.md（phase3/13保留历史里程碑） |
| 事件机制 / Asynq | ADR-001 / ADR-002 |
| 工单（§29 翻案后主线——模块文档回填登记 L-5；对接参考存档） | phase2/09、phase3/10、phase5/03 |
| 前端工程设计（技术栈/壳层/契约消费面/门禁） | phase4/01 号 |
| 前端协作协议（六件门禁/提交规范/评审三节/文档规范） | zhuzhao-ui 仓 AGENTS.md |
| 数据载体选型（常量/字典/域表/活动列表四分法与选项存量放行） | design-decisions §32 |
| AI/协作者流程协议（zhuzhao 仓） | AGENTS.md |
| 借鉴/参考项目出处与致谢（新借鉴随批登记纪律） | acknowledgments.md |

---

## 14. 进程内事件面公约（DomainEvent——全生态）

> **立法与范围校准**：2026-10-28确立的进程内事件机制继续保留，机制细节见[phase5/06号](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/phase5/06-s6-message-notification.md)。2026-11-13明确其仅适用于允许丢失、无需重放的进程内Hook；不能将“含跨进程一律遵本节”的旧表述解释为跨仓自动化也可at-most-once。不可丢业务后继遵[跨仓执行合同R01](design/cross-repo-execution-contract.md#r01-最小-durable-intent-先于自动化消费者)，调用入口及标识遵[能力调用合同](design/capability-invocation-contract.md)。这是设计边界调整，R01尚未实现。

1. **低一致性进程内Hook**：`HookRegistry`仍在确认业务事务**commit之后**派发。commit成功到emit/消费完成之间崩溃可能漏发或未完成；现状是**at-most-once、无可靠重放**，不承诺“业务提交后通知必达”。现有`ticket_events`审计记录也不等于outbox。
2. **订阅与通知规则分层**：代码级`HookRegistry.Subscribe(bizType, name, handler)`承载本地消费，配置级message_rules承载外发通知路由，禁止把业务编排塞进通知规则。命令是要求受权能力执行，事件是已发生事实，通知是面向人的呈现/送达；不能收到任意事件payload就执行其中的动作或脚本。
3. **优雅退出**：本地Hook的Shutdown继续走`Drain`（closed闸——Drain后拒收残发，happens-before保证；预算8s）；并发细节终修=G-30，勿回退实现。Drain不提供跨实例持久化、宕机恢复或恰好一次副作用保证。
4. **不可丢后继**：需要跨实例恢复、重放，或丢失会破坏业务闭环的消费者，在启用前进入R01可靠目录。源事实/命令intent须与源业务在**同一事务**持久化，commit后由受控派发器投递；逐消费者去重、业务`operation_id`幂等、重试/未知效果对账与终止状态共同验收。跨进程这一条件要求先判断可靠性，不能直接套用本地Hook；也不为所有提示类通知强制建立可靠队列。
5. **领域隔离**：事件订阅和显式用例/查询Port都是允许的接缝。生产方不得直接拼装消费方repository、表或私有状态机；同步必需本地变更由清楚的用例/事务所有者协调，独立后继按可靠性选择Hook或R01。不能为避免“直调”而把本需原子完成的变更改成可丢事件。
6. **新消费者随批登记与守卫**：登记领域、用途、可靠性、消费身份、幂等/错误/恢复责任及真实装配位置。本地订阅列入下表和boot期望集合；可靠消费者列入R01目录。G03计划补装配遗漏反例与boot守卫，只有实现并验证后才算机械门禁，不由本节文字证明当前已生效。
7. **可靠机制的实施前置**：旧C-20是历史可靠重放需求的来源，具体范围与排期归R01，不承诺一次转换全部emit。D10/D12/A02等不可丢消费者不得在所需源事务、receipt与恢复反例通过前启用；外部事件平台可替换投递目的地，但不能省略源事务的durable intent。

**消费方清点（2026-10-28 时点——以代码 grep 为准，新消费者随批更新）**：

| 侧 | 线 | 落点 |
|---|---|---|
| 订阅 | ticket/ops 两域 → MessageDispatcher（外发通知） | app.go 装配 |
| 订阅 | ticket/ops 两域 → InboxService（站内信） | inbox_service.go |
| 生产 | 工单生命周期（Create/Update/Assign/Close/Transition/cc；标签与内部备注不发布DomainEvent） | `internal/service/ticket/service.go` 的 `emitEvent`（审计修复分支为 `emitTicketEvent`） |
| 生产 | timeout 扫描 / cron 失败 / 动作失败 / 存储用量越限 | 各 cron/ops emit 点 |

> 2026-11-06实现核验：公开回复原来只有ticket_events审计留痕，消息中心接线缺口由独立审计修复 `92adc20` 补发ticket.commented，未合main；编辑收件人锚同批补齐。详[B06报告F11](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/review/reports/zhuzhao-ecosystem-audit-b06-flow-reminders-2026-11-06.md)。此分支状态不扩大标签/内部备注语义，也不改变C-20可靠性边界。

## 变更记录

2026-11-18：§12-9按所有者确认区分受保护署名原则与无执行效力的元数据说明；格式和示例归现有贡献指南唯一正文，纯说明保留文档/提交/语义检查，控制台保留规划检查。受保护规则与混合候选不降档，本次仍普通档验证，未改分类器或CI。

2026-11-18：§12-9补AI辅助提交署名，按实际产出/审阅角色使用自定义footer，共同作者身份须可核实；从新提交起人工记录，不追改历史、不新增自动门禁，三节评审与实际授权保持原规则。

2026-11-13单维护者质量控制：保留§11原五步及§9/§12全部测试、并发变异、门禁/证据纪律，补当前批全量测试的范围、有效红例、全绿后提交、测试/门禁变更显影及短审阅卡；不启用分档门禁或修改远端保护，不新增实现范围。

2026-11-13能力互通与一致性设计：§3-1去除“前端唯一消费/无外部API诉求”的过期前提，保留GET/POST兼容；§3-3重试判断改依错误/效果合同、保留原信封；§4限定Go服务基线并回链适用profile；§14区分现有低一致性Hook与待实施R01可靠消息；§13补统一能力调用和生态一致性合同入口。本批仅修订设计，不宣称目录、可靠投递或全站一致性已实现。

2026-11-08文档整理：§12-3按所有者选择改为五仓各自docs/、统一分类与命名；正式报告归review/reports，本地参考与过程材料保持Git/Docker忽略。原deliverables落点为历史口径，迁移映射与验证随本批收口记录。

2026-11-08：§12-9落RR-GIT-01五仓同源消息/窗口门禁、固定启用基线、worktree安装与未承接main兼容；明确既有≤50按摘要计数；新增merge无主题例外。主仓保留Swagger及WARN分层，修生成失败误绿。状态与测试见[复验报告](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/review/reports/zhuzhao-report-followup-2026-11-08.md)，不沿历史违例改史。

| 日期 | 变更 |
|---|---|
| 2026-09-04 | 建档（由 16 号 §9 基线升格扩编而来） |
| 2026-09-15 | 四仓一致性审计批：§3 补错误定义三形态（10）与码值引用纪律（11）+ taskrunner 段预留注记（9）；§4 补命名约定行 + 配置口径修正（yaml+BindEnv 为实况，${VAR} 为可选增强）；§6 补访问日志标准字段（duration_ms 统一）；§9 补测试包选择约定 |
| 2026-09-16 | 服务间验签统一批：§3.11 升格「服务端验签中间件不得各仓自研」——一律 aksk.GinMiddleware + response.AKSKFail()（统一信封+分档中文文案，caller/operator 归因键收编进 GinMiddleware，失败现场落 Verifier.Logger），aksk detail 豁免撤销；utils v0.4.0 发布 |
| 2026-09-16 | 归因口径拍板（选项 4）：§6 访问日志新增 `auth` 身份平面字段（jwt/aksk/none）与适用范围（仅多平面服务）、caller 三仓恒出（空串占位）——zhuzhao operatorOf 扩链/新增 authOf；同日 §3.11 补归因键常量纪律（ContextKey*，v0.4.1），三仓消费方完成常量化 |
| 2026-09-29 | P4-W5 前置批：§3-5 存量豁免更新——工单 PUT/DELETE 豁免消灭留痕（BK-18 已整改）+taskrunner cancel/retry 动词段豁免注记（纯内部 M2M 语义，规划拍板不返工）+activelist 三端点整改同步（标识入 body，000032） |
| 2026-09-30 | 二轮审计批：92xxx 三段码表（通知/字典/PAT）+httpStatusByCode 映射规范——新码必须三件套同步（errcode.go var + errors_test allErrCodes + errcode.md 含反引号常量列格式）；down 迁移精确逆红线重申（000033 空 down 教训）+roundtrip 快照扩 P4 四业务表 |
| 2026-10-01 | 四仓联合验证批：适用范围+§1 增 zhuzhao-ui 行（前端=契约消费方）+工单封版状态注记（基础域已交付被消费——§12-3 断言对账）；§3 补第 12 条（date-only `YYYY-MM-DD` 例外/ID 数组元素仍 string）；§4 门禁行补前端六件口径；§12-3 补时点报告存放命名（deliverables/·outputs/）；§13 SSOT 索引补前端两行 |
| 2026-10-03 | 时点报告命名升三段式 `<类型>-<范围>-<日期>`（同日多份无区分位——随 zhuzhao-ui outputs 四报告统一批同步）； |
| 2026-10-12 | 500 留痕纪律：§3 增第 13 条——未分类错误中枢落 ERROR（writeServiceError，request_id/path/err）+服务源头禁吞错（notification list 首例补修）；panic 既有 Recovery+PanicSink 口径注记。驱动=首页统计卡瞬时 500 事后无迹可查 |
| 2026-10-13 | 存量协议兼容层批：§3-11 验签条款增 `aksk/compat` 唯一登记豁免（只挂专用路由组、迁移后整包删除——02-auth §存量迁移翻案追记）；§5 utils 清单 10→11 包（aksk/compat，v0.4.2 待发）。驱动=存量 `x-auth-*` 调用方兼容口子（capabilities 对账见 compat 包注释） |
| 2026-10-13 | 借鉴出处纪律建档：§13 SSOT 索引增 acknowledgments.md 行——借鉴/参考项目集中致谢与溯源，新借鉴随批登记（借设计不借代码/无 LICENSE 禁拷码/公司内部参考不入页） |
| 2026-10-14 | JSON 契约审计批：§3 增第 14 条「JSON 序列化形态公约」（同概念同形态/无值分组单表达/bool 恒出数组不 null/零值语义数值禁 omitempty/写响应回显规范化/PATCH null 语义/出站 ID 恒 string）——三仓审计驱动（zhuzhao/activelist/taskrunner + utils Int64Slice MarshalJSON 补齐），修复随各仓同日提交，审计明细见 docs/review/reports/json-contract-audit-2026-10-14.md |
| 2026-10-14 | 审计循环机制化收口：§12-6 跨仓契约变更增「wire 形态五点必查」清单（MaxIdleConns 跨仓破坏/A5 镜像 struct/schema.d.ts 三方矛盾三例驱动）；zhuzhao ci.yml 增 swagger 新鲜度守卫（make swag 同款命令 + git diff --exit-code，swag v1.16.4 钉版）——/compat/echo 注解漏生成首例驱动 |
| 2026-10-15 | 全仓公约审计批：§3-5 补 zhuzhao tasks cancel/retry 镜像段登记；§3-6 立 activelist keyset 游标特例（百万行 offset 不可用，ui cursorPager 消费中，新端点勿援引）；§4 分层禁令判定口径成文（stdlib 类型引用不判违/handler 引 filter 结构体走架构测试白名单）；§8 建 taskrunner 基线豁免登记（schema 内嵌+状态机表）；§12-8 立 CI 红窗纪律五点（10-14 四例 CI 失败归因驱动） |
| 2026-10-15 | 清欠批：§3-5 补 activelist 数据域 `/:id/update`·`/:id/delete` URL 标识+动词段豁免登记（存量形态不追溯）——至此字面违约仅剩在册特例三类；utils BK-25 六件 main 直提清零（tag 不动随 v0.4.3 收编，详见 review/11 §8 BK-25 行） |
| 2026-10-15 | §3-6 keyset 特例注记补 git 考古时间线锚点（`bc60e26`：设计 09-03/建纲 09-07/禁令扩写 09-09/实现 09-08 四提交备查）+ 建档日期口径注（头注 09-04 与落库 09-07 并存说明）——外审回声批补留痕 |
| 2026-10-15 | §3-1 扩写（phase5 启动批所有者拍板）：方法公约补**立法理由**（仅 GET/POST 的 why——语义由路径+权限码承载/HTTP 层读写不变量/方法面变更=破坏性契约/内部平台无自描述收益）+ **第三方协议方法辖域界定**（不属辖域、不算违约、无需豁免 + 隔离/登记/禁反向援引三护栏）——首批应用例 = phase5 S5 预签名直传（05 号 §3/§4） |
| 2026-10-19 | §12-9 立「提交信息格式」公约（所有者观察驱动）：Conventional Commits 1.0 骨架×中文适配——type(scope) 枚举/**主题行中文≤40 字**（oneline 可读性——既有提交主题行动辄二三百字全塞一行不可读）/空行分正文/正文=评审说明持久化锚点/footer（BREAKING CHANGE/批次号）；存量不追溯自立约起生效 |
| 2026-10-19 | §12-7 扩**跨仓 phase 分支对齐**（四仓盘点触发——zhuzhao phase5 切分支后兄弟仓对齐问题成文）：兄弟仓默认不随主仓切同名 phase 分支（预期 ≤1–2 小批=main 直提，本款既有口径）+ 跨仓改动**互引登记强制**（zhuzhao 批次说明引兄弟仓批次号、反向亦然——防漂移）+ 多批联动可选同名分支随主仓收官合并合后即删；utils 发版=main 打 tag 零分支。盘点分档：**zhuzhao-ui=多批联动档[切同名 phase5 分支]**（S1/S2/S4/S5/S6 五段前端件）、taskrunner ≤1–2 小批[CallbackURL 清理/Inspector 均挂账触发驱动]、utils/activelist 零改动预期 |
| 2026-10-19 | §12-10 立**全面检查类型学**（多轮检查实践沉淀——锚点抽查/横切一致性扫描/深读轮三档分层 + 可复用检测模式两条[变更记录错位行检测/级联残留映射对照] + 发现分级 P1/P2/P3 处置时限 + 触发时机 + 产出归档 deliverables + **并行会话收尾互检**[写冲突两次实证]） |
| 2026-10-19 | **宿主无关变更记录行清理批**：移除 2026-10-12 两行 zhuzhao 迁移批次日志（000041/000042 组织树读权限——纯仓内迁移+casbin 叙事，与本文件条款零关系、系并行会话误追加宿主）——正文权威记录在 review/11 §4 迁移地图与 10-12 文档批次注，零信息损失。检测模式=变更记录行**无宿主结构引用**（本文件行应含 §引用）；全仓+兄弟仓（taskrunner/activelist/utils）同模式扫描仅此 2 行 |
| 2026-10-19 | §12-10 增**外审截断规则（辖域分流）**——规划抛光轮（10-09 教训辖域）开工前声明终止条件：发现全 P2/P3 或措辞记账级即终轮只记账（判定锚=发现性质非轮次）；实施期设计核验**不适用截断**走既有分级处置（P0×4 反例实证防误伤）。出处=双钻模型复盘（用户流程×Design Council 四阶段对表） |
| 2026-10-20 | §12-9 正文条款增**改动摘要编号约定**（所有者提议）：改动摘要多条用 ①②③ 编号、单条不编——逐条可引用（与批次/拍板/外审发现编号生态同构）+ 完整性可对账（缺号即暴露漏写，与 diff 逻辑块对账）；原「批量大时可列编号清单」软建议升格硬约定；存量不追溯 |
| 2026-10-20 | §12-9 增**push 决策点扫描**（`make commit-lint`，发现链第 1 道）：push 指令前必跑（默认待推送窗口），违例先本地 rebase reword 再推——本地历史可改窗口内消灭格式违例；CI 推送范围校验为第 2 道兜底。动因=格式违例屡次被后续提交覆盖后才人工发现（scripts/commit-lint.sh 随批落地） |
| 2026-10-20 | §12-9 增**push 前置三件**（push 闸门完整形态）+同日细则二条：①commit-lint 全绿 ②功能批次验收/审计状态明确——已收口/已审计/所有者明示直推+**功能批机械判定**（窗口内提交触及 internal/migrations/configs/cmd 即功能批、混合从功能面，纯 docs/scripts 豁免）③窗口核对——待推送集合=已检查集合+**报告钉窗口端点**（形如 origin/<branch>..HEAD @ \<hash\>，push 时核差集）；commit 照常批批走不冻结（本地可塑），push 才是统一检查闸门 |
| 2026-10-21 | §3-15 立「周期任务归属」公约（D18 调度分工口径成文防漂——五批审计收口批随批补录；phase5/10 号 S10 cron 行同口径注记在册） |
| 2026-10-21 | §9 增**并发回归测试纪律 + 并发测试形态**两行——F-B1/F-A1 先例驱动：每个并发竞态 bug 修复必附回归测试；`-race` 只抓测试实际触发的交错（开着≠安全）；栅栏同步+少量 N（3–5）优于大 N 排队超时；构件级确定性守卫优于概率性端到端 |
| 2026-10-21 | §12-10 增**并发回归测试须过变异验证**一条——F-B1 变异验证实证驱动：`-race` 全绿≠测试能抓 bug；临时移除修复连跑 ≥8 次须**稳定变红**方为真守卫，时绿时红=假守卫靠**加轮数**堆命中率（实证：单轮 3 并发漏守 25%→串行 6 轮 8/8 全红）。与 §9 并发回归测试纪律互补（§9 管"要有回归测试及其形态"，本条管"测试本身有效性验证"）；详见 docs/review/reports/zhuzhao-batch-audit-2026-10-21.md §七 |
| 2026-10-22 | §12-9 ⑤ commit-lint 增**窗口级 swagger 新鲜度检查**（rule 5）——触及 internal/model/handler 的窗口本地重跑 swag 后 docs 生成物须零漂移（对齐 CI lint 形态、防线由 push 后红窗**前移至 push 决策点**）；红窗三次实证 f6a9cd7/c59f30b/4fa17e1 均为「注解/模型改了、生成物没进 paths」。同批：F-B2 悬空编号落档 + AssignMenus 并发回归测试补课（变异验证 8/8 红——§12-10 公约首例应用） |
| 2026-10-23 | §12-9 增**披露一致性**子条（v3 审计实证四次同型错位后成文）：提交正文改动摘要与实际文件集必须一致——声称「XX 同步」则该文件必须在 `git show --stat` 集中；代提交归属错位须正文显式声明；动因=dc9acd7「review/11 同步」声称落空+33b42a7/b101cc6 归属错位+b743c7f 未含 errors.go。同日 §12-9 ⑤ commit-lint 增**规则 ⑤ 纯空正文检测**（f3e321d——第 3 行起非空行数=0 即违例，守住三节必附底线；实证 c5296a7/f780e8b 漏网被抓、有正文提交零误报） |
| 2026-10-26 | §4 增端口分配纪律条（端口权威=ops/port-allocation.md；先查表再取号；冲突走 env 覆盖） |
| 2026-10-28 | §12-10 增**多会话并发协议三条 + 收尾互检升格**——双会话同日对同一批 ◆ 各落相反裁定实证（N:1 vs a 案 1:1）：①**裁定唯一登记处**=phase6/05 §6 T1（其余文档只引用不另记）；②跨会话冲突一律 **⏸ 标记+指针、不自行翻案**（两边都记所有者拍板时，以时间新者待确认处理）；③**并行会话收尾互检由「应做」升格「每次收口必跑」**（§12-10 既有条目的执行强化） |
| 2026-10-28 | §12-9 ⑤ commit-lint 增**规则 ⑦ 披露一致性（WARN，文件级）**——正文声称的「NN 号」须有对应 docs/phase*/NN-*.md 变更（WARN 级不 FAIL：引用型提法会误报；dc9acd7 类「声称同步某文件但文件不在提交」可被文件级抓、e4ea567 类内容级仍需人工 grep——第四次违例后成文，双会话各修各窗） |
| 2026-10-28 | **+§14 进程内事件面公约**（gap-audit P1-7 待拍板落定——所有者拍 b：公约层 SSOT 入 standards，机制细节锚 phase5/06 号；含消费方清点表与守卫纪律）；§13 索引 +事件面行 |
| 2026-10-28 | **§12-10 增补三条**（并行会话事故第三起后立法）：历史操作前必查 HEAD 归属（dcf005c amend 吞并）/提交只带本批路径+禁 add -A（1418f33 索引互扫）/会间交接注——runbook §7 在途台账为登记处 |
| 2026-10-28 | **dcf005c 归属注记**：§3 死链修正（`../phase5/05→phase5/05` 一行）实际由 `dcf005c` 携带——该笔系并行会话 amend 误并（标题/正文为 s4 附录B 批、diff 仅为本修正；§12-10 立法第三实证），已推送不改史，按 message 追溯 standards 变更时**以本行为准** |
| 2026-10-28 | **§12-10 +机械守卫条**（所有者「源头控制」）：.githooks 双钩子（pre-commit 在途显影+宽面提示 / commit-msg 跨主题纯重题 amend 拦断）+ make hooks 安装目标；**dcf005c 归属注记**（死链修正实际携带笔，按 message 追溯以注记行为准） |
| 2026-10-29 | **§12 +修复批「同类扫描」行立法**（六条接力链复盘——修一半族制度解）；B-4 死锚重锚台账随批 |
| 2026-10-30 | **§12-10 路径提交条 +执行工具 `scripts/zz-commit.sh`**（所有者拍「组合一」——多 agent 并行提交卷入他人文件的源头控制，四兄弟仓纪律审计后立项）：四步校验（只 add 声明路径 / 暂存集 ⊆ 声明集硬校验 / pathspec `--only` 提交 / 自动 show --stat 回核）；不另造 §12-11——路径提交规则 10-28 已立，本笔只配机械执行器；与 .githooks 在途显影软信号互补（钩子不知声明集，硬判定唯包装器可做）；AGENTS.md 同批增「多会话并发协议」节指向本条 |
| 2026-10-30 | **§12-9 ② 主题行上限 40→50 字**（所有者拍板放宽——四兄弟仓纪律审计实证系统性失守：ui 30/30、taskrunner 17/20、主仓近 20 笔 66–107 字，并行会话当日 HEAD b3ebbf3 即 47 字；放宽配合「摘要只写改了什么」原则换可执行性）；`scripts/commit-lint.sh` ② 同步 40→50；zhuzhao-ui / taskrunner 等兄弟仓同窗对齐随兄弟仓修复批；存量不追溯沿用 |
| 2026-11-01 | **§12-9 ⑤ commit-lint +规则 ⑧**（fix 类正文缺「同类扫描」行 WARN——§12 同类扫描立法的首个机械校验点，先 fix 面试点、docs 批留人工纪律）**+ 规则 ⑦ 词分裂修复**（`claim_refs` 取值即剥量词，输出不再「05 号 号 号」）**+ `make commit-lint` 空目标归位**（10-30 批接线错位：脚本行误挂 `hooks:`，门禁目标此前不执行任何内容）——2ed726f |
| 2026-11-02 | **§12-10 `scripts/zz-commit.sh --amend` 修复**（b9c3762：amend 变量赋值后未传给 git commit，--amend 形态静默退化为叠加同名新提交——6bd56ad 实证；此前用过 --amend 的笔须回看是否叠加而非替换）；**兄弟仓对齐现状登记**（11-02 四仓审计）：taskrunner/activelist/utils 均无 commit-lint/.githooks/make hooks、近 20 笔主题 >50 字 12/13/9 笔；ui 无主题行规则成文——10-30 立约的「兄弟仓修复批」待开；本批先在四仓 README/AGENTS 落 §12-9 指针对齐口径 |
| 2026-11-04 | §12-9 补修复正文三节、发现 Refs 与提交后 hash 追溯（模板归审计指南）；§12-10 补分级修复、冻结审计窗口及复验/发布状态分列；commit-lint 规则⑨以 WARN 检查三节，fix 无 scope 同类扫描补齐，原硬门禁/存量不追溯不变。 |
| 2026-11-04 | 所有者指定 Codex 本地材料归 `.codex/` 并从 Git/Docker 排除；§12-3 区分长期规范/必要正式发现与一般过程文档，不再默认全量纳管日志、执行卡和快照。 |
| 2026-11-06 | B10事实校准：生产清单不再冒称标签发DomainEvent；公开回复原漏线与独立修复承接分列，at-most-once边界不变 |
| 2026-11-07 | §12-7明确本轮Phase5审计收尾：主仓/UI候选已合流实际phase5，三个Go兄弟使用Phase5用途短分支；旧heads完整archive refs/bundle后清理，分支推送与正式发布分列。按所有者新顺序，Phase5合main后才从main切Phase6，不准备main PR，取代提前切分支例外；非main修复仍遵门禁与推送三前置。 |
