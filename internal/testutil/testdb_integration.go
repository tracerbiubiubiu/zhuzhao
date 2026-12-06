//go:build integration

package testutil

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

var (
	sharedOnce sync.Once
	sharedPool *pgxpool.Pool
	sharedTerm func()
	sharedErr  error
)

// testPGImage testcontainers 用的 PG 镜像——ZHUZHAO_TEST_PG_IMAGE 可覆盖
// （仅用于显式测试矩阵；默认与部署使用同一 PG18 镜像和多架构 digest）。
func testPGImage() string {
	if v := os.Getenv("ZHUZHAO_TEST_PG_IMAGE"); v != "" {
		return v
	}
	return "postgres:18.6-trixie@sha256:e3d24f6906d0760bf4da0dae872415391ededefad23fd471c47dc53b0ddf3c42"
}

// SetupPostgresShared 全包共享一个 PG 容器（TestMain 用）。
func SetupPostgresShared() (*pgxpool.Pool, func(), error) {
	sharedOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()

		container, err := postgres.Run(ctx,
			testPGImage(),
			postgres.WithDatabase("zhuzhao_test"),
			postgres.WithUsername("zhuzhao"),
			postgres.WithPassword("zhuzhao_test"),
			testcontainers.WithWaitStrategyAndDeadline(3*time.Minute,
				wait.ForLog("database system is ready to accept connections").
					WithOccurrence(2).
					WithStartupTimeout(3*time.Minute),
				// Docker Desktop may publish the mapped port after the second ready log.
				wait.ForListeningPort("5432/tcp"),
			),
		)
		if err != nil {
			sharedErr = err
			return
		}

		connStr, err := container.ConnectionString(ctx, "sslmode=disable")
		if err != nil {
			sharedErr = err
			return
		}

		// MaxConns 显式钉 4（2026-10-26 BK11 CI 挂死批）：pgxpool 默认
		// max(4, GOMAXPROCS) 在本地多核机上池更大，事务窗口内嵌套池取
		// （Create→fileFieldKeys/keyGen）的池耗尽死锁本地永不复现、CI 4 核
		// 必现窗口——钉 4 使本地与 CI 同为最严格口径，同类回归本地即暴露。
		cfg, err := pgxpool.ParseConfig(connStr)
		if err != nil {
			sharedErr = err
			return
		}
		cfg.MaxConns = 4
		pool, err := pgxpool.NewWithConfig(ctx, cfg)
		if err != nil {
			sharedErr = err
			return
		}
		// 迁移列表与生产保持同步（D2-31：原仅 000001/000006/000008——
		// casbin_rule 列名漂移 p_type vs 生产 ptype，2a 引入真实 adapter
		// 集成测试时会爆雷）。排除 000002/000007（种子/存量数据修复，
		// 测试自建数据，避免幻影行）；后续新增迁移须同步此列表
		//（phase2/00-implementation-plan §5.3 检查单第 5 条）
		for _, name := range []string{
			"000001_init.up.sql",
			"000003_casbin_column.up.sql",
			"000004_casbin_column_ptype.up.sql",
			"000005_casbin_nullable.up.sql",
			"000006_partial_unique_indexes.up.sql",
			"000008_user_orgs_single_primary.up.sql",
			"000009_phase1_hardening.up.sql",
			// 2a Step 2：工单表（D1）+ 工单菜单种子（D2，已并入 000010_ticket）
			"000010_ticket.up.sql",
			// 2b-core Step 4：organizations.ticket_visibility（09 §5.2.1）
			"000011_ticket_visibility.up.sql",
			// 2b-org Step 5：来源列 + user_orgs.ticket_scope/expires_at + org_roles + roles.parent_id
			"000012_org_enhance.up.sql",
			// 2c Step 8：organizations.owner_user_ids + user_orgs.org_member_role
			"000013_org_delegation.up.sql",
			// 2c 收口：ticket_events 去 CASCADE（HC2 审计完整性）
			"000014_audit_events_nocascade.up.sql",
			// 2a Step 3：工单模板 + 工单关联（2a 前移）
			"000015_ticket_templates.up.sql",
			"000016_ticket_relations.up.sql",
			// IW1/BK-13：project_isolated CHECK 放开（09 §5.2.1 强隔离开关）
			"000017_ticket_visibility_check.up.sql",
			// IW3/BK-18：类型管理闭环（validate_regex 列 + 管理页菜单/menu_apis）
			"000018_ticket_type_admin.up.sql",
			// org_type 四值枚举收敛为 is_virtual 布尔（000019，层级由 path/nlevel 表达）
			"000019_org_is_virtual.up.sql",
			// B11① 判定日志表 + audit_logs/ticket_events 补 request_id（000020）
			"000020_policy_eval_request_id.up.sql",
			// E-② 任务提交日志 + 回调幂等一表两用（000021）
			"000021_job_submissions.up.sql",
			// E-④ 任务管理菜单 + 权限码（000022）
			"000022_task_admin_menus.up.sql",
			// 执行可观测：job_submissions.params 快照列（000023）
			"000023_job_submissions_params.up.sql",
			// 批次 B/E13：activelist 网关路由权限面（000024）
			"000024_activelist_menus.up.sql",
			// BK-22 发现：审计日志菜单 + menu_apis 补注册（000025）
			"000025_audit_menu.up.sql",
			// P1-1：job_submissions.claimed_at（回调幂等栅栏原子抢占，000026）
			"000026_job_submissions_claimed_at.up.sql",
			// P1-3：类型/字段/模板三表乐观锁列（000027）
			"000027_ticket_config_version.up.sql",
			// P1-2：工单关联规范化对唯一索引（000028）
			"000028_ticket_relations_normalized.up.sql",
			// R4：关联表 source 前导索引回补（000028 规范化后 OR 谓词退化顺序扫描）
			"000029_ticket_relations_source_index.up.sql",
			// W1（BK-18 整改）：类型/模板 5 端点 PUT/DELETE → POST（000030）
			"000030_ticket_types_post.up.sql",
			// W1（B 案词表重排）：页面=读/按钮=写 + role_menus 补绑（000031）
			"000031_menu_wordbook_split.up.sql",
			// P4-W5 前置：activelist 三端点标识入 body（000032）
			"000032_al_post_style.up.sql",
			// P4 穿插池：通知配置（000033）/字典（000034）/PAT（000035）/P2 ops（000036）
			"000033_notification_configs.up.sql",
			"000034_dict.up.sql",
			"000035_pat.up.sql",
			"000036_ops.up.sql",
			// system 目录嵌挂修正（000037）+ 字典项路由重挂（000038）
			"000037_system_menu_nest.up.sql",
			"000038_dict_items_route.up.sql",
			// P2-5：GET /users/:id/roles 页面读绑定（000039）
			"000039_user_roles_route.up.sql",
			// al 域数据改名（000040，并行批）+ orgs 读放开两连（000041/000042，2026-10-12）
			"000040_al_data_rename.up.sql",
			"000041_orgs_read_for_ticket_manage.up.sql",
			"000042_orgs_read_for_ticket_child_roles.up.sql",
			// al 域命名统一（000043，2026-10-13 并行批）+ 审计操作人快照列（000044）
			"000043_al_domain_rename.up.sql",
			"000044_audit_operator_snapshot.up.sql",
			// phase5 S5 对象元数据表（000045，B5-1 批5）+ 工单附件关联（000046，B5-3 批1）
			"000045_file_objects.up.sql",
			"000046_ticket_attachments.up.sql",
			// file_objects 通用归属两列（000047，B5-4 随行件——A2 取号先建占 047，B5-6 顺位 048）
			"000047_file_objects_owner.up.sql",
			// system_settings KV 表 + 设置管理页种子（000048，B5-6 配置化）
			"000048_system_settings.up.sql",
			// file_objects deleted 态部分索引（000049，S5 GC 二扫收敛扫描）
			"000049_file_objects_deleted_idx.up.sql",
			// ticket_type_fields field_meta JSONB（000051，S1 B1-3 formula 承载列）
			"000051_field_meta.up.sql",
			// B1-7 批2：impact 归位管理组的 menu_apis/casbin 绑定
			"000052_impact_rebind_admin.up.sql",
			// S6 B6-3: message_templates
			"000053_message_templates.up.sql",
			// S6 B6-6: message_log + message_rules + menu_apis
			"000054_message_log.up.sql",
			// S6 B6-6: message admin menu_apis
			"000055_message_admin_apis.up.sql",
			// S6 B6-4: notification opt-outs
			"000056_notification_optouts.up.sql",
			// S6 §5.3: human_key
			"000057_human_key.up.sql",
			// S6 B6-3 增强批: is_system
			"000058_is_system.up.sql",
			// S6 外审 F-2-4: message rebind
			"000059_message_rebind.up.sql",
			// 微批 A: message_rules version 乐观锁（审计残余③）
			"000060_message_rules_version.up.sql",
			// system_settings version 乐观锁列（000050，F-D2 并行审计挂起项收口）
			"000050_system_settings_version.up.sql",
			// v3 审计 Y-3: message_rules FK → message_templates（本清单此前漏登——
			// 无测试断言该约束故未爆，随 000062 补齐）
			"000061_message_rules_fk.up.sql",
			// S10 B10-1: ticket_cc + 种子模板/规则（cc 特例支/通知链集成依赖）
			"000062_ticket_cc.up.sql",
			// S10 B10-2: tags 通用标签表
			"000063_tags.up.sql",
			// S10 B10-4: 节点超时+催办（transition_meta/status_changed_at/
			// escalation_supervisor_id/ticket_reminders+种子+cron-status 绑定）
			"000064_ticket_timeout.up.sql",
			// S10 B10-5: 导出端点 menu_apis 绑定
			"000065_ticket_export_api.up.sql",
			// S4 B4-1: 动作清单端点 menu_apis 绑定
			"000066_jobs_actions_api.up.sql",
			// S9 B9-1: intel_cache 表 + intel:query 码
			"000067_intel_cache.up.sql",
			// S3a B3-1: 统一转换端点 menu_apis
			"000068_transition_apis.up.sql",
			// S3a B3-2: 自动分派规则表
			"000069_assignment_rules.up.sql",
			// S3a B3-2: 分派规则 CRUD 路由绑定
			"000070_assignment_rules_api.up.sql",
			// S3a 随窗件: SLA 层 0.5（due_at 激活+deadline 种子）
			"000071_sla_due_at.up.sql",
			// S6 二期 B6-7: notifications 表族+消息中心菜单/路由
			"000072_notifications_inbox.up.sql",
			// S3a B3-2 补遗: 分派规则管理页菜单行（孤岛页补路由）
			"000073_assignment_rules_menu.up.sql",
			// E2E 补齐批: phase5 三页面 role_menus 回补（admin+superadmin）
			"000074_phase5_menus_role_bind.up.sql",
			// E2E 补齐批二程: 分派规则写端点迁按钮行（L1 越权修复）
			"000075_assignment_rules_write_btn.up.sql",
			// E2E 补齐批三程: 消息中心自服务化（G-23）/ 字典·通知写端点迁按钮行（G-26）
			"000076_message_center_selfservice.up.sql",
			"000077_dict_notification_write_btn.up.sql",
			// E2E 补齐批四程: 删 message_center 幽灵行（inbox:read 退役）
			"000078_drop_message_center_menu.up.sql",
			// 通知面收口批: notify 动作默认路由种子
			"000079_action_notify_seed.up.sql",
			// 观测批（2026-10-27）: 存储用量越限告警种子（C-6——fixed+空收件人，同 cron_failed 惯例）
			"000080_storage_usage_alert_seed.up.sql",
			"000082_maintenance_task_admissions.up.sql",
			// C05：DB 安全代际 users.session_epoch/session_projection_epoch +
			// 私有 operation/intent 存储 + 存量 bootstrap 意图（000083）
			"000083_user_session_epoch.up.sql",
			"000084_ticket_definitions.up.sql",
			"000085_ticket_definition_publication.up.sql",
			"000086_ticket_legacy_definition_bindings.up.sql",
			"000087_ticket_evidence_transition.up.sql",
			"000088_ticket_instance_actions.up.sql",
			"000089_risk_registration.up.sql",
			"000090_risk_personal_dispatch.up.sql",
			"000091_riskreminder_accept_timeout.up.sql",
			"000092_risk_remediation.up.sql",
			"000095_risk_retest_handoff.up.sql",
			"000096_risk_acceptance_rework.up.sql",
			"000097_directory_mock_batches.up.sql",
			"000098_directory_mock_primary_transfer.up.sql",
			"000099_iam_strong_audit.up.sql",
			"000100_mock_directory_termination.up.sql",
			"000101_b3_execution.up.sql",
			"000102_review_notification_delivery.up.sql",
			"000103_risk_ingest_batches.up.sql",
			"000104_risk_false_positive.up.sql",
			"000105_ticket_read_policy.up.sql",
			"000106_ticket_handling.up.sql",
			"000107_risk_associations.up.sql",
			"000108_ticket_config_promotion.up.sql",
			"000109_wave_b2_hot_query_indexes.up.sql",
			// ⚠ 维护纪律（W1 教训）：新迁移必须同步本清单——清单停在旧版时
			// shared PG 集成测试（catalog 对账等）会以「路由×绑定漂移」形态全红，
			// 且报错指向 missing/dead_binding 而非清单本身，极易误判。
		} {
			if err := runMigration(ctx, pool, name); err != nil {
				sharedErr = err
				pool.Close()
				return
			}
		}

		sharedPool = pool
		sharedTerm = func() {
			pool.Close()
			_ = container.Terminate(context.Background())
		}
	})
	return sharedPool, sharedTerm, sharedErr
}

func runMigration(ctx context.Context, pool *pgxpool.Pool, name string) error {
	sql, err := os.ReadFile(migrationPath(name))
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, string(sql))
	return err
}

func migrationPath(name string) string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "migrations/" + name
	}
	return filepath.Join(filepath.Dir(file), "..", "..", "migrations", name)
}
