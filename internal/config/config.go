package config

import (
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/spf13/viper"

	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/storage"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/threatintel"
)

type CORSConfig struct {
	AllowOrigins []string `mapstructure:"allow_origins"`
}

// Config 全局配置
type Config struct {
	CORS            CORSConfig            `mapstructure:"cors"`
	ReferenceAssets ReferenceAssetsConfig `mapstructure:"-"`
	Server          ServerConfig          `mapstructure:"server"`
	Database        DatabaseConfig        `mapstructure:"database"`
	Redis           RedisConfig           `mapstructure:"redis"`
	JWT             JWTConfig             `mapstructure:"jwt"`
	Casbin          CasbinConfig          `mapstructure:"casbin"`
	Log             LogConfig             `mapstructure:"log"`
	Audit           AuditConfig           `mapstructure:"audit"`

	B3                     B3Config                 `mapstructure:"b3"`
	InternalJobs           InternalJobsConfig       `mapstructure:"internal_jobs"`
	RiskIngest             RiskIngestConfig         `mapstructure:"risk_ingest"`
	RiskAssetDirectory     RiskAssetDirectoryConfig `mapstructure:"risk_asset_directory"`
	RiskRemediationEnabled bool                     `mapstructure:"risk_remediation_enabled"`
	RiskReminder           RiskReminderConfig       `mapstructure:"risk_reminder"`
	Taskrunner             TaskrunnerConfig         `mapstructure:"taskrunner"`
	Gateway                GatewayConfig            `mapstructure:"gateway"`
	RateLimit              RateLimitConfig          `mapstructure:"rate_limit"`

	// 存量协议兼容层（utils aksk/compat v0.4.2，phase1/02-auth §存量迁移翻案追记）：
	// /compat 路由组接收存量框架 x-auth-* 签名调用方。Enabled=false（默认）不挂路由
	// 不破坏存量启动；启用而密钥环为空/含空 SK 在 Validate 拒启（fail-closed）。
	// SK 经部署配置卷注入（勿入 git）；生产前须按 runbook §5.2 完成真实请求向量比对。
	CompatAKSK CompatAKSKConfig `mapstructure:"compat_aksk"`

	// P4-7 登录验证码（顶层平面键；enabled=false dev/E2E 默认——登录契约零变化）
	CaptchaEnabled bool   `mapstructure:"captcha_enabled"`
	CaptchaTTL     string `mapstructure:"captcha_ttl"`

	// phase5 S5 对象存储（05 号 A.2；enabled=false 默认零现栈影响——批4 骨架先行，
	// 消费者随 B5-1 后续批接入）
	Storage storage.StorageConfig `mapstructure:"storage"`

	// phase5 S6 UIP 渠道（06 号 §3/A.3——endpoint config 化：契约到手填值即切
	// 生产态；微批 A 修复审计 P1-3「Endpoint 无配置入口」）
	Notification NotificationConfig `mapstructure:"notification"`
	// Tickets 工单域内务配置（S10 B10-4——超时扫描骑 CronScheduler，D18 维护型口径）
	Tickets TicketsConfig `mapstructure:"tickets"`
	// Intel 威胁情报缓存代理（S9 B9-1——09 号附录 A.2/A.3）
	Intel IntelConfig `mapstructure:"intel"`
}

// NotificationConfig phase5 S6 通知渠道配置（06 号 §3）。
type NotificationConfig struct {
	UIP      UIPConfig             `mapstructure:"uip"`
	HTTPMock MessageHTTPMockConfig `mapstructure:"http_mock"`
	// VolumeWarnPerHour 小时发送量 WARN 阈值（C-16——2026-10-27 观测批；批量导入
	// 场景投递全成功零死信，死信告警抓不住「成功的骚扰」）。0=关（默认代码态；
	// configs/config.yaml 随批给 500）；超限仅 WARN 日志不走 S6 通知闭环——
	// 通知系统自身故障时其告警通道同时失效，日志面才自守
	VolumeWarnPerHour int `mapstructure:"volume_warn_per_hour"`
}

