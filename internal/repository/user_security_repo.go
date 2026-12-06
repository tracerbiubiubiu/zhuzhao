package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
)

// UpdatePassword 更新密码 hash
func (r *UserRepo) UpdatePassword(ctx context.Context, id int64, passwordHash string, mustChange bool) error {
	if !IAMWriteActive(ctx) {
		return r.WithIAMGuard(ctx, func(ctx context.Context) error { return r.UpdatePassword(ctx, id, passwordHash, mustChange) })
	}
	tag, err := IAMDB(ctx, r.db).Exec(ctx, `
		UPDATE users SET password = $2, must_change_password = $3, updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL`, id, passwordHash, mustChange)
	if err != nil {
		return fmt.Errorf("update password: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return errcode.ErrUserNotFound
	}
	return nil
}

// ChangePasswordIfCurrent consumes the credential verified by the caller.
// The existing IAM writer guard orders this change with resets and disables.
func (r *UserRepo) ChangePasswordIfCurrent(ctx context.Context, id int64, currentHash, newHash string) error {
	return r.WithIAMGuard(ctx, func(ctx context.Context) error {
		tag, err := IAMDB(ctx, r.db).Exec(ctx, `
			UPDATE users SET password = $3, must_change_password = false, updated_at = NOW()
			WHERE id = $1 AND password = $2 AND status = 1 AND deleted_at IS NULL`, id, currentHash, newHash)
		if err != nil {
			return fmt.Errorf("change password: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return errcode.ErrInvalidCredentials
		}
		return nil
	})
}

// AcquireSuperadminGuard 事务内获取最后 superadmin 保护锁。
// 相同 lock key 的并发事务在此串行化，消除"检查与写入之间"的时间窗（TOCTOU）
func AcquireSuperadminGuard(ctx context.Context, tx pgx.Tx) error {
	if err := AcquireIAMTransactionGuard(ctx, tx); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('last_superadmin_guard'))`)
	if err != nil {
		return fmt.Errorf("acquire superadmin guard lock: %w", err)
	}
	return nil
}

// IsSuperadminUserTx 事务内版本（TOCTOU 修复：与写操作同快照）
// 角色禁用语义（B1-1）：仅启用中的角色参与鉴权/保护判断
func (r *UserRepo) IsSuperadminUserTx(ctx context.Context, tx pgx.Tx, userID int64) (bool, error) {
	var exists bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM user_roles ur
			INNER JOIN roles r ON r.id = ur.role_id
			WHERE ur.user_id = $1 AND r.code = 'superadmin' AND r.deleted_at IS NULL AND r.status = 1
		)`, userID).Scan(&exists)
	return exists, err
}

// CountActiveSuperadminUsersTx 事务内版本（TOCTOU 修复：与写操作同快照）
// 角色禁用语义（B1-1）：活跃 superadmin = 用户启用 ∧ 角色启用
func (r *UserRepo) CountActiveSuperadminUsersTx(ctx context.Context, tx pgx.Tx) (int64, error) {
	var n int64
	err := tx.QueryRow(ctx, `
		SELECT COUNT(DISTINCT u.id) FROM users u
		INNER JOIN user_roles ur ON ur.user_id = u.id
		INNER JOIN roles r ON r.id = ur.role_id
		WHERE r.code = 'superadmin' AND u.deleted_at IS NULL AND u.status = 1 AND r.status = 1`).Scan(&n)
	return n, err
}

// UpdateStatusTx 在外部事务内更新启用/禁用状态
func (r *UserRepo) UpdateStatusTx(ctx context.Context, tx pgx.Tx, id int64, status int) error {
	if err := AcquireIAMTransactionGuard(ctx, tx); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `
		UPDATE users SET status = $2, updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL`, id, status)
	if err != nil {
		return fmt.Errorf("update status: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return errcode.ErrUserNotFound
	}
	return nil
}

// UserSecuritySnapshot C05 DB 安全快照（认证入口与安全写共用的事实读取）。
type UserSecuritySnapshot struct {
	ID                 int64
	Status             int
	Deleted            bool
	MustChangePassword bool
	PasswordHash       string
	SessionEpoch       int64
	ProjectionEpoch    int64
}

// LockSecuritySnapshotTx 目标行锁内读安全快照（统一安全写第一步：
// 核当前状态/hash/epoch 后才允许写状态或口令）。
func (r *UserRepo) LockSecuritySnapshotTx(ctx context.Context, tx pgx.Tx, id int64) (*UserSecuritySnapshot, error) {
	return scanSecuritySnapshot(tx.QueryRow(ctx, `
		SELECT id, status, (deleted_at IS NOT NULL), must_change_password, password,
		       session_epoch, session_projection_epoch
		FROM users WHERE id = $1 FOR UPDATE`, id))
}

// SecuritySnapshot 无锁读（Login/认证入口的本请求可信快照）。
func (r *UserRepo) SecuritySnapshot(ctx context.Context, id int64) (*UserSecuritySnapshot, error) {
	return scanSecuritySnapshot(r.db.QueryRow(ctx, `
		SELECT id, status, (deleted_at IS NOT NULL), must_change_password, password,
		       session_epoch, session_projection_epoch
		FROM users WHERE id = $1`, id))
}

func scanSecuritySnapshot(row pgx.Row) (*UserSecuritySnapshot, error) {
	var s UserSecuritySnapshot
	err := row.Scan(&s.ID, &s.Status, &s.Deleted, &s.MustChangePassword, &s.PasswordHash,
		&s.SessionEpoch, &s.ProjectionEpoch)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errcode.ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan security snapshot: %w", err)
	}
	return &s, nil
}

