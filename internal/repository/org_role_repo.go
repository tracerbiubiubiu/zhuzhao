package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
)

// ===== IW3/BK-12：组织 ↔ 角色绑定（org_roles 写侧；读侧 BFS 源 2 已有） =====

// ListOrgRoles 组织已绑定的角色（join roles 取元数据）
func (r *OrgRepo) ListOrgRoles(ctx context.Context, orgID int64) ([]*model.Role, error) {
	rows, err := IAMDB(ctx, r.db).Query(ctx, `
		SELECT r.id, r.code, r.name, COALESCE(r.description, '') AS description,
			r.status, r.priority, r.parent_id, r.sort_order, r.is_system, r.tenant_id, r.version,
			r.deleted_at, r.created_at, r.updated_at
		FROM org_roles orgr
		JOIN roles r ON r.id = orgr.role_id
		WHERE orgr.org_id = $1 AND r.deleted_at IS NULL
		ORDER BY r.priority ASC, r.id ASC`, orgID)
	if err != nil {
		return nil, fmt.Errorf("list org roles: %w", err)
	}
	defer rows.Close()
	return pgx.CollectRows(rows, scanRoleCollectableRowDirect)
}

// GetRoleForOrgAssignment returns the direct role fact for service-level grant
// bounds. Disabled roles remain readable so an old binding can be removed.
func (r *OrgRepo) GetRoleForOrgAssignment(ctx context.Context, roleID int64) (*model.Role, error) {
	role, err := scanRoleRowDirect(IAMDB(ctx, r.db).QueryRow(ctx, `SELECT`+roleSelectColumns+`
		FROM roles WHERE id=$1 AND deleted_at IS NULL`, roleID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errcode.ErrRoleNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read organization grant role: %w", err)
	}
	return role, nil
}

// BindOrgRole 绑定角色到组织（幂等，ON CONFLICT DO NOTHING）。
// 守卫（内联同库校验，BK-12）：角色须存在、启用、**非系统角色**——
// 系统角色绑定组织 = 全组织成员获得管理员，绝对禁止。
//
// 2026-11-20 审计续批：绑定事务内取成员写入同款 FOR SHARE 存续锁（P2-1 两侧锁
// 协议，绑定侧）——与 Delete/DeleteVgWithOwnerCleanup 软删认领的 FOR UPDATE 互斥：
//   - 绑定先提交 → 删除方 org_roles 计数看到绑定 → ErrOrgHasOrgRoles（组织存活）；
//   - 删除先提交 → 本锁复核 deleted_at 非空 → ErrOrgNotFound（绑定不落库）。
//
// 角色校验同事务同连接同快照，杜绝「软删组织仍挂角色绑定」的脏数据。同批角色侧
// 互斥：角色校验取 FOR SHARE，与 RoleRepo.Delete 软删认领的角色 FOR UPDATE 互斥
// （删除先提交 → ErrNotFound；绑定先提交 → 删除方按 ErrRoleInUse 拒删）。
// ⚠ 严禁改用 FOR KEY SHARE：与软删 UPDATE 所持行锁档不冲突（同 lockAliveOrgForShareTx）。
func (r *OrgRepo) BindOrgRole(ctx context.Context, orgID, roleID int64) error {
	if !IAMWriteActive(ctx) {
		return r.WithIAMGuard(ctx, func(ctx context.Context) error { return r.BindOrgRole(ctx, orgID, roleID) })
	}
	tx, err := IAMDB(ctx, r.db).Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// 1. 存续锁（先认领组织存活，再校验角色、落绑定）
	if err := lockAliveOrgForShareTx(ctx, tx, orgID); err != nil {
		return err
	}

	// 2. 角色校验（与插入同事务同快照；2026-11-20 审计续批：FOR SHARE 存续锁与
	// RoleRepo.Delete 软删认领的 FOR UPDATE 互斥——绑定先提交 → 删除方 org_roles
	// 计数看到绑定拒删（角色存活）；删除先提交 → 本锁复核 deleted_at 非空 →
	// ErrNotFound（绑定不落库），杜绝「软删角色仍挂组织绑定」的死绑定源头）
	var isSystem bool
	var status int
	err = tx.QueryRow(ctx, `
		SELECT is_system, status FROM roles
		WHERE id = $1 AND deleted_at IS NULL FOR SHARE`, roleID).Scan(&isSystem, &status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return errcode.ErrNotFound
		}
		return fmt.Errorf("check role for bind: %w", err)
	}
	if isSystem {
		return errcode.New(errcode.ErrInvalidParams.Code, "系统角色不可绑定组织")
	}
	if status != 1 {
		return errcode.New(errcode.ErrInvalidParams.Code, "角色已禁用，不可绑定组织")
	}

	// 3. 落绑定（预检与写入的并发窗口内 role 被删 → 23503 → 400（非 500））
	if _, err := tx.Exec(ctx, `
		INSERT INTO org_roles (org_id, role_id) VALUES ($1, $2)
		ON CONFLICT DO NOTHING`, orgID, roleID); err != nil {
		if ec := MapForeignKeyViolation(err); ec != nil {
			return ec
		}
		return fmt.Errorf("bind org role: %w", err)
	}
	return tx.Commit(ctx)
}

// UnbindOrgRole 解绑（未绑定 → ErrNotFound）
func (r *OrgRepo) UnbindOrgRole(ctx context.Context, orgID, roleID int64) error {
	if !IAMWriteActive(ctx) {
		return r.WithIAMGuard(ctx, func(ctx context.Context) error { return r.UnbindOrgRole(ctx, orgID, roleID) })
	}
	tag, err := IAMDB(ctx, r.db).Exec(ctx,
		`DELETE FROM org_roles WHERE org_id = $1 AND role_id = $2`, orgID, roleID)
	if err != nil {
		return fmt.Errorf("unbind org role: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return errcode.ErrNotFound
	}
	return nil
}