// IntelConfig 情报缓存代理配置。
type IntelConfig struct {
	Upstream threatintel.Config `mapstructure:"upstream"`
	// TTL 类型级缓存时长（如 ip: 168h / hash: 720h——7/30 天双档；缺省 7 天）
	TTL map[string]string `mapstructure:"ttl"`
	// QPS 上游自留量限流（缺省 1——保守起步保护配额；0=禁用）
	QPS float64 `mapstructure:"qps"`
	// QueryRatePerMin 平台侧查询端点限流（次/分；缺省 60）
	QueryRatePerMin int `mapstructure:"query_rate_per_min"`
}

// TicketsConfig 工单域内务（S10 B10-4 节点超时）。
type TicketsConfig struct {
	// Read separately so a malformed value only disables D05 target operations.
	PromotionDeploymentID string `mapstructure:"-"`

	// TimeoutScanEnabled 超时扫描任务开关（默认开——扫描只发事件，无 meta 配置
	// 的类型零成本跳过；关闭=不装配）
	TimeoutScanEnabled bool `mapstructure:"timeout_scan_enabled"`
	// TimeoutScanTick 扫描周期（默认 5m——10 号 A.5）
	TimeoutScanTick string `mapstructure:"timeout_scan_tick"`
	// TimeoutObserve 观察模式（默认 true=发布安全默认：存量 status_changed_at 为
	// updated_at 近似回填，首轮可能误报——观察确认后关闭才实际发送；cron-status 可见）
	TimeoutObserve bool `mapstructure:"timeout_observe"`
}

// UIPConfig 统一消息平台（UIP）adapter 配置（A.3：endpoint config 化——
// 真实契约到手只改映射层 mapToUIP 并扩鉴权头字段，配置面不动；
// 鉴权头字段待契约定形后补——勿超前引用）。
type UIPConfig struct {
	Endpoint string `mapstructure:"endpoint"` // UIP 端点（空=开发态桩；生产态空→92004 fail-fast）
}

// RateLimitConfig API 级限流（07 §2）：令牌桶 user_id/ClientIP 双键，Redis Lua。
type RateLimitConfig struct {
	Enabled bool `mapstructure:"enabled"`
	// Default 全局默认规则；enabled 时 RPS/Burst 必填，缺失由 Load fail-fast 拒启（无静默兜底）。
	Default RateLimitRule `mapstructure:"default"`
	// Routes 精确 path 覆盖（如 /api/v1/auth/login 更严）。
	Routes map[string]RateLimitRule `mapstructure:"routes"`
}

// RateLimitRule 单规则：每秒补充 RPS、桶容量 Burst。RPS 为浮点——
// P2-2–4（2026-11-20）：每分钟配额换算 rps=rate/60 在 rate<60 时为亚 1 小数
// （如 30/min→0.5），整型无法表达；存量整型 yaml 值经 mapstructure 直转 float64。
type RateLimitRule struct {
	RPS   float64 `mapstructure:"rps"`
	Burst int     `mapstructure:"burst"`
}

// GatewayConfig 网关反代（批次 B / E13）：前缀→上游注册表 + 出站签名密钥。
// Upstreams 为空 = 不挂载反代路由（默认关闭）；配置后 AK/SK 必填（Load fail-fast）。
type GatewayConfig struct {
	Upstreams []GatewayUpstreamConfig `mapstructure:"upstreams"`
	AK        string                  `mapstructure:"ak"`
	SK        string                  `mapstructure:"sk"`
}

// GatewayUpstreamConfig 单个反代上游。
type GatewayUpstreamConfig struct {
	Prefix      string `mapstructure:"prefix"`       // 网关暴露前缀（如 /al）
	Target      string `mapstructure:"target"`       // 上游基址（如 http://activelist:8080）
	StripPrefix bool   `mapstructure:"strip_prefix"` // 转发时剥离前缀
	Disabled    bool   `mapstructure:"disabled"`     // Restrict 资源开关：true = 该上游 503 停服（用户级授权由 Casbin 承担）
}

