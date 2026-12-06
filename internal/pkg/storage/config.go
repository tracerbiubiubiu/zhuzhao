package storage

import (
	"fmt"
	"net/url"
	"strings"
	"sync/atomic"
	"time"
)

// StorageConfig storage: 配置段（05 号 A.2 出厂默认）。
// Enabled 双态对齐 compat_aksk 先例：默认 false 不装配客户端（零现栈影响），
// 启用而字段非法在 Validate fail-fast 拒启（虚标纪律——不静默兜底）。
type StorageConfig struct {
	Enabled                 bool     `mapstructure:"enabled"`
	Endpoint                string   `mapstructure:"endpoint"`
	PublicEndpoint          string   `mapstructure:"public_endpoint"` // 可选绝对HTTP(S)签名地址；空沿用Endpoint
	Region                  string   `mapstructure:"region"`
	Bucket                  string   `mapstructure:"bucket"`
	AccessKey               string   `mapstructure:"access_key"`
	SecretKey               string   `mapstructure:"secret_key"`
	UseSSL                  bool     `mapstructure:"use_ssl"`
	PresignUploadTTL        string   `mapstructure:"presign_upload_ttl"`
	MaxUploadBytes          int64    `mapstructure:"max_upload_bytes"`
	MaxAttachmentsPerTicket int      `mapstructure:"max_attachments_per_ticket"`
	MaxPresignBatch         int      `mapstructure:"max_presign_batch"`
	AllowedMIMETypes        []string `mapstructure:"allowed_mime_types"`
	BlockedMIMETypes        []string `mapstructure:"blocked_mime_types"`
	InlineMIMEPrefixes      []string `mapstructure:"inline_mime_prefixes"`
	PendingGCHours          int      `mapstructure:"pending_gc_hours"`
	OrphanGCDays            int      `mapstructure:"orphan_gc_days"`
	// FileCookieSecure 文件通道 cookie Secure 属性（A.11「生产 Secure」——
	// HTTPS 网关部署置 true；默认 false 内网 HTTP 兼容。S5 评审 P2-4）
	FileCookieSecure bool `mapstructure:"file_cookie_secure"`
	// CapacityBytes 容量基线（C-6——2026-10-27 观测批）：>0 时启用阈值判定
	// （80% warn/90% crit——WARN 每轮记录，事件仅档位跃迁 emit）；0=只暴露
	// 用量绝对值不判阈（默认——容量未定时不制造噪声）
	CapacityBytes int64 `mapstructure:"capacity_bytes"`
	// AvatarGCObserve avatar 弃置收割观察模式（G-3——nil 默认 true=只记不删，
	// 发布安全默认同 B10-4 timeoutObserve 纪律；确认无误删后显式置 false 启用回收）
	AvatarGCObserve *bool `mapstructure:"avatar_gc_observe"`
}

// AvatarObserve 默认档：未配置（nil）=观察模式开（不删）
func (c *StorageConfig) AvatarObserve() bool {
	return c.AvatarGCObserve == nil || *c.AvatarGCObserve
}

// MaxUploadBytesCeil 上传上限代码天花板（导出供 B5-6 catalog 硬底线校验）（A.2 注：KV 可覆盖至天花板，
// 天花板本身不可配——硬底线纪律）。
const MaxUploadBytesCeil = 100 << 20

// ApplyDefaults 出厂默认（缺省项补齐；显式配置优先——Load 后处理调用）。
func (c *StorageConfig) ApplyDefaults() {
	if c.Region == "" {
		c.Region = "us-east-1"
	}
	if c.PresignUploadTTL == "" {
		c.PresignUploadTTL = "15m"
	}
	if c.MaxUploadBytes <= 0 {
		c.MaxUploadBytes = 10 << 20
	}
	if c.MaxAttachmentsPerTicket <= 0 {
		c.MaxAttachmentsPerTicket = 20
	}
	if c.MaxPresignBatch <= 0 {
		c.MaxPresignBatch = 20
	}
	if len(c.AllowedMIMETypes) == 0 {
		c.AllowedMIMETypes = []string{
			"image/jpeg", "image/png", "image/webp", "image/gif",
			"application/pdf", "text/plain", "application/zip",
			"application/msword", "application/vnd.openxmlformats-officedocument.*",
		}
	}
	if len(c.BlockedMIMETypes) == 0 {
		c.BlockedMIMETypes = []string{"text/html", "image/svg+xml"}
	}
	if len(c.InlineMIMEPrefixes) == 0 {
		c.InlineMIMEPrefixes = []string{"image/"}
	}
	if c.PendingGCHours == 0 {
		c.PendingGCHours = 24
	}
	if c.OrphanGCDays <= 0 {
		c.OrphanGCDays = 7
	}
}

