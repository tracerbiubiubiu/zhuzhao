package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
)

func (r *OrgRepo) GetUserOrgs(ctx context.Context, userID int64) ([]*model.UserOrg, error) {
	rows, err := IAMDB(ctx, r.db).Query(ctx, `
		SELECT uo.user_id, uo.org_id, uo.is_primary, uo.joined_at
		FROM user_orgs uo
		INNER JOIN organizations o ON o.id = uo.org_id
		WHERE uo.user_id = $1 AND o.deleted_at IS NULL
		ORDER BY uo.is_primary DESC, uo.org_id ASC`, userID)
	if err != nil {
		return nil, fmt.Errorf("get user orgs: %w", err)
	}
	defer rows.Close()
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (*model.UserOrg, error) {
		var uo model.UserOrg
		if err := row.Scan(&uo.UserID, &uo.OrgID, &uo.IsPrimary, &uo.JoinedAt); err != nil {
			return nil, err
		}
		return &uo, nil
	})
}

func (r *OrgRepo) IsMember(ctx context.Context, orgID, userID int64) (bool, error) {
	var exists bool
	err := IAMDB(ctx, r.db).QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM user_orgs uo
			INNER JOIN organizations o ON o.id = uo.org_id
			WHERE uo.org_id = $1 AND uo.user_id = $2 AND (`+OrgSourceActiveSQL("o")+`)
			  AND (uo.expires_at IS NULL OR uo.expires_at > NOW())
		)`, orgID, userID).Scan(&exists)
	return exists, err
}

// IsInOrgBranch W0b（P0-5 归属校验的分支语义）：actor 是否与目标 org 同处
// 一条 ltree 分支——任一成员 org 是目标的祖先或后代（含自身）。
// 「只能在本部门树内建单」：D1 成员可向父 P 或子孙建，无关部门仍拒。
func (r *OrgRepo) IsInOrgBranch(ctx context.Context, orgID, userID int64) (bool, error) {
	var ok bool
	err := IAMDB(ctx, r.db).QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM user_orgs m
			JOIN organizations mo ON mo.id = m.org_id AND mo.deleted_at IS NULL
			CROSS JOIN organizations t
			WHERE m.user_id = $1 AND t.id = $2 AND (`+OrgSourceActiveSQL("t")+`) AND (`+OrgSourceActiveSQL("mo")+`)
			  AND (m.expires_at IS NULL OR m.expires_at > NOW())
			  AND (mo.path <@ t.path OR t.path <@ mo.path)
		)`, userID, orgID).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("is in org branch: %w", err)
	}
	return ok, nil
}

// AddMember 添加组织成员（幂等）
func (r *OrgRepo) AddMember(ctx context.Context, orgID, userID int64, isPrimary bool) error {
	if !IAMWriteActive(ctx) {
		return r.WithIAMGuard(ctx, func(ctx context.Context) error { return r.AddMember(ctx, orgID, userID, isPrimary) })
	}
	tx, err := IAMDB(ctx, r.db).Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if isPrimary {
		if err := guardMockDirectoryAppointment(ctx, tx, userID, orgID, true); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE user_orgs SET is_primary = false WHERE user_id = $1`, userID); err != nil {
			return err
		}
	}

	// P2-1 写入侧：插入成员行前对 org 取 FOR SHARE 并复核存活（与 Delete 的 FOR UPDATE 互斥）
	if err := lockAliveOrgForShareTx(ctx, tx, orgID); err != nil {
		return err
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO user_orgs (user_id, org_id, is_primary)
		VALUES ($1, $2, $3)
		ON CONFLICT (user_id, org_id) DO UPDATE
			-- B3-1：仅 primary=true 时提升；false 不回写（幂等不降级）。
			-- 修复前重复添加未传 is_primary（零值 false）会静默清除已有 primary
			SET is_primary = true
			WHERE EXCLUDED.is_primary`, userID, orgID, isPrimary)
	if err != nil {
		// D2-15：并发双 primary 触发 000008 部分唯一索引 → 409 业务码
		//（B3-3 只接了 SetUserOrgsTx，此处同型遗漏 → 500）
		if ec := mapUniqueViolation(err); ec != nil {
			return ec
		}
		return fmt.Errorf("add member: %w", err)
	}
	return tx.Commit(ctx)
}