// TaskrunnerConfig zhuzhao → taskrunner API 出站 client（E-④）。
// BaseURL 未配置时任务管理端点返回服务不可用（不阻断应用启动——taskrunner 可后部署）。
type TaskrunnerConfig struct {
	BaseURL string `mapstructure:"base_url"`
	// Deprecated: callback routing is configured on TaskRunner.
	SelfBaseURL string            `mapstructure:"self_base_url"`
	AK          string            `mapstructure:"ak"` // 默认 zhuzhao
	SK          string            `mapstructure:"sk"` // env：TASKRUNNER_SK
	Timeout     time.Duration     `mapstructure:"timeout"`
	Maintenance MaintenanceConfig `mapstructure:"maintenance"`
}

// InternalJobsConfig 内网回调端点（E-②，16 号 §3）：/internal/jobs/callback（C10，action 在 body）
// 走 AK/SK 验签（utils aksk，验 taskrunner 签名，基线 §9）+ 专用网络拓扑。
// Enabled 默认 false——未配置不挂路由（不破坏存量启动；验签密钥未配置而启用则拒绝启动）。
type InternalJobsConfig struct {
	Enabled bool   `mapstructure:"enabled"`
	AK      string `mapstructure:"taskrunner_ak"` // 默认 "taskrunner"
	SK      string `mapstructure:"taskrunner_sk"` // env：INTERNAL_JOBS_SK
}

// CompatAKSKConfig 存量协议兼容层密钥环（utils aksk/compat；使用纪律见包注释与
// standards §3-11 豁免——兼容中间件只挂 /compat 专用路由组，组内实质单端点）。
// Keys 为存量调用方 AK → SK 明文映射（对端 Mongo 出带同步；部署经配置卷注入，
// 勿入 git）。路由组当前仅 /compat/echo 验证端点（runbook §5.2 判定靶），业务
// 端点随真实调用场景就位后同组并列。
type CompatAKSKConfig struct {
	Enabled bool              `mapstructure:"enabled"`
	Keys    map[string]string `mapstructure:"keys"` // AK → SK（SK 勿落明文进 git，经配置卷/env 注入）
}

// AuditConfig 审计管道（B11① 判定日志 L2，03-audit-l2 §2.3；P3 拍板 2026-09-03：
// 判定日志异步写。audit_logs 主审计仍为中间件同步写，不在此段管辖）。
type AuditConfig struct {
	IAMCollectorURL string           `mapstructure:"iam_collector_url"`
	PolicyEval      PolicyEvalConfig `mapstructure:"policy_eval"`
	Archive         ArchiveConfig    `mapstructure:"archive"`
}

// ArchiveConfig 审计归档（B11②，03-audit-l2 §4；P4 拍板 2026-09-03：本地 JSONL + 卷备份）。
type ArchiveConfig struct {
	RetentionDays     int    `mapstructure:"retention_days"`      // 默认 180（等保 ≥6 个月口径）
	BatchRows         int    `mapstructure:"batch_rows"`          // 默认 5000（单批导出后删行）
	OutDir            string `mapstructure:"out_dir"`             // JSONL 落盘目录，默认 data/archive
	FileRetentionDays int    `mapstructure:"file_retention_days"` // 归档 JSONL 文件保留天数（零值默认395；启用固定cron时负值拒绝）
	// P4 cron 收归（2026-09-29）：进程内 ticker+advisory lock——与 taskrunner 侧
	// cron job 定义部署侧二选一防双跑（默认 false 保持 taskrunner 触发形态）
	CronEnabled bool   `mapstructure:"cron_enabled"`
	CronTick    string `mapstructure:"cron_tick"` // 默认 30s
}

// PolicyEvalConfig 判定日志管道参数（零值取默认，见 audit.PolicyEvalConfig.withDefaults）。
type PolicyEvalConfig struct {
	BufferSize    int           `mapstructure:"buffer_size"`
	BatchSize     int           `mapstructure:"batch_size"`
	FlushInterval time.Duration `mapstructure:"flush_interval"`
	RedisKey      string        `mapstructure:"redis_key"`
}

