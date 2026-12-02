//go:build testing

package alerts

import (
	"net/url"
	"strings"
	"testing"

	"github.com/nicholas-fedor/shoutrrr/pkg/services/chat/slack"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Fake webhook parts, assembled at runtime so the full URL never appears as a
// literal (secret scanners flag anything shaped like a real Slack webhook).
var (
	fakeTeam, fakeBot, fakeKey = "T" + strings.Repeat("0", 8), "B" + strings.Repeat("0", 8), strings.Repeat("X", 24)
	slackNative                = "https://hooks.slack.com/services/" + fakeTeam + "/" + fakeBot + "/" + fakeKey
	slackWant                  = "slack://hook:" + fakeTeam + "-" + fakeBot + "-" + fakeKey + "@webhook"
)

func TestNormalizeSlackWebhookURL(t *testing.T) {
	cases := []struct{ in, want string }{
		{slackNative, slackWant},
		{slackNative + "/", slackWant},
		{strings.Replace(slackNative, "https://hooks.slack.com", "HTTPS://HOOKS.SLACK.COM", 1), slackWant},
		{slackNative + "?botname=beszel&color=good", slackWant + "?botname=beszel&color=good"},
		// unchanged
		{slackWant, slackWant},
		{"http://hooks.slack.com/services/T0/B0/X0", "http://hooks.slack.com/services/T0/B0/X0"},
		{"https://hooks.slack.com/workflows/T0/A0/1/X0", "https://hooks.slack.com/workflows/T0/A0/1/X0"},
		{"https://hooks.slack.com/services/T0/B0", "https://hooks.slack.com/services/T0/B0"},
		{"https://evil.example/services/T0/B0/X0", "https://evil.example/services/T0/B0/X0"},
		{"generic://webhook.site/abc", "generic://webhook.site/abc"},
	}
	for _, c := range cases {
		assert.Equal(t, c.want, normalizeSlackWebhookURL(c.in), c.in)
	}
}

// The converted URL must be understood by Shoutrrr's Slack service as the same
// incoming webhook the user pasted.
func TestNormalizedSlackURLParsesToSameWebhook(t *testing.T) {
	u, err := url.Parse(normalizeSlackWebhookURL(slackNative))
	require.NoError(t, err)
	cfg := &slack.Config{}
	require.NoError(t, cfg.SetURL(u))
	assert.False(t, cfg.Token.IsAPIToken())
	assert.Equal(t, slackNative, cfg.Token.WebhookURL())
}
