//go:build testing

package alerts_test

import (
	"net/url"
	"strings"
	"testing"

	"github.com/henrygd/beszel/internal/alerts"
	beszelTests "github.com/henrygd/beszel/internal/tests"
	"github.com/nicholas-fedor/shoutrrr/pkg/services/chat/slack"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSendShoutrrrAlertNativeSlackURL(t *testing.T) {
	// Fake webhook assembled at runtime so secret scanners don't flag a literal.
	native := "https://hooks.slack.com/services/" + "T" + strings.Repeat("0", 8) + "/" + "B" + strings.Repeat("0", 8) + "/" + strings.Repeat("X", 24)
	hub, _ := beszelTests.GetHubWithUser(t)
	defer hub.Cleanup()
	am := alerts.NewTestAlertManagerWithoutWorker(hub)

	var gotURL, gotMsg string
	send := func(u, msg string) error { gotURL, gotMsg = u, msg; return nil }
	require.NoError(t, am.SendShoutrrrAlertWith(native, "CPU high", "CPU above 80%", "https://beszel.local/system/abc", "View <system>", send))

	u, err := url.Parse(gotURL)
	require.NoError(t, err)
	assert.Equal(t, "slack", u.Scheme)
	assert.Equal(t, "CPU high", u.Query().Get("title"))
	assert.True(t, strings.HasSuffix(gotMsg, "\n\n<https://beszel.local/system/abc|View &lt;system&gt;>"), gotMsg)
	assert.NotContains(t, gotMsg, "CPU high", "title goes in the title param, not the body")

	cfg := &slack.Config{}
	require.NoError(t, cfg.SetURL(u))
	assert.Equal(t, native, cfg.Token.WebhookURL())
}