// MockDirectoryTerminated preserves a managed lifecycle stop across local enable attempts.
func MockDirectoryTerminated(ctx context.Context, db IAMDBTX, userID int64) (bool, error) {
	var terminated bool
	err := db.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM directory_mock_employee_bindings b JOIN users u ON u.id=b.user_id
		WHERE b.user_id=$1 AND u.source=$2 AND b.source_terminated
	)`, userID, MockDirectorySource).Scan(&terminated)
	if err != nil {
		return false, fmt.Errorf("read directory lifecycle: %w", err)
	}
	return terminated, nil
}

// AdvanceEpochSetStatusTx sets account status and advances the session epoch for a change.
func (r *UserRepo) AdvanceEpochSetStatusTx(ctx context.Context, tx pgx.Tx, id int64, expectedEpoch int64, status int) (newEpoch int64, changed bool, err error) {
	if status == 1 {
		terminated, err := MockDirectoryTerminated(ctx, tx, id)
		if err != nil {
			return 0, false, err
		}
		if terminated {
			return 0, false, errcode.ErrConflict
		}
	}
	err = tx.QueryRow(ctx, `
		UPDATE users SET
			status = $3,
			session_epoch = CASE WHEN status <> $3 THEN session_epoch + 1 ELSE session_epoch END,
			updated_at = NOW()
		WHERE id = $1 AND session_epoch = $2 AND deleted_at IS NULL
		RETURNING session_epoch, (session_epoch <> $2)`, id, expectedEpoch, status).
		Scan(&newEpoch, &changed)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, errcode.ErrConcurrentModification
	}
	if err != nil {
		return 0, false, fmt.Errorf("advance epoch set status: %w", err)
	}
	return newEpoch, changed, nil
}

// AdvanceEpochResetPasswordTx 锁内重置口令：保持原状态、设 must_change_password=true、
// epoch+1，不顺便启用；expected 不符即并发冲突。
func (r *UserRepo) AdvanceEpochResetPasswordTx(ctx context.Context, tx pgx.Tx, id int64, expectedEpoch int64, passwordHash string) (int64, error) {
	var newEpoch int64
	err := tx.QueryRow(ctx, `
		UPDATE users SET password = $3, must_change_password = true,
		       session_epoch = session_epoch + 1, updated_at = NOW()
		WHERE id = $1 AND session_epoch = $2 AND deleted_at IS NULL
		RETURNING session_epoch`, id, expectedEpoch, passwordHash).Scan(&newEpoch)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, errcode.ErrConcurrentModification
	}
	if err != nil {
		return 0, fmt.Errorf("advance epoch reset password: %w", err)
	}
	return newEpoch, nil
}

// ChangePasswordSecureTx 锁内消费调用方已验证的当前凭据：自助改密在锁内重核
// 原 hash/epoch/active（管理员新重置后不得覆盖新密码），同事务 epoch+1。
func (r *UserRepo) ChangePasswordSecureTx(ctx context.Context, tx pgx.Tx, id int64, currentHash, newHash string, expectedEpoch int64) (int64, error) {
	var newEpoch int64
	err := tx.QueryRow(ctx, `
		UPDATE users SET password = $3, must_change_password = false,
		       session_epoch = session_epoch + 1, updated_at = NOW()
		WHERE id = $1 AND password = $2 AND status = 1 AND session_epoch = $4 AND deleted_at IS NULL
		RETURNING session_epoch`, id, currentHash, newHash, expectedEpoch).Scan(&newEpoch)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, errcode.ErrInvalidCredentials
	}
	if err != nil {
		return 0, fmt.Errorf("change password secure: %w", err)
	}
	return newEpoch, nil
}

// SoftDeleteWithEpochTx 软删除同事务推进代际（删除立即全端拒绝，且降级链路
// 不可能出现「已删仍按旧代接受」）。
func (r *UserRepo) SoftDeleteWithEpochTx(ctx context.Context, tx pgx.Tx, id int64, expectedEpoch int64) (int64, error) {
	if err := r.SoftDeleteTx(ctx, tx, id); err != nil {
		return 0, err
	}
	var newEpoch int64
	err := tx.QueryRow(ctx, `
		UPDATE users SET session_epoch = session_epoch + 1, updated_at = NOW()
		WHERE id = $1 AND session_epoch = $2 AND deleted_at IS NOT NULL
		RETURNING session_epoch`, id, expectedEpoch).Scan(&newEpoch)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, errcode.ErrConcurrentModification
	}
	if err != nil {
		return 0, fmt.Errorf("soft delete with epoch: %w", err)
	}
	return newEpoch, nil
}

// IsSuperadminUser 用户是否绑定 superadmin 角色（仅角色启用时，B1-1）
func (r *UserRepo) IsSuperadminUser(ctx context.Context, userID int64) (bool, error) {
	var exists bool
	err := IAMDB(ctx, r.db).QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM user_roles ur
			INNER JOIN roles r ON r.id = ur.role_id
			WHERE ur.user_id = $1 AND r.code = 'superadmin' AND r.deleted_at IS NULL AND r.status = 1
		)`, userID).Scan(&exists)
	return exists, err
}

// CountActiveSuperadminUsers 统计启用中的 superadmin 用户数（含角色启用条件，B1-1）
func (r *UserRepo) CountActiveSuperadminUsers(ctx context.Context) (int64, error) {
	var n int64
	err := IAMDB(ctx, r.db).QueryRow(ctx, `
		SELECT COUNT(DISTINCT u.id) FROM users u
		INNER JOIN user_roles ur ON ur.user_id = u.id
		INNER JOIN roles r ON r.id = ur.role_id
		WHERE r.code = 'superadmin' AND u.deleted_at IS NULL AND u.status = 1 AND r.status = 1`).Scan(&n)
	return n, err
}
