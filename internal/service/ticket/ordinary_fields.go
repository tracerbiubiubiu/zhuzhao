package ticket

import (
	"context"
	"encoding/json"

	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
	"github.com/tracerbiubiubiu/zhuzhao/internal/repository"
)

func fieldWriteAuthority(raw json.RawMessage) (string, error) {
	var meta struct {
		WriteAuthority string `json:"write_authority"`
	}
	if len(raw) == 0 {
		return "", nil
	}
	err := json.Unmarshal(raw, &meta)
	return meta.WriteAuthority, err
}

// validateOrdinaryData checks submitted keys before G2, including explicit
// deletion. Preserve domain-owned values if visibility or formulas recompute
// other fields in the merged document.
func (s *Service) validateOrdinaryData(ctx context.Context, q repository.RowQuerier, typeCode string, fields []*model.TicketTypeField, base, merged, patch json.RawMessage) (json.RawMessage, error) {
	var managed []string
	for _, f := range fields {
		authority, err := fieldWriteAuthority(f.FieldMeta)
		if err != nil {
			return nil, errcode.ErrServiceUnavailable
		}
		if authority != "" {
			managed = append(managed, f.FieldKey)
		}
	}
	if len(managed) == 0 {
		return s.validateCustomData(ctx, q, typeCode, merged, base, fields)
	}
	var submitted map[string]json.RawMessage
	if len(patch) > 0 && json.Unmarshal(patch, &submitted) != nil {
		return nil, errcode.ErrInvalidParams
	}
	for _, k := range managed {
		if _, ok := submitted[k]; ok {
			return nil, errcode.ErrNoPermission
		}
	}
	normalized, err := s.validateCustomData(ctx, q, typeCode, merged, base, fields)
	if err != nil {
		return nil, err
	}
	var old, data map[string]json.RawMessage
	if len(base) > 0 && json.Unmarshal(base, &old) != nil {
		return nil, errcode.ErrInvalidParams
	}
	if json.Unmarshal(normalized, &data) != nil {
		return nil, errcode.ErrInvalidParams
	}
	for _, k := range managed {
		if v, ok := old[k]; ok {
			if data == nil {
				data = make(map[string]json.RawMessage)
			}
			data[k] = v
		} else {
			delete(data, k)
		}
	}
	result, err := json.Marshal(data)
	if len(result) > CustomDataMaxBytes {
		return nil, errcode.ErrInvalidParams
	}
	return result, err
}
