package risk

import (
	"bytes"
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/tracerbiubiubiu/zhuzhao/internal/middleware"
	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
	"github.com/tracerbiubiubiu/zhuzhao/internal/repository"
)

const riskAssociatePath = "/api/v1/risk-items/associate"

func (s *Service) Associations(ctx context.Context, id, actor int64, page, size int) (*model.RiskAssociationList, error) {
	page, size, err := normalizePage(page, size)
	if err != nil || id <= 0 || actor <= 0 || page-1 > math.MaxInt/size {
		return nil, errcode.ErrInvalidParams
	}
	return repository.ListRiskAssociations(ctx, repository.IAMDB(ctx, s.db), id, actor, page, size)
}

func (s *Service) Associate(ctx context.Context, req model.RiskAssociationRequest, actor int64, session middleware.ReadCredential) (*model.RiskReceipt, error) {
	if req.ID <= 0 || req.PeerID <= 0 || actor <= 0 || strings.TrimSpace(req.OperationID) == "" || len(req.OperationID) > 128 {
		return nil, errcode.ErrInvalidParams
	}
	purpose, http := middleware.IAMRequestFromContext(ctx)
	if !http {
		return nil, errcode.ErrNoPermission
	}
	low, high := min(req.ID, req.PeerID), max(req.ID, req.PeerID)
	hash := canonicalHash(map[string]any{"command": repository.RiskAssociateCommand, "low_id": low, "high_id": high})
	var result model.RiskReceipt
	run := func(ctx context.Context, tx pgx.Tx) error {
		if err := repository.LockRiskOperationNumberTx(ctx, tx, actor, req.OperationID); err != nil {
			return err
		}
		row, replayed, err := repository.ClaimOperationTx(ctx, tx, actor, req.OperationID, hash, repository.RiskAssociateCommand)
		if err != nil {
			return err
		}
		ids := []int64{low, high}
		var assessOwnerID int64
		if replayed && row.ResultRiskID != nil {
			original := *row.ResultRiskID
			ids = append(ids, original)
			if row.Command == "assess" && original != low && original != high {
				assessOwnerID = original
			}
		}
		if row.AssociationPeerID != nil {
			ids = append(ids, *row.AssociationPeerID)
		}
		lockErr := repository.LockAssociationRisksTx(ctx, tx, ids)
		if lockErr != nil && !errors.Is(lockErr, ErrRiskNotFound) {
			return lockErr
		}
		var at time.Time
		if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&at); err != nil {
			return err
		}
		if err := s.recheckAssociationAdmission(ctx, tx, purpose, session, at); err != nil {
			return err
		}
		// An expired credential gets the same denial for missing and hidden IDs.
		if lockErr != nil {
			return lockErr
		}
		if err := repository.AuthorizeAssociationRisksAt(ctx, tx, ids, actor, assessOwnerID, at); err != nil {
			return err
		}
		if replayed {
			if row.ResultRiskID == nil || (row.Command == repository.RiskAssociateCommand && row.AssociationPeerID == nil) {
				return ErrRiskNotFound
			}
			if row.Command != repository.RiskAssociateCommand || !bytes.Equal(row.RequestHash, hash) {
				return ErrRiskOperationConflict
			}
		} else {
			eligible, err := repository.AssociationEligibleTx(ctx, tx, low, high)
			if err != nil {
				return err
			}
			if !eligible {
				return errcode.ErrInvalidParams
			}
			if err := repository.RecordRiskAssociationTx(ctx, tx, low, high, actor, req.OperationID); err != nil {
				return err
			}
			row, err = repository.GetOperationTx(ctx, tx, actor, req.OperationID)
			if err != nil {
				return err
			}
		}
		result = receiptFromRow(row, replayed)
		return nil
	}
	err := s.withHTTPCommand(ctx, riskAssociatePath, actor, func(ctx context.Context, parent pgx.Tx) error {
		if _, err := s.freshRoles(ctx, actor, purpose.Model, riskAssessPath); err != nil {
			return err
		}
		return repository.WithIAMSavepoint(ctx, s.db, parent, run)
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// JWT middleware owns signature and JTI blacklist admission. Logout writes
// Redis independently of this PG transaction. Here the signed expiry is
// checked at the same decision time as PAT, role and object qualification.
func associationSessionValidAt(p middleware.IAMRequestPurpose, c middleware.ReadCredential, at time.Time) bool {
	return p.UserID > 0 && p.PATID == 0 && p.SessionEpoch != nil && *p.SessionEpoch > 0 &&
		c.UserID == p.UserID && c.Epoch == *p.SessionEpoch && c.JTI != "" && c.ExpiresAt.After(at)
}

func (s *Service) recheckAssociationAdmission(ctx context.Context, tx pgx.Tx, p middleware.IAMRequestPurpose, session middleware.ReadCredential, at time.Time) error {
	if p.PATID > 0 && p.SessionEpoch == nil && session == (middleware.ReadCredential{}) {
		active, err := repository.AssociationPATActiveAt(ctx, tx, p.PATID, p.UserID, at)
		if err != nil {
			return err
		}
		if !active {
			return errcode.ErrNoPermission
		}
	} else {
		if !associationSessionValidAt(p, session, at) {
			return errcode.ErrNoPermission
		}
		if err := s.freshCredential(ctx, p.UserID, p); err != nil {
			return err
		}
	}
	roles, err := repository.AssociationRolesAt(ctx, tx, p.UserID, at)
	if err != nil {
		return err
	}
	policies, err := repository.NewUserRepo(s.db).CurrentIAMPolicies(ctx)
	if err != nil {
		return err
	}
	return authorizeRiskPostRoutes(p.Model, roles, policies, riskAssociatePath, riskAssessPath)
}
