package router

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/casbin/casbin/v3"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/tracerbiubiubiu/zhuzhao-utils/aksk"
	"github.com/tracerbiubiubiu/zhuzhao-utils/aksk/compat"
	"github.com/tracerbiubiubiu/zhuzhao-utils/jwt"
	"github.com/tracerbiubiubiu/zhuzhao-utils/response"

	"github.com/tracerbiubiubiu/zhuzhao/internal/config"
	"github.com/tracerbiubiubiu/zhuzhao/internal/gateway"
	"github.com/tracerbiubiubiu/zhuzhao/internal/handler"
	"github.com/tracerbiubiubiu/zhuzhao/internal/middleware"
	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/resource"
	"github.com/tracerbiubiubiu/zhuzhao/internal/repository"
	"github.com/tracerbiubiubiu/zhuzhao/pkg/referencequery"
)

// Deps 路由依赖
type Deps struct {
	CORSOrigins            []string
	StorageReady           func(context.Context) error
	RedisReady             func(context.Context) error
	ReferenceAssetsHandler *handler.ReferenceAssetsHandler
	AuthHandler            *handler.AuthHandler
	UserHandler            *handler.UserHandler
	RoleHandler            *handler.RoleHandler
	OrgHandler             *handler.OrgHandler
	MenuHandler            *handler.MenuHandler
	AuditHandler           *handler.AuditHandler
	TicketHandler          *handler.TicketHandler
	TicketPeopleHandler    *handler.TicketPeopleHandler
	B3Handler              *handler.B3Handler
	B3                     config.B3Config

	// phase5 S5 B5-1：登录态自服务面（avatar/*_create purpose——A.7）；
	// 禁用态（storage.enabled=false）路由仍挂载、服务层显式拒绝
	StorageHandler *handler.StorageHandler

	// B5-6 配置化设置管理（biz 组——GET=admin 读 / POST=tier 校验在 service）
	SettingsHandler *handler.SettingsHandler

	// S6 B6-3 消息模板管理
	MessageTemplateHandler *handler.MessageTemplateHandler

	// S6 B6-6 消息管理（log 查看 + rules CRUD）
	MessageAdminHandler     *handler.MessageAdminHandler
	MessageDeliveryHandler  *handler.MessageDeliveryHandler
	NotificationPrefHandler *handler.NotificationPrefHandler

	// S10 B10-3 角标聚合（登录态自服务——sections 开放 map）
	BadgeHandler *handler.BadgeHandler

	// S10 B10-4 cron 可观测面（biz 组 L1——menu_apis 绑 audit_log 行[audit:read 码]）
	SystemHandler *handler.SystemHandler

	// S9 B9-1 情报查询（biz 组 L1——intel:query 码 000067）
	IntelHandler *handler.IntelHandler

	// S6 二期 B6-7 站内消息中心（000076 起 selfService 组——自数据无 L1 码；inbox:read 随 000078 退役）
	InboxHandler *handler.InboxHandler

	JWTManager       *jwt.Manager
	Enforcer         *casbin.SyncedEnforcer
	CasbinModel      string
	RedisClient      *redis.Client
	DBPool           *pgxpool.Pool
	AccountSnapshots middleware.AccountSnapshotter
	Logger           *slog.Logger
	RoleFetcher      middleware.RoleFetcher
	AuditService     middleware.AuditLogger
	Registry         resource.Registry

	// E-②：内网回调端点（/internal/jobs/callback，AK/SK 验签 + 专用网络拓扑；C10：action_id 在 body）。
	// Enabled=false（默认）不挂路由；SK 缺失已在 config.Load 拒绝启动（fail-closed）。
	JobsHandler  *handler.JobsHandler
	InternalJobs config.InternalJobsConfig

	// 存量协议兼容层（/compat 路由组，utils aksk/compat 验签；翻案决策见
	// phase1/02-auth §存量迁移翻案追记）。Enabled=false（默认）不挂路由；
	// 密钥环空/含空 SK 已在 config.Validate 拒启（fail-closed）。
	CompatAKSK config.CompatAKSKConfig

	// E-④：任务管理代理端点（biz 组，三层校验后出站 taskrunner）
	TaskrunnerHandler *handler.TaskrunnerHandler

	// P4-2 通知通道：管理 API（biz 组）+ 内网死信告警入口（internal 组）
	NotificationHandler *handler.NotificationHandler

	// P4-3 字典管理面（业务枚举运行时化——不碰权限策略面）
	DictHandler *handler.DictHandler

	// P4-6 PAT 自服务面（SelfService）+ JWT 中间件 zpat_ 分支消费的查验口
	PatHandler *handler.PatHandler
	PatLookup  middleware.PATGetter

	// P4-8 P2 小件：panic 聚合/路由对账/指标
	OpsHandler *handler.OpsHandler
	PanicSink  middleware.PanicSink

	// Phase 6 B2 第 6 项（D08/D09）风险登记与核实（risk_list 页面 GET + 四写按钮——000089）
	RiskHandler         *handler.RiskHandler
	RiskDispatchHandler *handler.RiskDispatchHandler
	RiskWorkflowHandler *handler.RiskWorkflowHandler
	RiskIngest          config.RiskIngestConfig

	// 批次 B/E13：网关反代注册表（前缀→上游 + AK/SK 出站签名）。
	// nil（未配置 gateway.upstreams）= 不挂载，网关化默认关闭。
	Gateway *gateway.Registry

	//（W0b wire 转正：前缀列表改经 Gateway.Prefixes 派生——见 GatewayPrefixList）

	// API 限流（07 §2）：nil = 不启用
	RateLimit *config.RateLimitConfig

	// TrustedProxies 信任的反代网段（B1-4）；空切片 = 不信任任何代理
	TrustedProxies []string
}