// Validate 启用态校验（fail-fast；disabled 直接通过）。
func (c *StorageConfig) Validate() error {
	if !c.Enabled {
		return nil
	}
	for k, v := range map[string]string{
		"endpoint":   c.Endpoint,
		"bucket":     c.Bucket,
		"access_key": c.AccessKey,
		"secret_key": c.SecretKey,
	} {
		if strings.TrimSpace(v) == "" {
			return fmt.Errorf("storage.%s 启用态必填", k)
		}
	}
	if _, err := publicEndpointURL(c.PublicEndpoint); err != nil {
		return err
	}
	ttl, err := c.TTL()
	if err != nil {
		return fmt.Errorf("storage.presign_upload_ttl 非法: %w", err)
	}
	if ttl <= 0 || ttl > time.Hour {
		return fmt.Errorf("storage.presign_upload_ttl 须在 (0, 1h]")
	}
	if c.MaxUploadBytes <= 0 || c.MaxUploadBytes > MaxUploadBytesCeil {
		return fmt.Errorf("storage.max_upload_bytes 须在 (0, %d]", MaxUploadBytesCeil)
	}
	if c.MaxAttachmentsPerTicket > 100 || c.MaxPresignBatch > 100 {
		return fmt.Errorf("storage.max_attachments_per_ticket/max_presign_batch 上限 100")
	}
	blocked := map[string]bool{}
	for _, m := range c.BlockedMIMETypes {
		blocked[m] = true
	}
	for _, m := range c.AllowedMIMETypes {
		if blocked[m] {
			return fmt.Errorf("storage mime %q 同时在白名单与黑名单", m)
		}
	}
	// Keep pending uploads beyond every valid presign TTL (up to one hour).
	if c.PendingGCHours != 0 && (c.PendingGCHours < 2 || c.PendingGCHours > 24*365) {
		return fmt.Errorf("storage.pending_gc_hours must be between 2 and 8760")
	}
	if c.OrphanGCDays < 1 {
		return fmt.Errorf("storage.orphan_gc_days 须 >= 1")
	}
	return nil
}

// PendingGCWindow also preserves the default for directly constructed configurations.
func (c *StorageConfig) PendingGCWindow() time.Duration {
	if c.PendingGCHours == 0 {
		return 24 * time.Hour
	}
	return time.Duration(c.PendingGCHours) * time.Hour
}

// TTL 解析 presign TTL。
func (c *StorageConfig) TTL() (time.Duration, error) {
	return time.ParseDuration(c.PresignUploadTTL)
}

// ConfigStore StorageConfig 的原子快照存储（分批审计 F-D3 修复 2026-10-21）：
// settings KV 的运行时覆盖（Update/boot apply）与请求侧读（presign 白名单遍历、
// 附件上限判定、GC 阈值）并发，直接 mutate 共享 struct 字段（slice 头/int 换值）
// 无同步=data race。快照整体替换：Load() 返回的 *StorageConfig 视为只读；
// 更新方 clone→改→Store。装配侧全链（wire 三服务 + app GC）共享同一实例——
// 修复前 wire 值拷贝 &storageConfig 与 app &cfg.Storage 分裂，KV 改 orphan_gc_days
// 到不了 GC（boot/运行时均不生效）。
type ConfigStore struct {
	p atomic.Pointer[StorageConfig]
}

// NewConfigStore 以初始快照建存储（nil 容忍——Load 返回零值配置）。
func NewConfigStore(initial *StorageConfig) *ConfigStore {
	s := &ConfigStore{}
	if initial != nil {
		s.p.Store(initial)
	}
	return s
}

// Load 当前快照（只读约定；未 Store 过时返回零值）。
func (s *ConfigStore) Load() *StorageConfig {
	if c := s.p.Load(); c != nil {
		return c
	}
	return &StorageConfig{}
}

// Store 整体替换快照（调用方 clone 后修改再存入，存后不得再改）。
func (s *ConfigStore) Store(c *StorageConfig) { s.p.Store(c) }

// publicEndpointURL deliberately never includes the rejected value in errors:
// an invalid URL may contain a pasted secret in userinfo/query.
func publicEndpointURL(raw string) (*url.URL, error) {
	if raw == "" {
		return nil, nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawPath != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Opaque != "" {
		return nil, fmt.Errorf("storage.public_endpoint must be an absolute HTTP(S) origin without credentials, path, query or fragment")
	}
	return u, nil
}
