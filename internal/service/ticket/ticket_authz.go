package ticket

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/casbin/casbin/v3"

	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/resource"
)

// isGlobalOrgAdmin 全局组织管理员判定（commit-review §3.4 口径统一）：
// 角色码 admin/superadmin 短路，回退 delegation.HasOrgManagePermission
// （org:member功能码）——其它org按钮不构成Create归属校验豁免。
func (s *Service) isGlobalOrgAdmin(ctx context.Context, userID int64) bool {
	roles, err := s.getRoles(ctx, userID)
	if err != nil {
		return false
	}
	for _, r := range roles {
		if r == "admin" || r == "superadmin" {
			return true
		}
	}
	ok, err := s.delegation.HasOrgManagePermission(ctx, userID)
	return err == nil && ok
}

// getRoles 获取用户角色码列表
func (s *Service) getRoles(ctx context.Context, userID int64) ([]string, error) {
	if current, ok := ctx.Value(ticketCommandRolesKey{}).(ticketCommandRoles); ok && current.actor == userID {
		return current.roles, nil
	}
	return s.roleFetcher.GetRoleCodesByUserID(ctx, userID)
}

// authorize 资源级鉴权封装
func (s *Service) authorize(ctx context.Context, userID int64, action, resourceID string) (bool, error) {
	roles, err := s.getRoles(ctx, userID)
	if err != nil {
		return false, fmt.Errorf("fetch roles: %w", err)
	}
	return s.registry.Authorize(ctx, "ticket", resource.AuthorizeRequest{
		UserID:     userID,
		Roles:      roles,
		Action:     action,
		ResourceID: resourceID,
	})
}

// authorizeCheck 统一处理 authorize 返回值，区分 404/403/500：
//   - err == errDenied → 可见但无权限 → ErrNoPermission(403)
//   - err != nil（其他） → DB 错误 → 原样上抛（handler 转 500）
//   - err == nil && !ok → 不存在/不可见 → ErrTicketNotFound(404)
//   - err == nil && ok → nil（放行）
func (s *Service) authorizeCheck(ctx context.Context, userID int64, action, resourceID string) error {
	ok, err := s.authorize(ctx, userID, action, resourceID)
	if err != nil {
		if errors.Is(err, errDenied) {
			return errcode.ErrNoPermission // 可见但无权限 → 403
		}
		return err // DB 错误 → 原样上抛 → 500
	}
	if !ok {
		return errcode.ErrTicketNotFound // 不存在/不可见 → 404
	}
	return nil
}

// authorizeCreateOrg uses the same branch/permission decision before preparation
// and inside the command guard, where IAM reads use the owning transaction.
func (s *Service) authorizeCreateOrg(ctx context.Context, actor, orgID int64) error {
	member, err := s.orgRepo.IsInOrgBranch(ctx, orgID, actor)
	if err != nil {
		return err
	}
	if !member && !s.isGlobalOrgAdmin(ctx, actor) {
		return errcode.ErrNoPermission
	}
	return nil
}

// resolveListFilter List/Export 共用的行级过滤解析（BK-21 同源 service 面）：
// admin/superadmin 显式 Unscoped，其余走 registry.GetFilter（cc 特例支/L2 三轴同源）。
func (s *Service) resolveListFilter(ctx context.Context, actorUserID int64) (resource.Filter, error) {
	roles, err := s.getRoles(ctx, actorUserID)
	if err != nil {
		return resource.Filter{}, fmt.Errorf("fetch roles: %w", err)
	}
	if HasRole(roles, "admin") || HasRole(roles, "superadmin") {
		// admin bypass L2：显式豁免（IW4——零值 Filter{} 已被 repo 哨兵拒绝，防漏接静默全量）
		return resource.Filter{Unscoped: true}, nil
	}
	return s.registry.GetFilter(ctx, "ticket", actorUserID, "read")
}

// AuthorizeTicketAttachment L2 面（B5-3）：storage 端点对 ticket 态 purpose
// 的工单可见性判定（action=update——附件上传/确认/删除同面）。供 handler
// 编排层结构性注入（TicketAuthorizer 接口），域间零 import。
func (s *Service) AuthorizeTicketAttachment(ctx context.Context, userID, ticketID int64) error {
	return s.authorizeCheck(ctx, userID, "update", strconv.FormatInt(ticketID, 10))
}

// SetFileReadEnforcer wires the live route policy used by attachment lists and downloads.
func (s *Service) SetFileReadEnforcer(enforcer *casbin.SyncedEnforcer) {
	s.fileReadEnforcer = enforcer
}

// AuthorizeTicketFileRead checks the same detail route and ticket as the UI.
func (s *Service) AuthorizeTicketFileRead(ctx context.Context, userID, ticketID int64) error {
	roles, err := s.getRoles(ctx, userID)
	if err != nil {
		return err
	}
	if len(roles) == 0 {
		return errcode.ErrNoRoles
	}
	id := strconv.FormatInt(ticketID, 10)
	if err := checkLiveRoute(s.fileReadEnforcer, roles, "/api/v1/tickets/"+id, "GET"); err != nil {
		return err
	}
	ctx = context.WithValue(ctx, ticketCommandRolesKey{}, ticketCommandRoles{actor: userID, roles: roles})
	return s.authorizeCheck(ctx, userID, "read", id)
}
