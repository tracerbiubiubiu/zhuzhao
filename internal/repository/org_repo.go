package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
)

// MockDirectorySource marks facts pre-registered for the offline D06 exercise.
const MockDirectorySource = "mock-directory"

const orgSelectColumns = `
	id, code, name, COALESCE(description, '') AS description,
	parent_id, path::text AS path, is_virtual, status, is_system,
	sort_order, owner_user_ids, created_by, tenant_id, version, deleted_at, created_at, updated_at,
	ticket_visibility`

// OrgRepo 组织数据访问
type OrgRepo struct {
	db *pgxpool.Pool
}

func NewOrgRepo(db *pgxpool.Pool) *OrgRepo {
	return &OrgRepo{db: db}
}

func (r *OrgRepo) FindByID(ctx context.Context, id int64) (*model.Organization, error) {
	const q = `SELECT` + orgSelectColumns + `
		FROM organizations WHERE id = $1 AND deleted_at IS NULL`
	return r.queryOne(ctx, q, id)
}

// FindByIDForShareTx 在外部事务内以 FOR SHARE 锁组织行后读取。
// FOR SHARE 与 Move 的 FOR UPDATE（子树写锁）互斥：工单创建在事务内先取锁
// 再快照 org_path，可保证读到的 path 不早于任何并发 move 的提交（BK-11 ①），
// 杜绝「读旧 path → move 级联提交 → 写入过期 org_path」。org 不存在 → ErrOrgNotFound。
func (r *OrgRepo) FindByIDForShareTx(ctx context.Context, tx pgx.Tx, id int64) (*model.Organization, error) {
	const q = `SELECT` + orgSelectColumns + `
		FROM organizations WHERE id = $1 AND deleted_at IS NULL FOR SHARE`
	row := tx.QueryRow(ctx, q, id)
	org, err := scanOrgRow(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errcode.ErrOrgNotFound
		}
		return nil, err
	}
	return org, nil
}

func (r *OrgRepo) GetTree(ctx context.Context) ([]*model.Organization, error) {
	const q = `SELECT` + orgSelectColumns + `
		FROM organizations WHERE deleted_at IS NULL
		ORDER BY sort_order ASC, id ASC`
	return r.queryMany(ctx, q)
}

func (r *OrgRepo) CountChildren(ctx context.Context, orgID int64) (int64, error) {
	var n int64
	err := IAMDB(ctx, r.db).QueryRow(ctx, `
		SELECT COUNT(*) FROM organizations
		WHERE parent_id = $1 AND deleted_at IS NULL`, orgID).Scan(&n)
	return n, err
}

func (r *OrgRepo) Create(ctx context.Context, org *model.Organization) error {
	if !IAMWriteActive(ctx) {
		return r.WithIAMGuard(ctx, func(ctx context.Context) error { return r.Create(ctx, org) })
	}
	tenantID := org.TenantID
	if tenantID == 0 {
		tenantID = 1
	}
	status := org.Status
	if status == 0 {
		status = 1
	}
	const q = `
		INSERT INTO organizations (
			code, name, description, parent_id, path, is_virtual, status, is_system,
			sort_order, created_by, tenant_id
		) VALUES (
			$1, $2, NULLIF($3, ''), $4, $5::ltree, $6, $7, false,
			$8, $9, $10
		)
		RETURNING id, version, created_at, updated_at`
	err := IAMDB(ctx, r.db).QueryRow(ctx, q,
		org.Code, org.Name, org.Description, org.ParentID, org.Path,
		org.IsVirtual, status, org.SortOrder, org.CreatedBy, tenantID,
	).Scan(&org.ID, &org.Version, &org.CreatedAt, &org.UpdatedAt)
	if err != nil {
		if ec := mapUniqueViolation(err); ec != nil {
			return ec
		}
		return fmt.Errorf("create org: %w", err)
	}
	org.Status = status
	org.TenantID = tenantID
	return nil
}

