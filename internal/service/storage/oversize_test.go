package storage

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
)

func TestConfirmMeasuredSize(t *testing.T) {
	file := &model.FileObject{ID: 4, ObjectKey: "avatars/test.png"}
	for _, tc := range []struct {
		name               string
		size               int64
		marked             bool
		markErr, deleteErr error
		removes            int
	}{
		{"at limit", 10, false, nil, nil, 0}, {"over limit", 11, true, nil, nil, 1}, {"confirm won", 11, false, nil, nil, 0}, {"mark failed", 11, false, errors.New("db"), nil, 0}, {"delete failed", 11, true, nil, errors.New("store"), 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			marks, removes := 0, 0
			err := checkMeasuredSize(context.Background(), file, tc.size, 10, func(_ context.Context, id, size int64) (bool, error) {
				require.Equal(t, tc.size, size)
				marks++
				require.Equal(t, file.ID, id)
				return tc.marked, tc.markErr
			}, func(_ context.Context, key string) error {
				removes++
				require.Equal(t, file.ObjectKey, key)
				return tc.deleteErr
			}, slog.Default())
			if tc.size <= 10 {
				require.NoError(t, err)
				require.Zero(t, marks)
			} else {
				require.ErrorIs(t, err, errcode.ErrFileTooLarge)
				require.Equal(t, 1, marks)
			}
			require.Equal(t, tc.removes, removes)
		})
	}
}
