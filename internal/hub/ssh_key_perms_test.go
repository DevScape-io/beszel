//go:build testing && !windows

package hub_test

import (
	"crypto/ed25519"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"

	beszelTests "github.com/henrygd/beszel/internal/tests"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"
)

func TestGetSSHKeyRestrictsExistingKeyPermissions(t *testing.T) {
	hub, _ := beszelTests.NewTestHub(t.TempDir())

	tests := []struct {
		name string
		mode os.FileMode
		want os.FileMode
	}{
		{"world readable key is restricted", 0o644, 0o600},
		{"group readable key is restricted", 0o640, 0o600},
		{"owner only key is left unchanged", 0o400, 0o400},
		{"0600 key is left unchanged", 0o600, 0o600},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tempDir := t.TempDir()
			_, privKey, err := ed25519.GenerateKey(nil)
			require.NoError(t, err)
			pemBlock, err := ssh.MarshalPrivateKey(privKey, "")
			require.NoError(t, err)

			keyPath := filepath.Join(tempDir, "id_ed25519")
			require.NoError(t, os.WriteFile(keyPath, pem.EncodeToMemory(pemBlock), 0o600))
			require.NoError(t, os.Chmod(keyPath, tt.mode))

			signer, err := hub.GetSSHKey(tempDir)
			require.NoError(t, err)
			assert.NotNil(t, signer)

			info, err := os.Stat(keyPath)
			require.NoError(t, err)
			assert.Equal(t, tt.want, info.Mode().Perm())
		})
	}
}