func (r *OrgRepo) Update(ctx context.Context, org *model.Organization) error {
	if !IAMWriteActive(ctx) {
		return r.WithIAMGuard(ctx, func(ctx context.Context) error { return r.Update(ctx, org) })
	}
	const q = `
		UPDATE organizations SET
			name = $2,
			description = NULLIF($3, ''),
			status = $4,
			sort_order = $5,
			ticket_visibility = $7,
			version = version + 1,
			updated_at = NOW()
		WHERE id = $1 AND version = $6 AND deleted_at IS NULL
		RETURNING version, updated_at`
	err := IAMDB(ctx, r.db).QueryRow(ctx, q,
		org.ID, org.Name, org.Description, org.Status, org.SortOrder, org.Version, org.TicketVisibility,
	).Scan(&org.Version, &org.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return errcode.ErrConcurrentModification
		}
		return fmt.Errorf("update org: %w", err)
	}
	return nil
}

func (r *OrgRepo) Delete(ctx context.Context, id int64) error {
	if !IAMWriteActive(ctx) {
		return r.WithIAMGuard(ctx, func(ctx context.Context) error { return r.Delete(ctx, id) })
	}
	// B4-5：保护检查与软删同事务——原 check-then-act 窗口内加入的成员
	// 不会被拦截，产生「软删组织仍挂成员」的残留行
	tx, err := IAMDB(ctx, r.db).Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// P2-1 两侧锁协议（Delete 侧）：先对 org 行取 FOR UPDATE 认领，与成员写入侧的
	// FOR SHARE 守卫（lockAliveOrgForShareTx）互斥。原守卫 SQL 为纯子查询、无 FROM
	// 子句无法直接加锁（注释自称锁行实无锁），并发 AddMember 可在守卫计数与软删
	// UPDATE 之间的窗口插入成员行 → 「软删组织仍挂成员行」。独立 SELECT 认领后再做
	// 三 COUNT 守卫即可将该窗口闭合。org 不存在或已软删 → ErrOrgNotFound。
	var lockedID int64
	if err := tx.QueryRow(ctx, `
		SELECT id FROM organizations WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, id).Scan(&lockedID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return errcode.ErrOrgNotFound
		}
		return fmt.Errorf("lock org for delete: %w", err)
	}

	// 事务内检查（已持 FOR UPDATE 行锁，与成员写入的 FOR SHARE 互斥，同快照）
	var children, members, roleBindings, openTickets int64
	if err := tx.QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*) FROM organizations WHERE parent_id = $1 AND deleted_at IS NULL),
			(SELECT COUNT(*) FROM user_orgs uo
				INNER JOIN organizations o ON o.id = uo.org_id
				INNER JOIN users u ON u.id = uo.user_id
				WHERE uo.org_id = $1 AND o.deleted_at IS NULL AND u.deleted_at IS NULL),
			(SELECT COUNT(*) FROM org_roles obr
				JOIN roles r ON r.id = obr.role_id AND r.deleted_at IS NULL
				WHERE obr.org_id = $1),
			(SELECT COUNT(*) FROM tickets WHERE org_id = $1 AND status NOT IN ('closed','cancelled'))`,
		id).Scan(&children, &members, &roleBindings, &openTickets); err != nil {
		return fmt.Errorf("check org delete guards: %w", err)
	}
	if children > 0 {
		return errcode.ErrOrgHasChildren
	}
	if members > 0 {
		return errcode.ErrOrgHasMembers
	}
	// 2026-11-20 审计续批：仍有「未删角色」绑定的组织拒删——org_roles 挂软删组织
	// 即脏绑定（绑定面不随删自动清理，读侧 BFS 源 2 也不看 deleted_at）。计数只算
	// 未删角色：软删角色的死绑定见下方精确清理。计数在已认领的 FOR UPDATE 同事务内，
	// 与 BindOrgRole 的 FOR SHARE 存续锁互斥闭合竞态窗口。
	if roleBindings > 0 {
		return errcode.ErrOrgHasOrgRoles
	}
	// BK-20：禁删有未结工单的组织——防 ghost 委托（委托 SQL 挂 owner_user_ids 无
	// deleted_at 过滤，删组织后原 owner 对历史单保留读写；design-decisions §21）
	if openTickets > 0 {
		return errcode.ErrOrgHasOpenTickets
	}

	// 历史软删角色的死绑定（角色删除守卫生效前旧库残留，解绑入口不可达）同事务
	// 精确清理：严格限当前组织、且仅确实软删的角色；未删角色的绑定已被上方 50014
	// 拒删。先拒后清——拒删轮次不动任何行，清理与组织软删同事务，失败整体回滚。
	if _, err := tx.Exec(ctx, `
		DELETE FROM org_roles
		WHERE org_id = $1
		  AND role_id IN (SELECT id FROM roles WHERE deleted_at IS NOT NULL)`, id); err != nil {
		return fmt.Errorf("clean dead role bindings: %w", err)
	}

	tag, err := tx.Exec(ctx, `
		UPDATE organizations SET deleted_at = NOW(), updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL`, id)
	if err != nil {
		return fmt.Errorf("delete org: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return errcode.ErrOrgNotFound
	}
	return tx.Commit(ctx)
}

// lockAliveOrgForShareTx 成员写入前的组织存活守卫（P2-1 两侧锁协议，写入侧）。
// 对本事务内即将写入 user_orgs 的 org 行取 FOR SHARE 读锁，并复核 deleted_at IS NULL。
//
// 互斥依据：FOR SHARE ⊥ Delete/DeleteVgWithOwnerCleanup 软删认领的 FOR UPDATE。
//   - 若本守卫先取锁 → Delete 的 FOR UPDATE 阻塞至本事务提交，随后 Delete 的成员
//     COUNT 看到新增行 → ErrOrgHasMembers（软删被拒，组织保持存活）；
//   - 若 Delete 先认领并在之后提交 → 本守卫阻塞至其提交，deleted_at 已非空 →
//     pgx.ErrNoRows → ErrOrgNotFound（成员行不落库）。
//
// 从而杜绝「软删组织仍挂成员行」的残留。org 不存在或已软删 → errcode.ErrOrgNotFound。
//
// ⚠️ 严禁改用 FOR KEY SHARE：实测它与软删 UPDATE 所持的行锁档不冲突，守卫将失效。
func lockAliveOrgForShareTx(ctx context.Context, tx pgx.Tx, orgID int64) error {
	var one int
	err := tx.QueryRow(ctx, `
		SELECT 1 FROM organizations WHERE id = $1 AND deleted_at IS NULL FOR SHARE`, orgID).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return errcode.ErrOrgNotFound
	}
	if err != nil {
		return fmt.Errorf("lock org for share: %w", err)
	}
	return nil
}