// AddMemberWithRole 添加组织成员并指定组内级别（2c，04 §3.4）。
// 幂等语义与 AddMember 一致（B3-1 primary）；role 由 service 层完成防提权校验。
func (r *OrgRepo) AddMemberWithRole(ctx context.Context, orgID, userID int64, isPrimary bool, role, ticketScope string) error {
	if !IAMWriteActive(ctx) {
		return r.WithIAMGuard(ctx, func(ctx context.Context) error {
			return r.AddMemberWithRole(ctx, orgID, userID, isPrimary, role, ticketScope)
		})
	}
	if role == "" {
		role = "member"
	}
	reqScope := ticketScope
	if ticketScope == "" {
		ticketScope = "assigned" // DB 默认（000012），显式化以便 ON CONFLICT 分支判断
	}
	tx, err := IAMDB(ctx, r.db).Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if isPrimary {
		if err := guardMockDirectoryAppointment(ctx, tx, userID, orgID, true); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE user_orgs SET is_primary = false WHERE user_id = $1`, userID); err != nil {
			return err
		}
	}

	// BK-14：ticket_scope 仅在显式传入时覆盖（重复添加不重置已配置范围）
	onConflict := "is_primary = user_orgs.is_primary OR EXCLUDED.is_primary"
	if reqScope != "" {
		onConflict += ", ticket_scope = EXCLUDED.ticket_scope"
	}
	// P2-1 写入侧：插入成员行前对 org 取 FOR SHARE 并复核存活（与 Delete 的 FOR UPDATE 互斥）
	if err := lockAliveOrgForShareTx(ctx, tx, orgID); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO user_orgs (user_id, org_id, is_primary, org_member_role, ticket_scope)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (user_id, org_id) DO UPDATE
			SET `+onConflict,
		userID, orgID, isPrimary, role, ticketScope)
	if err != nil {
		if ec := mapUniqueViolation(err); ec != nil {
			return ec
		}
		return fmt.Errorf("add member with role: %w", err)
	}
	return tx.Commit(ctx)
}

// RemoveMember 移除组织成员（2c 双轨：若目标在 owner_user_ids 中则同步移除——
// 否则残留 effective owner 权限，被移除者仍可 SetOwners/SetMemberRole/删组）
func (r *OrgRepo) RemoveMember(ctx context.Context, orgID, userID int64) error {
	if !IAMWriteActive(ctx) {
		return r.WithIAMGuard(ctx, func(ctx context.Context) error { return r.RemoveMember(ctx, orgID, userID) })
	}
	tx, err := IAMDB(ctx, r.db).Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	if err := guardMockDirectoryAppointment(ctx, tx, userID, orgID, false); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `
		DELETE FROM user_orgs WHERE org_id = $1 AND user_id = $2`, orgID, userID)
	if err != nil {
		return fmt.Errorf("remove member: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return errcode.ErrNotOrgMember
	}
	// 双轨对齐：从 owner_user_ids 移除（04 §2.2；与 SetOwners 的 owner 同步互逆）
	if _, err := tx.Exec(ctx,
		`UPDATE organizations SET owner_user_ids = array_remove(owner_user_ids, $2), updated_at = NOW() WHERE id = $1`,
		orgID, userID); err != nil {
		return fmt.Errorf("sync owner_user_ids on remove: %w", err)
	}
	return tx.Commit(ctx)
}