type ServerConfig struct {
	Port int    `mapstructure:"port"`
	Mode string `mapstructure:"mode"` // debug / release
	// TrustedProxies 信任的反向代理网段（CIDR/IP，如 Nginx 内网段）。
	// 留空 = 不信任任何代理：ClientIP 取直连地址，X-Forwarded-For 不参与
	// 解析（安全默认，防伪造审计 IP / last_login_ip）。
	TrustedProxies []string `mapstructure:"trusted_proxies"`
}

type DatabaseConfig struct {
	Host             string        `mapstructure:"host"`
	Port             int           `mapstructure:"port"`
	User             string        `mapstructure:"user"`
	Password         string        `mapstructure:"password"`
	DBName           string        `mapstructure:"dbname"`
	MaxOpenConns     int           `mapstructure:"max_open_conns"`
	MaxIdleConns     int           `mapstructure:"max_idle_conns"` // deprecated（2026-10-14 utils v0.4.2）：pgxpool 无空闲上限旋钮，字段保留兼容存量 yaml（不再接线，空闲回收走 ConnMaxIdleTime）
	ConnMaxLifetime  time.Duration `mapstructure:"conn_max_lifetime"`
	ConnMaxIdleTime  time.Duration `mapstructure:"conn_max_idle_time"`
	ConnectTimeout   time.Duration `mapstructure:"connect_timeout"`
	SSLMode          string        `mapstructure:"sslmode"`
	StatementTimeout time.Duration `mapstructure:"statement_timeout"` // 0 表示不设置
	ApplicationName  string        `mapstructure:"application_name"`
}

func (c *DatabaseConfig) applyDefaults() {
	if c.MaxOpenConns == 0 {
		c.MaxOpenConns = 25
	}
	if c.MaxIdleConns == 0 {
		c.MaxIdleConns = 5
	}
	if c.ConnMaxLifetime == 0 {
		c.ConnMaxLifetime = time.Hour
	}
	if c.ConnMaxIdleTime == 0 {
		c.ConnMaxIdleTime = 30 * time.Minute
	}
	if c.ConnectTimeout == 0 {
		c.ConnectTimeout = 5 * time.Second
	}
	if c.SSLMode == "" {
		c.SSLMode = "disable"
	}
	if c.ApplicationName == "" {
		c.ApplicationName = "zhuzhao"
	}
}

// DSN 返回 PostgreSQL 连接字符串。
// B1-3：用 net/url 构造，UserPassword 对密码中的保留字符（@ : / ? # % 等）
// 自动转义——密码经 DB_PASSWORD 环境变量注入，字符不受控。
func (c DatabaseConfig) DSN() string {
	u := &url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(c.User, c.Password),
		Host:     fmt.Sprintf("%s:%d", c.Host, c.Port),
		Path:     c.DBName,
		RawQuery: "sslmode=" + url.QueryEscape(c.SSLMode),
	}
	return u.String()
}

type RedisConfig struct {
	Host            string        `mapstructure:"host"`
	Port            int           `mapstructure:"port"`
	DB              int           `mapstructure:"db"`
	Password        string        `mapstructure:"password"`
	PoolSize        int           `mapstructure:"pool_size"`
	MinIdleConns    int           `mapstructure:"min_idle_conns"`
	PoolTimeout     time.Duration `mapstructure:"pool_timeout"`
	DialTimeout     time.Duration `mapstructure:"dial_timeout"`
	ReadTimeout     time.Duration `mapstructure:"read_timeout"`
	WriteTimeout    time.Duration `mapstructure:"write_timeout"`
	MaxRetries      int           `mapstructure:"max_retries"`
	ConnMaxIdleTime time.Duration `mapstructure:"conn_max_idle_time"`
}

func (c *RedisConfig) applyDefaults() {
	if c.PoolSize == 0 {
		c.PoolSize = 20
	}
	if c.MinIdleConns == 0 {
		c.MinIdleConns = 5
	}
	if c.PoolTimeout == 0 {
		c.PoolTimeout = 4 * time.Second
	}
	if c.DialTimeout == 0 {
		c.DialTimeout = 5 * time.Second
	}
	if c.ReadTimeout == 0 {
		c.ReadTimeout = 3 * time.Second
	}
	if c.WriteTimeout == 0 {
		c.WriteTimeout = 3 * time.Second
	}
	if c.MaxRetries == 0 {
		c.MaxRetries = 2
	}
	if c.ConnMaxIdleTime == 0 {
		c.ConnMaxIdleTime = 5 * time.Minute
	}
}

