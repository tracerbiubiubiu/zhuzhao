# 工单配置制品晋级

Phase 6 第 17 项 D05 的首发流程从测试 Core 导出已发布工单配置，在目标 Core 只读预览，由有独立导入资格的实际登录人确认。新建和已有的目标类型在导入提交后均保持下线。有既有上线资格的人核对后单独恢复接单。一个人持有两项操作资格时可以分步操作，现场双人部署流程仍适用。

## 1. 普通制品与权限

`go build -mod=readonly -trimpath -o config-promotion ./cmd/config-promotion` 生成独立 HTTP CLI。CLI 从标准输入读取现有交互登录的 access token，通过 HTTPS 访问普通 Core，合成环境也可用字面回环 IP 的 HTTP。标准输出是 JSON。制品、计划及令牌按既有部署资料权限管理，令牌使用受控进程管道传递。

| 命令 | Core 端点 | 资格 |
| --- | --- | --- |
| `export` | `GET /api/v1/ticket-types/config-promotion/export` | 现有工单配置读取资格 |
| `plan` | `POST /api/v1/ticket-types/config-promotion/plan` | 现有工单配置读取资格 |
| `apply` | `POST /api/v1/ticket-types/config-promotion/apply` | 显式导入按钮 `ticket_config_import_btn`，权限码 `ticket:type:import` |
| `review` | `GET /api/v1/ticket-types/config-promotion/review` | 现有工单配置读取资格，含已下线正式版本 |

由获准的权限管理员用既有角色菜单分配流程绑定导入按钮。迁移 108 初始化的导入授予为空。Core 从认证请求上下文取操作者，在现势 IAM 事务里验证可用交互凭据、实际角色、Casbin 和明确菜单绑定。单独持有发布、配置编辑或通配权限时导入返回 403。配置预览使用带包请求体的 POST，登记为配置管理页面的精确只读例外。

按既有双人部署流程实际核对目标、包和计划后，有导入资格的登录人显式确认。可附非秘密变更编号供审计。现场批准及认证能力按部署流程另验。

```sh
config-promotion export --url "$SOURCE_CORE" --type service_request --template service_standard < "$SOURCE_TOKEN_FILE" > bundle.json
config-promotion plan --url "$TARGET_CORE" --bundle bundle.json < "$TARGET_READER_TOKEN_FILE" > plan.json
config-promotion apply --url "$TARGET_CORE" --bundle bundle.json --plan plan.json --operation-id promotion-001 --confirm --change-ref CHG-001 < "$TARGET_IMPORT_TOKEN_FILE" > receipt.json
config-promotion review --url "$TARGET_CORE" --type service_request --template service_standard < "$TARGET_READER_TOKEN_FILE" > review.json
```

核对 `review` 的停用状态、正式版本、配置字段与依赖后，由现有授权入口 `POST /api/v1/ticket-types/update` 显式设置 `is_active: true`。普通建单表单沿原启用检查。

## 2. 制品与范围

- 格式 1 的类型使用稳定 code，字段使用类型内 field key，模板使用显式选中的 code，字典和组织使用业务 code。模板类型须同包选中。目标解析自己的身份与版本。省略对象无删除效果，既有字段保留 key 与类型，模板保留组织和类型绑定。

单包最多 32 个实体、每种类型最多 128 个字段，规范化制品上限 2 MiB。首发接受人工流程、受支持字段和模板的 `description`、`custom_data` 默认值。包结构排除业务工单、历史、权限和身份数据、密钥、附件、字段外部取数和后置动作。保护范围包含 `incident`、`request`、`risk_remediation`，以及无法通过结构和稳定依赖校验的配置。

## 3. 计划与应用

- 导出和管理回读使用一致只读快照，读取正式版本及显式选择的模板。预览在独立只读事务中输出逐实体的新增、发布、更新或无差异、正式及草稿差异、现有正式版本，以及组织和字典的已解析引用。启用、在途或缺依赖返回冲突。目标标识、包、计划与当前实体和依赖绑定。部署标识、库内目标 UUID 或配置基线变化后重新预览。CLI 在提交前校验所读计划文件的内容和摘要，Core 按锁内事实再核对。
- 导入锁序为操作号、排序后的类型、模板、组织血缘与字典。既有类型用 `LockTicketTypeForUpdateTx` 和 `RequireNoInFlightTicketsTx` 在同一事务核对下线与在途，新增用稳定键唯一约束。全部校验、目标正式版本与成功回执同事务提交。普通发布保持启用限制，已绑定工单继续使用原定义。
- 成功回执保存实际操作者、原操作号、非秘密变更编号、目标与包及计划摘要和逐实体前后摘要。同一操作者用原号与原请求重试可取回已有结果，异参冲突。HTTP 日志保留调用元数据。独立回执不可更新、删除或截断，已有回执时迁移 108 拒绝降级。

### 部署实例标识与恢复

- 由部署负责人为每个独立部署分配一个非零的标准小写 UUID，登记在数据库备份之外的既有部署配置。正式 Compose 将 `APP_TICKET_PROMOTION_DEPLOYMENT_ID` 传给 Core。直接启动可用同一环境变量或在 Core 配置中设置 `tickets.promotion_deployment_id`。显式环境变量优先，空值同样覆盖文件值。一个部署的所有 Core 副本使用同一个值。
- 复制数据库到新部署时，在启动窗口先分配不同的部署 UUID。按原部署语义物理恢复时保留原值及恢复所得的库内目标 UUID。进程重启与监听地址或端口变化沿用原目标。Core 由这两个 UUID 计算目标摘要，预览和确认都以数据库事务中的目标 UUID 为准。部署值缺失或非法时预览与确认返回 503，常规 Core 启动、工单与独立导出可用。
- 切换窗口先暂停 D05 确认，并在原部署核清未决操作与已有成功回执。统一切换该部署的 Core 制品及部署值后重新预览。切换前生成的目标摘要及计划文件会返回 409，旧回执事实仍按原归属保留。核对原操作结果后再给新的确认分配操作号。采用新目标摘要后，目标不符在查回原号回执前返回 409，同部署恢复后可按原号原参重取新格式生成的已有回执。

## 4. 提交后补偿

提交前整包回滚，提交后通过原操作号恢复结果。
