//go:build testing

package records_test

import (
	"testing"

	"github.com/henrygd/beszel/internal/records"
	"github.com/henrygd/beszel/internal/tests"

	"ganigeorgiev.com/pocketbase/dbx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A container_stats row that can't be loaded or decoded is skipped instead of
// discarding the whole batch, and the average only counts the rows used.
func TestAverageContainerStatsSkipsBadRows(t *testing.T) {
	hub, err := tests.NewTestHub(t.TempDir())
	require.NoError(t, err)
	defer hub.Cleanup()

	user, err := tests.CreateUser(hub, "test@example.com", "testtesttest")
	require.NoError(t, err)
	system, err := tests.CreateRecord(hub, "systems", map[string]any{
		"name":   "test-system",
		"host":   "localhost",
		"port":   "45876",
		"status": "up",
		"users":  []string{user.Id},
	})
	require.NoError(t, err)

	var ids records.RecordIds
	addRow := func(stats string) string {
		rec, err := tests.CreateRecord(hub, "container_stats", map[string]any{
			"system": system.Id,
			"type":   "1m",
			"stats":  stats,
		})
		require.NoError(t, err)
		ids = append(ids, struct {
			Id string `db:"id"`
		}{rec.Id})
		return rec.Id
	}

	addRow(`[{"n":"c1","c":10,"m":100}]`)
	badID := addRow(`[{"n":"placeholder"}]`)
	addRow(`[{"n":"c1","c":20,"m":300}]`)

	// corrupt one row directly in the database so it fails to unmarshal
	_, err = hub.DB().NewQuery("UPDATE container_stats SET stats = 'not json' WHERE id = {:id}").
		Bind(dbx.Params{"id": badID}).Execute()
	require.NoError(t, err)

	// and reference a row that doesn't exist so the query itself fails
	ids = append(ids, struct {
		Id string `db:"id"`
	}{"doesnotexist123"})

	rm := records.NewRecordManager(hub)
	result := rm.AverageContainerStats(hub.DB(), ids)

	require.Len(t, result, 1, "valid rows should still be averaged")
	assert.Equal(t, "c1", result[0].Name)
	assert.Equal(t, 15.0, result[0].Cpu, "average should only count the two valid rows")
	assert.Equal(t, 200.0, result[0].Mem)
}