// Addr 返回 Redis 地址
func (c RedisConfig) Addr() string {
	return fmt.Sprintf("%s:%d", c.Host, c.Port)
}

type JWTConfig struct {
	Secret     string        `mapstructure:"secret"`
	AccessTTL  time.Duration `mapstructure:"access_ttl"`
	RefreshTTL time.Duration `mapstructure:"refresh_ttl"`
}

type CasbinConfig struct {
	Model string `mapstructure:"model"`
}

type LogConfig struct {
	Level      string `mapstructure:"level"`
	Dir        string `mapstructure:"dir"`
	MaxSize    int    `mapstructure:"max_size"`
	MaxBackups int    `mapstructure:"max_backups"`
	MaxAge     int    `mapstructure:"max_age"`
}

// Load 加载配置文件
func Load(path string) (*Config, error) {
	viper.SetConfigFile(path)

	// 环境变量覆盖（敏感配置通过环境变量注入）
	viper.SetEnvPrefix("APP")
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	viper.AutomaticEnv()

	// 环境变量绑定（AutomaticEnv 对 nested key 不自动映射，需显式 BindEnv）
	viper.BindEnv("server.mode", "APP_SERVER_MODE")
	viper.BindEnv("notification.http_mock.origin", "MESSAGE_HTTP_MOCK_ORIGIN")
	viper.BindEnv("notification.http_mock.profile", "MESSAGE_HTTP_MOCK_PROFILE")
	viper.BindEnv("notification.http_mock.ak", "MESSAGE_HTTP_MOCK_AK")
	viper.BindEnv("notification.http_mock.sk", "MESSAGE_HTTP_MOCK_SK")
	viper.BindEnv("notification.http_mock.callback_ak", "MESSAGE_HTTP_MOCK_CALLBACK_AK")
	viper.BindEnv("notification.http_mock.callback_sk", "MESSAGE_HTTP_MOCK_CALLBACK_SK")
	viper.BindEnv("server.port", "APP_PORT") // 端口分配表 33334 第二实例机制(APP_PORT=33334 make dev)
	viper.BindEnv("jwt.secret", "JWT_SECRET")
	viper.BindEnv("database.password", "DB_PASSWORD")
	viper.BindEnv("redis.password", "REDIS_PASSWORD")
	viper.BindEnv("internal_jobs.taskrunner_sk", "INTERNAL_JOBS_SK")
	viper.BindEnv("b3.drain", "B3_DRAIN")
	viper.BindEnv("b3.al_command_sk", "B3_AL_COMMAND_SK")
	viper.BindEnv("b3.source_sk", "B3_SOURCE_SK")
	viper.BindEnv("risk_ingest.enabled", "RISK_INGEST_ENABLED")
	viper.BindEnv("risk_ingest.source_ref", "RISK_INGEST_SOURCE_REF")
	viper.BindEnv("risk_ingest.ak", "RISK_INGEST_AK")
	viper.BindEnv("risk_ingest.sk", "RISK_INGEST_SK")
	viper.BindEnv("risk_asset_directory.enabled", "RISK_ASSET_DIRECTORY_ENABLED")
	viper.BindEnv("risk_asset_directory.origin", "RISK_ASSET_DIRECTORY_ORIGIN")
	viper.BindEnv("risk_asset_directory.ak", "RISK_ASSET_DIRECTORY_AK")
	viper.BindEnv("risk_asset_directory.sk", "RISK_ASSET_DIRECTORY_SK")
	viper.BindEnv("risk_asset_directory.timeout", "RISK_ASSET_DIRECTORY_TIMEOUT")
	viper.BindEnv("risk_asset_directory.max_age", "RISK_ASSET_DIRECTORY_MAX_AGE")
	viper.BindEnv("risk_remediation_enabled", "RISK_REMEDIATION_ENABLED")
	viper.BindEnv("risk_reminder.scan_interval", "RISK_REMINDER_SCAN_INTERVAL")
	viper.BindEnv("taskrunner.base_url", "TASKRUNNER_BASE_URL")
	viper.BindEnv("taskrunner.sk", "TASKRUNNER_SK")
	// 回调拼接基址（消费者=taskrunner）：宿主进程态 localhost / 容器态服务名，
	// 随部署形态切换（2026-09-14 D 阶段接线）
	viper.BindEnv("taskrunner.self_base_url", "TASKRUNNER_SELF_BASE_URL")
	viper.BindEnv("gateway.ak", "GATEWAY_AK")
	viper.BindEnv("gateway.sk", "GATEWAY_SK")
	// P4-9：反代信任网段（viper 对 slice env 不自动拆分——逗号分隔经 SetDefault
	// 模板注入后由下方后处理 split；空 env 保持 config.yaml 值）
	viper.BindEnv("server.trusted_proxies", "APP_SERVER_TRUSTED_PROXIES")
	viper.BindEnv("audit.archive.cron_enabled", "APP_AUDIT_ARCHIVE_CRON_ENABLED")
	viper.BindEnv("audit.iam_collector_url", "APP_AUDIT_IAM_COLLECTOR_URL")
	viper.SetDefault("audit.iam_collector_url", "")
	viper.SetDefault("audit.archive.cron_enabled", false)
	viper.BindEnv("audit.archive.cron_tick", "APP_AUDIT_ARCHIVE_CRON_TICK")
	viper.SetDefault("audit.archive.cron_tick", "30s")
	viper.BindEnv("captcha_enabled", "APP_CAPTCHA_ENABLED")
	viper.SetDefault("captcha_enabled", false)
	viper.BindEnv("captcha_ttl", "APP_CAPTCHA_TTL")
	viper.SetDefault("captcha_ttl", "5m")
	// phase5 S5 对象存储（05 号 A.2——env 名对齐部署侧 STORAGE_*；slice 项走 config.yaml）
	viper.BindEnv("storage.enabled", "STORAGE_ENABLED")
	viper.BindEnv("storage.endpoint", "STORAGE_ENDPOINT")
	viper.BindEnv("storage.public_endpoint", "STORAGE_PUBLIC_ENDPOINT")
	viper.SetDefault("storage.public_endpoint", "")
	viper.BindEnv("storage.bucket", "STORAGE_BUCKET")
	viper.BindEnv("storage.region", "STORAGE_REGION")
	viper.BindEnv("storage.access_key", "STORAGE_ACCESS_KEY")
	viper.BindEnv("storage.secret_key", "STORAGE_SECRET_KEY")
	// A.11「生产 Secure」：文件通道 cookie Secure 属性（HTTPS 网关置 true——S5 评审 P2-4）
	viper.BindEnv("storage.file_cookie_secure", "STORAGE_FILE_COOKIE_SECURE")
	// phase5 S6 UIP 渠道（06 号 §3/A.3——endpoint config 化；契约到手填值切生产态）
	viper.BindEnv("notification.uip.endpoint", "NOTIFICATION_UIP_ENDPOINT")
	viper.SetDefault("notification.uip.endpoint", "")
	// S10 B10-4 超时扫描（observe 默认 true——E-2 拍定缓解①，dev/release 同默认）
	viper.SetDefault("tickets.timeout_scan_enabled", true)
	viper.SetDefault("tickets.timeout_scan_tick", "5m")
	viper.SetDefault("tickets.timeout_observe", true)
	// S9 B9-1 情报缓存（stub 默认 true——契约未到桩先行防虚标；TTL 7/30 天双档）
	viper.SetDefault("intel.upstream.stub", true)
	viper.SetDefault("intel.upstream.endpoint", "")
	viper.SetDefault("intel.upstream.api_key", "")
	viper.SetDefault("intel.upstream.timeout", "10s")
	viper.SetDefault("intel.ttl.ip", "168h")
	viper.SetDefault("intel.ttl.domain", "168h")
	viper.SetDefault("intel.ttl.hash", "720h")
	viper.SetDefault("intel.ttl.url", "168h")
	viper.SetDefault("intel.qps", 1.0)
	viper.SetDefault("intel.query_rate_per_min", 60)

	if err := viper.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("failed to read config: %w", err)
	}

	var cfg Config
	if err := viper.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}
	// Explicitly empty overrides the development YAML allow-list in a same-origin deployment.
	if raw, ok := os.LookupEnv("APP_CORS_ALLOW_ORIGINS"); ok {
		cfg.CORS.AllowOrigins = nil
		for _, entry := range strings.Split(raw, ",") {
			if origin := strings.TrimSpace(entry); origin != "" {
				cfg.CORS.AllowOrigins = append(cfg.CORS.AllowOrigins, origin)
			}
		}
	}
	cfg.Tickets.PromotionDeploymentID, _ = viper.Get("tickets.promotion_deployment_id").(string)
	if value, ok := os.LookupEnv("APP_TICKET_PROMOTION_DEPLOYMENT_ID"); ok {
		cfg.Tickets.PromotionDeploymentID = value
	}
	if err := loadReferenceAssets(path, &cfg.ReferenceAssets); err != nil {
		return nil, err
	}
	// slice env 后处理：BindEnv 命中时 Unmarshal 拿到整串，按逗号拆为网段列表
	if raw := viper.GetString("server.trusted_proxies"); raw != "" {
		cfg.Server.TrustedProxies = strings.Split(raw, ",")
		for i := range cfg.Server.TrustedProxies {
			cfg.Server.TrustedProxies[i] = strings.TrimSpace(cfg.Server.TrustedProxies[i])
		}
	}

	// The override replaces the entire startup grant list; an explicit empty
	// environment value revokes all grants on restart. No body actor may add IDs.
	if raw, ok := os.LookupEnv("TASK_MAINTAINER_USER_IDS"); ok {
		cfg.Taskrunner.Maintenance.setMaintainerEnvironment(raw)
	}
	cfg.Database.applyDefaults()
	cfg.Redis.applyDefaults()
	cfg.Storage.ApplyDefaults()

	if cfg.Audit.Archive.RetentionDays == 0 {
		cfg.Audit.Archive.RetentionDays = 180
	}
	if cfg.Audit.Archive.BatchRows == 0 {
		cfg.Audit.Archive.BatchRows = 5000
	}
	if cfg.Audit.Archive.OutDir == "" {
		cfg.Audit.Archive.OutDir = "data/archive"
	}
	if cfg.Audit.Archive.FileRetentionDays == 0 {
		cfg.Audit.Archive.FileRetentionDays = 395
	}

	// 网关 /al 上游 target env 覆盖（2026-11-02 双拓扑免改文件治理）：compose 服务名/
	// 宿主回环随环境注入，基线文件不再手工编辑（此前本地态曾两度泄漏入库：1d4d36c）。
	// slice 元素 viper BindEnv 不可达，走后处理；仅命中 /al 前缀，其余上游不受影响。
	if alTarget := os.Getenv("GATEWAY_AL_TARGET"); alTarget != "" {
		for i := range cfg.Gateway.Upstreams {
			if cfg.Gateway.Upstreams[i].Prefix == "/al" {
				cfg.Gateway.Upstreams[i].Target = alTarget
			}
		}
	}

	// internal_jobs AK 缺省归一化（默认值属 Load 职责；SK 强制属 Validate）
	if cfg.InternalJobs.AK == "" {
		cfg.InternalJobs.AK = "taskrunner"
	}

	// 服务端启动 fail-fast 检查（rate_limit/internal_jobs SK/gateway SK）在
	// validate.go 的 Validate——Load 保持「读 + 默认值」单一职责，CLI 类
	// 消费者（admincli reset-password）只消费连接三节，不应被迫满足
	// 服务端启动前置（dev 栈演练实证：internal_jobs SK 卡死应急通道）。

	return &cfg, nil
}
