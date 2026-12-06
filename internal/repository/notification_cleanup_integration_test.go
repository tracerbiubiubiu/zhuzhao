//go:build integration

package repository_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tracerbiubiubiu/zhuzhao/internal/repository"
)

func TestNotificationCleanupBoundedRuns(t *testing.T) {
	ctx := context.Background()
	uid := seedBuiltinUser(t, "clean"+baSuffix())
	_, err := testPool.Exec(ctx, `INSERT INTO notifications(recipient_id,biz_type,title,created_at)
 SELECT $1,'test','bounded cleanup',NOW()-CASE WHEN i=0 THEN interval '1 day' ELSE interval '200 years' END FROM generate_series(0,10002) i`, uid)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := testPool.Exec(ctx, "DELETE FROM notifications WHERE recipient_id=$1", uid)
		require.NoError(t, err)
	})
	repo := repository.NewNotificationInboxRepo(testPool)
	for _, want := range []int64{10000, 2, 0} {
		n, err := repo.CleanupExpired(ctx, 36500)
		require.NoError(t, err)
		require.Equal(t, want, n)
	}
	var n int
	require.NoError(t, testPool.QueryRow(ctx, "SELECT count(*) FROM notifications WHERE recipient_id=$1", uid).Scan(&n))
	require.Equal(t, 1, n)
}
