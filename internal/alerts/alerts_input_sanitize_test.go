//go:build testing

package alerts

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTrimNonEmpty(t *testing.T) {
	assert.Equal(t, []string{"a@example.com", "b@example.com"},
		trimNonEmpty([]string{" a@example.com ", "", "   ", "\tb@example.com\n"}))
	assert.Empty(t, trimNonEmpty([]string{"", " "}))
	assert.Empty(t, trimNonEmpty(nil))
}

// URL parse errors must not echo the raw URL, which can contain webhook tokens.
func TestSendShoutrrrAlertParseErrorOmitsURL(t *testing.T) {
	am := &AlertManager{}
	const secret = "supersecrettoken"
	err := am.sendShoutrrrAlert("https://"+secret+"@exa mple.com/%zz", "t", "m", "", "", func(string, string) error {
		t.Fatal("send should not be called")
		return nil
	})
	require.Error(t, err)
	assert.Equal(t, "error parsing URL", err.Error())
	assert.NotContains(t, err.Error(), secret)
}