// GatewayPrefixList 反代上游前缀派生（原独立 GatewayPrefixes 字段与
// TrustedProxies 同为 []string 冲突 wire 注入，W0b 改由 Registry.Prefixes 派生）。
func (d Deps) GatewayPrefixList() []string {
	if d.Gateway == nil {
		return nil
	}
	return d.Gateway.Prefixes
}

// RateLimitOrDisabled 限流未配置时返回零值配置（中间件内直通）。
func (d Deps) RateLimitOrDisabled() config.RateLimitConfig {
	if d.RateLimit != nil {
		return *d.RateLimit
	}
	return config.RateLimitConfig{}
}

// New 创建 Gin 引擎并注册路由
func New(deps Deps) *gin.Engine {
	r := gin.New()
	var casbinAuth gin.HandlerFunc
	if deps.CasbinModel != "" {
		casbinAuth = middleware.CasbinAuthWithDefinition(deps.Enforcer, deps.RoleFetcher, deps.Logger, deps.CasbinModel)
	} else {
		casbinAuth = middleware.CasbinAuth(deps.Enforcer, deps.RoleFetcher, deps.Logger)
	}

	// B1-4：ClientIP 信任链——不配置则不信任任何代理（X-Forwarded-For 不参与
	// 解析），防伪造审计 IP / last_login_ip；Nginx 前置时按内网网段配置
	if err := r.SetTrustedProxies(deps.TrustedProxies); err != nil {
		// 网段格式非法属部署配置错误：fail-fast 比带病运行更安全
		panic(fmt.Sprintf("invalid trusted_proxies config: %v", err))
	}

	// 全局中间件
	r.Use(middleware.Recovery(deps.Logger, deps.PanicSink))
	r.Use(middleware.MetricsMiddleware()) // P4-8 指标埋点（全局链——AccessLogger 同位）
	r.Use(middleware.RequestID())
	r.Use(middleware.AccessLogger(deps.Logger))
	r.Use(middleware.CORS(deps.CORSOrigins...))
	r.Use(middleware.SecurityHeaders())
	r.Use(func(c *gin.Context) {
		limit := int64(1 << 20)
		if c.Request.Method == http.MethodPost {
			switch c.FullPath() {
			case model.TicketPromotionPath + "/plan", model.TicketPromotionPath + "/apply":
				limit = model.TicketPromotionMaxBody
			}
		}
		middleware.BodyLimit(limit)(c)
	})

	// 健康检查
	// P4-8 指标端点（根级非 /api/v1——catalog 天然豁免；内网暴露面）
	r.GET("/metrics", middleware.RenderMetrics)
	if deps.MessageDeliveryHandler != nil && deps.MessageDeliveryHandler.CallbackEnabled() {
		r.POST("/internal/messages/receipts", deps.MessageDeliveryHandler.ProviderReceipt)
	}
	r.GET("/health/live", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	redisReady := deps.RedisReady
	if redisReady == nil {
		redisReady = func(ctx context.Context) error { return deps.RedisClient.Ping(ctx).Err() }
	}
	r.GET("/health/ready", readiness(deps.DBPool.Ping, redisReady, deps.StorageReady))

	// API v1
	// E-② 内网回调组：不走用户 JWT/Casbin——AK/SK 验签（utils aksk，验 taskrunner
	// 调用方签名；基线 §9 双防线之密码学层）+ 部署侧专用 network 拓扑。默认关闭。
	// onFail 用 response.AKSKFail()（2026-09-16 服务间验签统一批：信封+分档中文文案，
	// 替代 aksk 零依赖默认形态；验签通过后 caller/operator 归因键由中间件写入）。
	if deps.InternalJobs.Enabled {
		verifier := &aksk.Verifier{Keys: map[string][]byte{
			deps.InternalJobs.AK: []byte(deps.InternalJobs.SK),
		}}
		internalGroup := r.Group(config.InternalJobsPrefix, aksk.GinMiddleware(verifier, response.AKSKFail()))
		internalGroup.POST("/jobs/callback", deps.JobsHandler.Callback)
		if deps.B3Handler != nil {
			internalGroup.POST(config.B3TaskStatusRoute, deps.B3Handler.Status)
		}
		// P4-2 死信告警入口（E-⑥ 终败通知形态——taskrunner 投递，AK/SK 验签同组）
		internalGroup.POST("/notify/dead-letter", deps.NotificationHandler.DeadLetter)
	}

	if deps.B3Handler != nil {
		verifier := &aksk.Verifier{Keys: map[string][]byte{deps.B3.SourceAK: []byte(deps.B3.SourceSK)}}
		r.POST(config.B3SourcePushPath, aksk.GinMiddleware(verifier, response.AKSKFail()), deps.B3Handler.Push)
	}

	// 存量协议兼容层（2026-10-14 预接线，翻案决策见 phase1/02-auth §存量迁移
	// 翻案追记）：Enabled=false（默认）不挂载；装配逻辑独立为 mountCompatGroup
	//（可测——开关/验签/归因的装配层断言见 compat_mount_test.go）。
	mountCompatGroup(r, deps.CompatAKSK)
	mountRiskFeed(r, deps.RiskIngest, deps.RiskHandler.ReportFromSource)
	if deps.ReferenceAssetsHandler != nil {
		r.POST(referencequery.AdmissionPath, deps.ReferenceAssetsHandler.Admit)
		r.GET(config.ReferenceAssetsPage, handler.ReferenceAssetsPage)
		r.GET(config.ReferenceAssetsPage+"/app.js", handler.ReferenceAssetsPageScript)
		r.GET(config.ReferenceAssetsPage+"/app.css", handler.ReferenceAssetsPageStyles)
	}
	accountSnapshots := deps.AccountSnapshots
	if accountSnapshots == nil {
		accountSnapshots = accountSnapshotSource{lookup: repository.NewAccountSecurityLookup(deps.DBPool)}
	}
	jwtOpts := []middleware.JWTOption{middleware.WithAccountSecurity(accountSnapshots)}

	v1 := r.Group("/api/v1")
	{
		// 认证模块（无需鉴权）：匿名暴露面同样受限流保护（default 20rps/IP；
		// 可按路由模式配更严阈值——如 /api/v1/auth/login，与 LoginLocker 互补：
		// 前者限请求速率、后者限失败次数）
		auth := v1.Group("/auth")
		auth.Use(middleware.RateLimit(deps.RedisClient, deps.RateLimitOrDisabled()))
		{
			// P4-7 登录验证码（enabled=false 仅返回开关态——前端显隐插槽）
			auth.GET("/captcha", deps.AuthHandler.Captcha)
			auth.POST("/login", deps.AuthHandler.Login)
			auth.POST("/refresh", deps.AuthHandler.Refresh)
		}

		// 以下路由需要 JWT 认证 + Casbin 鉴权 + 审计日志
		authed := v1.Group("")
		authed.Use(
			middleware.JWT(deps.JWTManager, deps.RedisClient, deps.PatLookup, jwtOpts...),
			middleware.RateLimit(deps.RedisClient, deps.RateLimitOrDisabled()),
			middleware.AuditLog(deps.AuditService, deps.GatewayPrefixList()...),
		)
		if deps.ReferenceAssetsHandler != nil {
			// This exact route uses the separately registered profile's current
			// role grant. It is never registered as a self-service route.
			authed.GET("/extensions/reference-assets", deps.ReferenceAssetsHandler.Query)
		}
		{
			// 自服务路由（Casbin 白名单：任何已认证有角色用户可访问）
			// 注意：SelfService 必须先于 CasbinAuth 注册（router_test.go 行为测试守护此顺序）
			selfService := authed.Group("")
			selfService.Use(middleware.SelfService(), casbinAuth)
			{
				// F3: original write-action and concrete resource checks live in PeopleService.
				selfService.GET("/tickets/people", deps.TicketPeopleHandler.Search)
				// 认证模块（需鉴权）
				selfService.POST("/auth/logout", deps.AuthHandler.Logout)
				selfService.POST("/auth/password/update", deps.AuthHandler.UpdatePassword)
				// C05：按原操作号受权核查账号安全操作结果（丢响应后按 K 查——
				// 绑定原操作者或目标管理权；catalogExempt 登记）
				selfService.GET("/operations/receipt", deps.UserHandler.IAMReceipt)
				selfService.GET("/users/status/result", deps.UserHandler.OperationResult)
				// B5-4 richtext 渲染 SSOT（05 号 §6）：登录态自服务——无票据访问面、
				// 纯消毒渲染（A.7 存储自服务面同款形态）
				selfService.POST("/tickets/richtext/render", deps.TicketHandler.RenderRichtext)
				// S10 B10-1 抄送（10 号附录 A.2）：工单操作不走静态权限码——L2/L3 在
				// service 层动态判定（自抄送/自摘/列表=read 面；抄他人/摘他人=update 面）
				selfService.POST("/tickets/cc", deps.TicketHandler.AddCC)
				selfService.POST("/tickets/cc/remove", deps.TicketHandler.RemoveCC)
				selfService.GET("/tickets/:id/cc", deps.TicketHandler.ListCC)
				// S10 B10-2 标签（拍板点 6 默认共享无权限模型——挂/自摘/列表=read 面；
				// 摘他人挂的=update 面；可见性随工单 L2）
				selfService.POST("/tickets/tags", deps.TicketHandler.AddTags)
				selfService.POST("/tickets/tags/remove", deps.TicketHandler.RemoveTag)
				selfService.GET("/tickets/:id/tags", deps.TicketHandler.ListTags)
				// S10 B10-3 角标聚合（登录态——A.4 sections 开放 map，phase6 零改协议并入）
				selfService.GET("/badges", deps.BadgeHandler.List)
				// S6 二期 B6-7 站内消息中心（G-23 实施 000076：严格自数据——服务端限 recipient=self、
				// 非本人 404，与 /badges 同性质；铃铛对全员渲染，路由由 ui 常量路由兜底，不再走菜单 L1）
				selfService.GET("/notifications/inbox", deps.InboxHandler.Inbox)
				selfService.GET("/notifications/delivery", deps.MessageDeliveryHandler.Receipt)
				selfService.POST("/notifications/read", deps.InboxHandler.MarkRead)
				selfService.POST("/notifications/read-all", deps.InboxHandler.MarkAllRead)

				// 当前用户信息
				userSelf := selfService.Group("/user")
				{
					userSelf.GET("/profile", deps.UserHandler.GetProfile)
					userSelf.POST("/profile/update", deps.UserHandler.UpdateProfile)
					// P4-3 字典消费面（审计修复 2026-09-30：受众=全员业务表单选项——
					// SelfService 免 Casbin；管理面 CRUD 仍在 biz 组 L1）
					userSelf.GET("/dicts/:code/items", deps.DictHandler.EnabledItems)

					// P4-6 PAT 自服务（本人凭据——catalogExempt 登记）
					userSelf.GET("/pats", deps.PatHandler.List)
					userSelf.POST("/pats", deps.PatHandler.Create)
					userSelf.POST("/pats/delete", deps.PatHandler.Revoke)
					userSelf.GET("/menus", deps.UserHandler.GetMenus)
					userSelf.GET("/permissions", deps.UserHandler.GetPermissions)
					// 「我的组织」自服务数据源（P4-W3：非 admin 委托者可达——users/:id/orgs 挂 biz 组不可用）
					userSelf.GET("/orgs", deps.OrgHandler.GetMyOrgs)
				}
			}

			// phase5 S5 文件代理（A.4 #5）：JWT+限流独立链——不挂通用审计中间件
			//（A.4 #5 收窄：avatar 免审计、ticket 态 handler 级行随 B5-3、304 不落行）；
			// A.11 cookie 旁路凭证随 B5-2-2 演进本组认证（header 优先→cookie 回退）
			files := v1.Group("/files")
			files.Use(
				// A.11 双凭证：header 优先→file_session cookie 桥接（B5-2-2 形态 B）
				middleware.FileAuth(middleware.JWT(deps.JWTManager, deps.RedisClient, deps.PatLookup, jwtOpts...)),
				middleware.RateLimit(deps.RedisClient, deps.RateLimitOrDisabled()),
			)
			{
				files.GET("/*key", deps.StorageHandler.ProxyDownload)
			}

			// S10 B10-5 工单导出（10 号 A.6）：流式响应挂 v1 级独立链（免通用审计的
			// body/响应捕获——二进制 xlsx 摘要无值且可能非 UTF-8；导出自审计在 handler
			// 手动落行[谁/筛选/行数]）；L1 = CasbinAuth + menu_apis 绑 ticket_list（000065）
			ticketExport := v1.Group("")
			ticketExport.Use(
				middleware.JWT(deps.JWTManager, deps.RedisClient, deps.PatLookup, jwtOpts...),
				middleware.RateLimit(deps.RedisClient, deps.RateLimitOrDisabled()),
				casbinAuth,
			)
			{
				ticketExport.GET("/tickets/export", deps.TicketHandler.Export)
			}

			// phase5 S5 对象存储自服务面（05 号 A.7——S5 评审 P0-1 修复 2026-10-20）：
			// 五端点=登录态+handler 层 L2 编排（ticket 态 purpose 走 TicketAuthorizer），
			// 挂 SelfService 标记组（PAT/orgDelegated 同款形态）——原挂 biz 组无标记，
			// catalogExempt 仅是启动对账豁免不产生运行时跳过，普通角色被 Casbin 全拦。
			// authed 级 JWT+限流+审计链保留（删附件审计经通用审计中间件落行）。
			storageSelf := authed.Group("")
			storageSelf.Use(middleware.SelfService(), casbinAuth)
			{
				storageSelf.POST("/storage/presign/upload", deps.StorageHandler.PresignUpload)
				// B5-2-3：头像回写（A.4 #7 契约行——B5-2 新增）
				storageSelf.POST("/storage/avatar/bind", deps.StorageHandler.BindAvatar)
				// A.4 #2 confirm（ticket 态落绑；L2 在 handler 编排层判定）
				storageSelf.POST("/tickets/attachments/confirm", deps.StorageHandler.Confirm)
				// B5-3 批3：附件列表（L2 read）/删除（L2 update）——与 confirm 同款
				storageSelf.GET("/tickets/:id/attachments", deps.StorageHandler.ListAttachments)
				storageSelf.POST("/tickets/attachments/delete", deps.StorageHandler.DeleteAttachment)
			}

			// 2c 委托路由（04 §3.1「org:update 或 effective owner/admin」语义）：
			// L1 仅要求认证（SelfService 标记跳过 Casbin enforce——owner/admin 不是
			// Casbin 角色，纯菜单 L1 会把无全局菜单的委托者挡在 L3 之前）；
			// 全局权（org 管理权限码）与组内委托矩阵统一在 OrgService L3 判定。
			// 注意：必须挂 authed 级且标记先于 CasbinAuth（与上 selfService 同模式），
			// 挂 biz 子组时组级 Casbin 先于子组标记执行
			orgDelegated := authed.Group("/orgs")
			orgDelegated.Use(middleware.SelfService(), casbinAuth)
			{
				orgDelegated.POST("/delete", deps.OrgHandler.Delete)
				orgDelegated.POST("/members", deps.OrgHandler.AddMember)
				// P4-W3「我的组织」名册（02 §2-W3 阻塞件）：L3 判定在 OrgService.ListMembersRoster
				orgDelegated.GET("/members/list", deps.OrgHandler.ListMembersRoster)
				orgDelegated.POST("/members/role", deps.OrgHandler.SetMemberRole)
				orgDelegated.POST("/members/scope", deps.OrgHandler.SetMemberScope)
				orgDelegated.GET("/roles/list", deps.OrgHandler.ListOrgRoles)
				orgDelegated.POST("/roles/bind", deps.OrgHandler.BindOrgRole)
				orgDelegated.POST("/roles/delete", deps.OrgHandler.UnbindOrgRole)
				orgDelegated.POST("/owners", deps.OrgHandler.SetOwners)
				orgDelegated.POST("/members/delete", deps.OrgHandler.RemoveMember)
			}

			// 业务路由（需 Casbin 策略）
			biz := authed.Group("")
			biz.Use(casbinAuth)
			mountIAMRoutes(biz, deps)
			mountOpsRoutes(biz, deps)
			mountTicketRoutes(biz, selfService, deps)
			mountRiskRoutes(biz, deps)

			// 网关反代（批次 B/E13）：上游路由对账属跨仓边界（BK-22 v1，见 catalog.go）
		}
	}

	// 网关反代（批次 B/E13）——根级挂载：前端路径 = /al/api/v1/...（与 menu_apis
	// 种子/activelist 上游路径口径一致；authed 内挂载产生 /api/v1/al/api/v1 双重前缀
	// 错位——BK-22 启动对账发现并修正）。全链 = JWT → 限流 → 审计(跳网关 body) →
	// CasbinAuth(menu_apis) → 身份断言 → AK/SK 出站签名透传（§25.1）。
	// 未配置上游不挂载（gateway 默认关闭）。
	if deps.Gateway != nil {
		deps.Gateway.Mount(r,
			middleware.JWT(deps.JWTManager, deps.RedisClient, deps.PatLookup, jwtOpts...),
			middleware.RateLimit(deps.RedisClient, deps.RateLimitOrDisabled()),
			middleware.AuditLog(deps.AuditService, deps.GatewayPrefixList()...),
			casbinAuth,
		)
	}

	return r
}

// mountCompatGroup 装配存量协议兼容层（/compat 路由组，2026-10-14 预接线，
// 翻案决策见 phase1/02-auth §存量迁移翻案追记）。Enabled=false（默认）不挂载
// 任何路由；启用则挂 compat.GinMiddleware 验签 + /compat/echo 判定靶（runbook
// §5.2 上线前向量比对）。装配独立成函数以便开关/验签/归因链路的装配层测试
// （compat_mount_test.go）；真实调用场景就位后业务端点同组并列（组内实质
// 单端点口径，standards §3.11 豁免）。
func mountCompatGroup(r *gin.Engine, cfg config.CompatAKSKConfig) {
	if !cfg.Enabled {
		return
	}
	keys := make(map[string][]byte, len(cfg.Keys))
	for ak, sk := range cfg.Keys {
		keys[ak] = []byte(sk)
	}
	compatGroup := r.Group("/compat", compat.GinMiddleware(&compat.Verifier{Keys: keys}, nil))
	compatGroup.POST("/echo", (&handler.CompatHandler{}).Echo)
}

// accountSnapshotSource C05 装配桥：repo 安全快照 → middleware 最小账号事实
// （middleware 不引 repository，router 双侧可见做结构适配）。
type accountSnapshotSource struct {
	lookup *repository.AccountSecurityLookup
}

func (a accountSnapshotSource) AccountSnapshot(ctx context.Context, userID int64) (middleware.AccountSnapshot, error) {
	snap, err := a.lookup.AccountSecuritySnapshot(ctx, userID)
	if err != nil {
		return middleware.AccountSnapshot{}, err
	}
	return middleware.AccountSnapshot{Status: snap.Status, Deleted: snap.Deleted, SessionEpoch: snap.SessionEpoch, ProjectionEpoch: snap.ProjectionEpoch}, nil
}

func readiness(db, redis, storage func(context.Context) error) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		for _, probe := range []struct {
			name string
			ping func(context.Context) error
		}{{"db", db}, {"redis", redis}, {"storage", storage}} {
			if probe.ping != nil && probe.ping(ctx) != nil {
				c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unhealthy", "component": probe.name})
				return
			}
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	}
}
