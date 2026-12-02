//go:build testing

package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/henrygd/beszel/internal/hub/config"
	"github.com/henrygd/beszel/internal/tests"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Entries with an empty host are skipped instead of failing hub startup.
func TestConfigSyncSkipsEmptyHost(t *testing.T) {
	testHub, err := tests.NewTestHub(t.TempDir())
	require.NoError(t, err)
	defer testHub.Cleanup()

	_, err = tests.CreateUser(testHub.App, "admin@example.com", "testtesttest")
	require.NoError(t, err)

	configYAML := `systems:
  - name: "no-host"
    host: ""
  - name: "blank-host"
    host: "   "
  - name: "valid"
    host: "valid.example.com"
`
	configPath := filepath.Join(testHub.DataDir(), "config.yml")
	require.NoError(t, os.WriteFile(configPath, []byte(configYAML), 0o644))

	err = config.SyncSystems(&core.ServeEvent{App: testHub.App})
	require.NoError(t, err, "empty host entries must not fail startup")

	systems, err := testHub.FindAllRecords("systems")
	require.NoError(t, err)
	require.Len(t, systems, 1)
	assert.Equal(t, "valid", systems[0].GetString("name"))
	assert.Equal(t, "valid.example.com", systems[0].GetString("host"))
	assert.Equal(t, 45876, systems[0].GetInt("port"))
}

// A config with only invalid entries is treated like an empty config and
// doesn't delete existing systems.
func TestConfigSyncOnlyEmptyHostsKeepsExistingSystems(t *testing.T) {
	testHub, err := tests.NewTestHub(t.TempDir())
	require.NoError(t, err)
	defer testHub.Cleanup()

	user, err := tests.CreateUser(testHub.App, "admin@example.com", "testtesttest")
	require.NoError(t, err)
	_, err = tests.CreateRecord(testHub.App, "systems", map[string]any{
		"name":  "existing",
		"host":  "existing.example.com",
		"port":  45876,
		"users": []string{user.Id},
	})
	require.NoError(t, err)

	configPath := filepath.Join(testHub.DataDir(), "config.yml")
	require.NoError(t, os.WriteFile(configPath, []byte("systems:\n  - name: \"no-host\"\n"), 0o644))

	require.NoError(t, config.SyncSystems(&core.ServeEvent{App: testHub.App}))

	systems, err := testHub.FindAllRecords("systems")
	require.NoError(t, err)
	assert.Len(t, systems, 1)
}
