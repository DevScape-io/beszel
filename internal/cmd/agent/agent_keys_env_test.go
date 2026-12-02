package main

import (
	"os"
	"strings"
	"testing"

	"github.com/henrygd/beszel/agent"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCheckKeysOrWebSocket(t *testing.T) {
	for _, name := range []string{"HUB_URL", "TOKEN", "TOKEN_FILE"} {
		for _, n := range []string{name, "BESZEL_AGENT_" + name} {
			t.Setenv(n, "") // restores the original value after the test
			os.Unsetenv(n)
		}
	}

	// KEY containing only whitespace/comments parses to zero keys
	keys, err := agent.ParseKeys("  \n# just a comment\n\t\n")
	require.NoError(t, err)
	require.Empty(t, keys)
	assert.Error(t, checkKeysOrWebSocket(keys), "zero keys and no WebSocket config must fail")

	t.Setenv("BESZEL_AGENT_HUB_URL", "http://hub.example.com:8090")
	assert.NoError(t, checkKeysOrWebSocket(keys), "WebSocket-only setup must still start")
	os.Unsetenv("BESZEL_AGENT_HUB_URL")

	t.Setenv("TOKEN", "abc")
	assert.NoError(t, checkKeysOrWebSocket(keys))
	t.Setenv("TOKEN", "")

	keys, err = agent.ParseKeys("ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIJYNhT8ZIQpDqQyzz2bX8QPwATaUTFt+Fp7fA2lAvo0W")
	require.NoError(t, err)
	assert.NoError(t, checkKeysOrWebSocket(keys))
}

func TestEnvUsage(t *testing.T) {
	out := envUsage()
	for _, name := range []string{"KEY", "KEY_FILE", "HUB_URL", "TOKEN", "LISTEN", "BESZEL_AGENT_"} {
		assert.True(t, strings.Contains(out, name), name)
	}
}