// Local add cannot replace the directory primary. Local removal cannot
// delete the directory-owned row. Explicit local role/scope metadata remains
// subject to the existing authorization paths.
func guardMockDirectoryAppointment(ctx context.Context, tx pgx.Tx, userID, orgID int64, settingPrimary bool) error {
	var managed bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(
		SELECT 1 FROM user_orgs WHERE user_id=$1 AND source=$3
		AND (org_id=$2 OR ($4 AND is_primary))
	)`, userID, orgID, MockDirectorySource, settingPrimary).Scan(&managed); err != nil {
		return fmt.Errorf("read mock directory appointment ownership: %w", err)
	}
	if managed {
		return errcode.New(errcode.ErrForbidden.Code, "模拟目录受管的主部门关系不能由本地修改")
	}
	return nil
}

// SetUserOrgs 全量覆盖用户组织
func (r *OrgRepo) SetUserOrgs(ctx context.Context, userID int64, orgIDs []int64, primaryOrgID *int64) error {
	if !IAMWriteActive(ctx) {
		return r.WithIAMGuard(ctx, func(ctx context.Context) error { return r.SetUserOrgs(ctx, userID, orgIDs, primaryOrgID) })
	}
	tx, err := IAMDB(ctx, r.db).Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if err := r.SetUserOrgsTx(ctx, tx, userID, orgIDs, primaryOrgID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// SetUserOrgsTx 在外部事务内全量覆盖用户组织
func (r *OrgRepo) SetUserOrgsTx(ctx context.Context, tx pgx.Tx, userID int64, orgIDs []int64, primaryOrgID *int64) error {
	if err := AcquireIAMTransactionGuard(ctx, tx); err != nil {
		return err
	}
	seen := make(map[int64]bool, len(orgIDs))
	requested := make([]int64, 0, len(orgIDs))
	for _, id := range orgIDs {
		if !seen[id] {
			seen[id] = true
			requested = append(requested, id)
		}
	}
	if primaryOrgID != nil && !seen[*primaryOrgID] {
		return errcode.ErrInvalidParams
	}
	// Read all source facts before changing anything. This is not the future C
	// common authorization barrier; retained appointments are never reconstructed.
	rows, err := tx.Query(ctx, `SELECT m.org_id,m.source,m.is_primary,o.id IS NULL OR o.deleted_at IS NOT NULL
  FROM user_orgs m LEFT JOIN organizations o ON o.id=m.org_id WHERE m.user_id=$1`, userID)
	if err != nil {
		return fmt.Errorf("read membership source facts: %w", err)
	}
	type fact struct {
		id                   int64
		source               string
		primary, unavailable bool
	}
	facts, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (fact, error) {
		var f fact
		err := row.Scan(&f.id, &f.source, &f.primary, &f.unavailable)
		return f, err
	})
	if err != nil {
		return fmt.Errorf("collect membership source facts: %w", err)
	}
	for _, f := range facts {
		if f.unavailable {
			return errcode.ErrOrgNotFound
		}
		wantPrimary := primaryOrgID != nil && *primaryOrgID == f.id
		if f.source != "local" && (!seen[f.id] || wantPrimary != f.primary) {
			return errcode.New(errcode.ErrForbidden.Code, "来源受管或未核定的组织关系不可由本地整体替换改动，请受权核查")
		}
	}
	// Preserve the existing member -> owner -> organization lock order. C will
	// supply the common barrier; do not introduce an inverse user/owner row lock.
	if _, err := tx.Exec(ctx, `DELETE FROM user_orgs WHERE user_id=$1 AND NOT(org_id=ANY($2::bigint[]))`, userID, requested); err != nil {
		return fmt.Errorf("remove memberships: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE organizations SET owner_user_ids=array_remove(owner_user_ids,$1),updated_at=NOW()
  WHERE $1=ANY(owner_user_ids) AND NOT(id=ANY($2::bigint[]))`, userID, requested); err != nil {
		return fmt.Errorf("sync owner_user_ids on set user orgs: %w", err)
	}
	// nil (including JSON null) clears primary, as on the original wire. Avoid
	// writing an unchanged managed primary as an incidental side effect.
	if _, err := tx.Exec(ctx, `UPDATE user_orgs SET is_primary=false WHERE user_id=$1 AND is_primary=true
  AND ($2::bigint IS NULL OR org_id<>$2)`, userID, primaryOrgID); err != nil {
		return fmt.Errorf("clear previous primary: %w", err)
	}
	for _, orgID := range requested {
		if err := lockAliveOrgForShareTx(ctx, tx, orgID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO user_orgs(user_id,org_id,is_primary)
   SELECT $1,id,false FROM organizations WHERE id=$2 AND deleted_at IS NULL
   ON CONFLICT(user_id,org_id) DO NOTHING`, userID, orgID); err != nil {
			if ec := mapUniqueViolation(err); ec != nil {
				return ec
			}
			if ec := MapForeignKeyViolation(err); ec != nil {
				return ec
			}
			return fmt.Errorf("add membership: %w", err)
		}
	}
	if primaryOrgID != nil {
		if _, err := tx.Exec(ctx, `UPDATE user_orgs SET is_primary=true WHERE user_id=$1 AND org_id=$2 AND is_primary=false`, userID, *primaryOrgID); err != nil {
			if ec := mapUniqueViolation(err); ec != nil {
				return ec
			}
			return fmt.Errorf("set primary membership: %w", err)
		}
	}
	return nil
}

func (r *OrgRepo) CountMembers(ctx context.Context, orgID int64) (int64, error) {
	var n int64
	err := IAMDB(ctx, r.db).QueryRow(ctx, `
		SELECT COUNT(*) FROM user_orgs uo
		INNER JOIN organizations o ON o.id = uo.org_id
		INNER JOIN users u ON u.id = uo.user_id
		WHERE uo.org_id = $1 AND o.deleted_at IS NULL AND u.deleted_at IS NULL`, orgID).Scan(&n)
	return n, err
}

// --- 2c 组织委托（04-org-delegation §3.2/§3.3） ---

// SetOwnersTx 事务内设置负责人（双轨对齐）：
//  1. UPDATE organizations.owner_user_ids；
//  2. 每个新 owner：确保 user_orgs 行存在且 org_member_role='owner'（无行 INSERT，有行 UPDATE）；
//  3. 被移出列表的用户：若其 org_member_role 因 owner 身份（非 owner_user_ids 独立来源不存在——
//     owner 角色仅经 SetOwners 授予），降为 member（保留成员关系）。
func (r *OrgRepo) SetOwnersTx(ctx context.Context, tx pgx.Tx, orgID int64, ownerUserIDs []int64) error {
	if err := AcquireIAMTransactionGuard(ctx, tx); err != nil {
		return err
	}
	if ownerUserIDs == nil {
		ownerUserIDs = []int64{}
	}
	if _, err := tx.Exec(ctx,
		`UPDATE organizations SET owner_user_ids = $2, updated_at = NOW() WHERE id = $1`,
		orgID, ownerUserIDs); err != nil {
		return fmt.Errorf("set owners: %w", err)
	}
	// 双轨对齐：确保每个 owner 有成员行且角色为 owner（04 §2.2）
	for _, uid := range ownerUserIDs {
		// P2-1 写入侧：插入成员行前对 org 取 FOR SHARE 并复核存活。注意上方
		// organizations UPDATE（无 deleted_at 过滤）虽已持行锁，但不会在软删提交后
		// 复核存活——本守卫补齐「认领后重读到已软删 → ErrOrgNotFound 回滚」。
		if err := lockAliveOrgForShareTx(ctx, tx, orgID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO user_orgs (user_id, org_id, is_primary, org_member_role)
			VALUES ($1, $2, false, 'owner')
			ON CONFLICT (user_id, org_id) DO UPDATE SET org_member_role = 'owner'`,
			uid, orgID); err != nil {
			return fmt.Errorf("ensure owner membership: %w", err)
		}
	}
	// 移出列表者降级为 member（仍保留成员关系；owner 角色仅经 SetOwners 授予）
	if _, err := tx.Exec(ctx, `
		UPDATE user_orgs SET org_member_role = 'member'
		WHERE org_id = $1 AND org_member_role = 'owner'
		  AND user_id <> ALL($2)`,
		orgID, ownerUserIDs); err != nil {
		return fmt.Errorf("demote removed owners: %w", err)
	}
	return nil
}

