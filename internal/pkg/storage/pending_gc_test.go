package storage

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestPendingGCWindow(t *testing.T) {
	cfg := StorageConfig{}
	require.Equal(t, 24*time.Hour, cfg.PendingGCWindow())
	cfg.ApplyDefaults()
	require.Equal(t, 24, cfg.PendingGCHours)
	require.Equal(t, 7, cfg.OrphanGCDays)
	cfg.PendingGCHours = 4
	cfg.ApplyDefaults()
	require.Equal(t, 4*time.Hour, cfg.PendingGCWindow())
}