// Move 移动组织子树（B3-2 事务化重构）。
// 全流程单事务：advisory lock 串行化并发移动 → 事务内重读 path + 环检测 →
// 锁旧子树 → 级联 UPDATE（带行数校验）。
// 修复前环检测/父 path 读取在事务外：并发交叉移动可破坏 ltree 树形不变量，
// 且过期 oldPath 匹配 0 行仍返回成功（静默失效）。
func (r *OrgRepo) Move(ctx context.Context, id int64, newParentID *int64) error {
	if !IAMWriteActive(ctx) {
		return r.WithIAMGuard(ctx, func(ctx context.Context) error { return r.Move(ctx, id, newParentID) })
	}
	tx, err := IAMDB(ctx, r.db).Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// 1. 全局串行化并发 move（管理端低频操作，粗粒度锁可接受；
	//    与 AcquireSuperadminGuard 同款 advisory lock 先例）
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('org:move'))`); err != nil {
		return fmt.Errorf("acquire org move lock: %w", err)
	}

	// 2. 事务内重读被移动节点（锁定后快照，消灭 TOCTOU）
	var oldPath, orgCode string
	var isSystem, movingIsVirtual bool
	err = tx.QueryRow(ctx, `
		SELECT path::text, code, is_system, is_virtual FROM organizations
		WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, id).Scan(&oldPath, &orgCode, &isSystem, &movingIsVirtual)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return errcode.ErrOrgNotFound
		}
		return fmt.Errorf("load moving org: %w", err)
	}
	if isSystem {
		return errcode.ErrOrgIsSystem
	}

	// 3. 新父处理：事务内读父行 + 环检测（ancestor 侧补 deleted_at 过滤）
	newRootPath := orgCode
	var resolvedParentID *int64
	if newParentID != nil {
		if *newParentID == id {
			return errcode.ErrOrgCannotMoveToChild
		}
		// 只取 path：id 与 *newParentID 恒等，无需 Scan 回写调用者指针——
		// 消除并发交叉移动（测试传共享变量）时的 data race（B3-2 flaky 修复）
		var parentPath string
		var parentIsVirtual bool
		err := tx.QueryRow(ctx, `
			SELECT path::text, is_virtual FROM organizations
			WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, *newParentID).Scan(&parentPath, &parentIsVirtual)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errcode.ErrOrgNotFound
			}
			return fmt.Errorf("load new parent: %w", err)
		}
		// 环检测：新父不得是被移动节点的后代（path 前缀判断）
		var isDescendant bool
		if err := tx.QueryRow(ctx, `
			SELECT $1::ltree <@ $2::ltree`, parentPath, oldPath).Scan(&isDescendant); err != nil {
			return fmt.Errorf("check descendant: %w", err)
		}
		if isDescendant {
			return errcode.ErrOrgCannotMoveToChild
		}
		// 虚拟组父级必须为实体（与 Create 同款不变量——此前仅 create 校验，move 可绕过：
		// 实测 2026-10-08 虚拟组经 move 挂入虚拟组成功）。兄弟可读语义以「同实体锚点」为前提。
		if movingIsVirtual && parentIsVirtual {
			return &errcode.Error{Code: errcode.ErrInvalidParams.Code, Message: "虚拟组必须挂载在实体组织下"}
		}
		resolvedParentID = newParentID
		newRootPath = parentPath + "." + orgCode
	}

	// 4. Identity, not a reusable path, determines the moved subtree. Include
	// true historical descendants for the existing ticket/template cascade;
	// only live organization rows themselves are rewritten below.
	var movingOrgIDs []int64
	if err := tx.QueryRow(ctx, `WITH RECURSIVE moved(id) AS (
 SELECT id FROM organizations WHERE id=$1
 UNION SELECT child.id FROM organizations child JOIN moved parent ON child.parent_id=parent.id
 ) SELECT array_agg(id ORDER BY id) FROM moved`, id).Scan(&movingOrgIDs); err != nil {
		return fmt.Errorf("read moving organization identities: %w", err)
	}
	if newParentID != nil {
		for _, childID := range movingOrgIDs {
			if childID == *newParentID {
				return errcode.ErrOrgCannotMoveToChild
			}
		}
	}
	if _, err := tx.Exec(ctx, `SELECT id FROM organizations WHERE id=ANY($1::bigint[]) AND deleted_at IS NULL ORDER BY id FOR UPDATE`, movingOrgIDs); err != nil {
		return fmt.Errorf("lock org subtree: %w", err)
	}

	// 5. 级联 UPDATE + 行数校验（0 行 = 节点被并发移动，冲突而非静默成功）
	tag, err := tx.Exec(ctx, `
		UPDATE organizations
		SET path = CASE
			WHEN nlevel(path) = nlevel(text2ltree($2)) THEN text2ltree($1)
			ELSE text2ltree($1) || subpath(path, nlevel(text2ltree($2)))
		END,
		    parent_id = CASE WHEN id = $3 THEN $4 ELSE parent_id END,
		    updated_at = NOW(),
		    version = version + 1
		WHERE id=ANY($5::bigint[]) AND path <@ text2ltree($2) AND deleted_at IS NULL`,
		newRootPath, oldPath, id, resolvedParentID, movingOrgIDs,
	)
	if err != nil {
		return fmt.Errorf("move org subtree: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return errcode.ErrConcurrentModification
	}

	// 6. P2-D1：级联更新 tickets.org_path（冗余路径同步）。
	// tickets.org_path 是工单创建时从 organizations.path 快照的冗余列，2b scope=group
	// 的 ltree 可见性过滤依赖它。组织子树移动后必须同步重映射，否则存量工单在
	// 新组织树下「静默失踪」（被 2b 的 ltree 过滤漏掉）。
	// 转换逻辑与 step 5 的 organizations 完全一致：
	//   - 恰为移动节点本身（nlevel 相等）→ 直接替换为 newRootPath
	//   - 为其后代 → newRootPath || subpath(原 oldPath 之后的部分)
	// tickets 无 deleted_at（Delete 走物理 DELETE + CASCADE），不加该谓词；
	// 0 行命中合法（子树下可能无工单），不视为并发冲突。
	if _, err := tx.Exec(ctx, `
		UPDATE tickets
		SET org_path = CASE
			WHEN nlevel(org_path) = nlevel(text2ltree($2)) THEN text2ltree($1)
			ELSE text2ltree($1) || subpath(org_path, nlevel(text2ltree($2)))
		END,
		    updated_at = NOW()
		WHERE org_id=ANY($3::bigint[]) AND org_path <@ text2ltree($2)`,
		newRootPath, oldPath, movingOrgIDs,
	); err != nil {
		return fmt.Errorf("cascade ticket org_path: %w", err)
	}

	// MC2：模板 org_path 同步级联（000015 列；当前无查询消费，
	// 防未来模板 scope 启用时静默错配——重映射逻辑与 tickets 完全一致）
	if _, err := tx.Exec(ctx, `
		UPDATE ticket_templates
		SET org_path = CASE
			WHEN nlevel(org_path) = nlevel(text2ltree($2)) THEN text2ltree($1)
			ELSE text2ltree($1) || subpath(org_path, nlevel(text2ltree($2)))
		END,
		    updated_at = NOW()
		WHERE org_id=ANY($3::bigint[]) AND org_path <@ text2ltree($2)`,
		newRootPath, oldPath, movingOrgIDs,
	); err != nil {
		return fmt.Errorf("cascade ticket_templates org_path: %w", err)
	}

	return tx.Commit(ctx)
}

func (r *OrgRepo) queryOne(ctx context.Context, q string, args ...any) (*model.Organization, error) {
	row := IAMDB(ctx, r.db).QueryRow(ctx, q, args...)
	org, err := scanOrgRow(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errcode.ErrOrgNotFound
		}
		return nil, err
	}
	return org, nil
}

func (r *OrgRepo) queryMany(ctx context.Context, q string, args ...any) ([]*model.Organization, error) {
	rows, err := IAMDB(ctx, r.db).Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return pgx.CollectRows(rows, scanOrgCollectableRow)
}

func scanOrgRow(row pgx.Row) (*model.Organization, error) {
	var o model.Organization
	err := row.Scan(
		&o.ID, &o.Code, &o.Name, &o.Description, &o.ParentID, &o.Path,
		&o.IsVirtual, &o.Status, &o.IsSystem, &o.SortOrder, &o.OwnerUserIDs, &o.CreatedBy,
		&o.TenantID, &o.Version, &o.DeletedAt, &o.CreatedAt, &o.UpdatedAt, &o.TicketVisibility,
	)
	if err != nil {
		return nil, err
	}
	return &o, nil
}

func scanOrgCollectableRow(row pgx.CollectableRow) (*model.Organization, error) {
	return scanOrgRow(row)
}

// RunInTx 供 service 层组合事务（SetOwners 双轨对齐等）
func (r *OrgRepo) RunInTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	tx, err := IAMDB(ctx, r.db).Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// DeleteVgWithOwnerCleanup 虚拟组委托删除（2c D6，CC3 原子化）：
// 同一事务内先清 owner 派生成员行（SetOwners 双轨生成，组消亡即失效、不占
// 50005 成员位），再执行与 Delete 一致的守卫（子组织/非 owner 成员 → 409/50005）
// 与软删。清行后失败则整体回滚，不会产生「无 owner 活跃虚拟组」。
func (r *OrgRepo) DeleteVgWithOwnerCleanup(ctx context.Context, id int64) error {
	if !IAMWriteActive(ctx) {
		return r.WithIAMGuard(ctx, func(ctx context.Context) error { return r.DeleteVgWithOwnerCleanup(ctx, id) })
	}
	tx, err := IAMDB(ctx, r.db).Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// P2-1 两侧锁协议（Delete 侧，同型）：先对 org 行取 FOR UPDATE 认领，与成员写入侧
	// 的 FOR SHARE 守卫互斥，闭合「守卫计数 ↔ 软删」窗口内的成员插入。org 不存在/已软删
	// → ErrOrgNotFound（调用方 service 已前置 FindByID，正常路径不会触达）。
	var lockedID int64
	if err := tx.QueryRow(ctx, `
		SELECT id FROM organizations WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, id).Scan(&lockedID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return errcode.ErrOrgNotFound
		}
		return fmt.Errorf("lock vg for delete: %w", err)
	}

	// 2026-11-20 审计续批：仍有「未删角色」绑定的虚拟组拒删（同 Delete 50014）——
	// 先拒后清：此处未动任何行，拒删即整体返回，owner 成员行必不丢（解绑后可正常
	// 删除）。计数只算未删角色，软删角色的死绑定在下方同事务精确清理（限当前组织，
	// 与普通组织 Delete 同政策）。
	var roleBindings int64
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(*) FROM org_roles obr
		JOIN roles r ON r.id = obr.role_id AND r.deleted_at IS NULL
		WHERE obr.org_id = $1`, id).Scan(&roleBindings); err != nil {
		return fmt.Errorf("check vg role bindings: %w", err)
	}
	if roleBindings > 0 {
		return errcode.ErrOrgHasOrgRoles
	}
	if _, err := tx.Exec(ctx, `
		DELETE FROM org_roles
		WHERE org_id = $1
		  AND role_id IN (SELECT id FROM roles WHERE deleted_at IS NOT NULL)`, id); err != nil {
		return fmt.Errorf("clean dead role bindings: %w", err)
	}

	if _, err := tx.Exec(ctx,
		`DELETE FROM user_orgs WHERE org_id = $1 AND org_member_role = 'owner'`, id); err != nil {
		return fmt.Errorf("clear owner memberships: %w", err)
	}

	var children, members, openTickets int64
	if err := tx.QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*) FROM organizations WHERE parent_id = $1 AND deleted_at IS NULL),
			(SELECT COUNT(*) FROM user_orgs uo
				INNER JOIN organizations o ON o.id = uo.org_id
				INNER JOIN users u ON u.id = uo.user_id
				WHERE uo.org_id = $1 AND o.deleted_at IS NULL AND u.deleted_at IS NULL),
			(SELECT COUNT(*) FROM tickets WHERE org_id = $1 AND status NOT IN ('closed','cancelled'))`,
		id).Scan(&children, &members, &openTickets); err != nil {
		return fmt.Errorf("check org delete guards: %w", err)
	}
	if children > 0 {
		return errcode.ErrOrgHasChildren
	}
	if members > 0 {
		return errcode.ErrOrgHasMembers
	}
	// BK-20：同 Delete——vg 删除清 owner 成员行以过守卫但保留 owner_user_ids，
	// 是 ghost 委托的系统性来源，未结工单守卫必须在此兜住
	if openTickets > 0 {
		return errcode.ErrOrgHasOpenTickets
	}

	if _, err := tx.Exec(ctx, `
		UPDATE organizations SET deleted_at = NOW(), updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL`, id); err != nil {
		return fmt.Errorf("delete vg: %w", err)
	}
	return tx.Commit(ctx)
}