// SetMemberRoleTx 事务内变更组内角色（调用方校验在 service 层完成）
// SetMemberScope 变更成员数据范围（IW1/BK-14，09 §5.2）：非成员 → ErrNotOrgMember
func (r *OrgRepo) SetMemberScope(ctx context.Context, orgID, userID int64, scope string) error {
	if !IAMWriteActive(ctx) {
		return r.WithIAMGuard(ctx, func(ctx context.Context) error { return r.SetMemberScope(ctx, orgID, userID, scope) })
	}
	tag, err := IAMDB(ctx, r.db).Exec(ctx,
		`UPDATE user_orgs SET ticket_scope = $3 WHERE org_id = $1 AND user_id = $2`,
		orgID, userID, scope)
	if err != nil {
		return fmt.Errorf("set member scope: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return errcode.ErrNotOrgMember // 50007：目标须为成员（对齐 §3.3.1）
	}
	return nil
}

func (r *OrgRepo) SetMemberRoleTx(ctx context.Context, tx pgx.Tx, orgID, userID int64, role string) error {
	if err := AcquireIAMTransactionGuard(ctx, tx); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx,
		`UPDATE user_orgs SET org_member_role = $3 WHERE org_id = $1 AND user_id = $2`,
		orgID, userID, role)
	if err != nil {
		return fmt.Errorf("set member role: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return errcode.ErrNotOrgMember // 50007：目标须为成员（04 §3.3.1）
	}
	return nil
}

// GetMyOrgs 「我的组织」富化列表（P4-W3 自服务面）：join organizations 带名称/虚拟组，
// 含组内角色与数据范围（裸 UserOrg 缺——前端渲染需要）
func (r *OrgRepo) GetMyOrgs(ctx context.Context, userID int64) ([]*model.MyOrgItem, error) {
	rows, err := IAMDB(ctx, r.db).Query(ctx, `
		SELECT o.id, COALESCE(o.code,''), COALESCE(o.name,''), o.is_virtual,
		       uo.is_primary, uo.org_member_role, uo.ticket_scope, uo.joined_at
		FROM user_orgs uo
		INNER JOIN organizations o ON o.id = uo.org_id
		WHERE uo.user_id = $1 AND o.deleted_at IS NULL
		ORDER BY uo.is_primary DESC, uo.org_id ASC`, userID)
	if err != nil {
		return nil, fmt.Errorf("get my orgs: %w", err)
	}
	defer rows.Close()
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (*model.MyOrgItem, error) {
		var it model.MyOrgItem
		if err := row.Scan(&it.OrgID, &it.OrgCode, &it.OrgName, &it.IsVirtual,
			&it.IsPrimary, &it.OrgMemberRole, &it.TicketScope, &it.JoinedAt); err != nil {
			return nil, err
		}
		return &it, nil
	})
}
