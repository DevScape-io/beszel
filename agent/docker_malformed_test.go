//go:build testing

package agent

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/henrygd/beszel/internal/entities/container"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFilterValidContainers(t *testing.T) {
	good := &container.ApiInfo{Id: "aaaaaaaaaaaa1111", Names: []string{"/good"}}
	list := []*container.ApiInfo{
		nil,
		{Id: "short", Names: []string{"/short-id"}},
		{Id: "bbbbbbbbbbbb2222"},
		{Id: "cccccccccccc3333", Names: []string{""}},
		good,
	}
	assert.Equal(t, []*container.ApiInfo{good}, filterValidContainers(list))
}

func TestGetDockerStatsSkipsMalformedContainers(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.EscapedPath()
		switch {
		case path == "/containers/json":
			fmt.Fprint(w, `[
				{"Id":"short","Names":["/bad-id"],"Image":"x","State":"running","Status":"Up"},
				{"Id":"dddddddddddd4444","Names":[],"Image":"x","State":"running","Status":"Up"},
				{"Id":"eeeeeeeeeeee5555","Image":"x","State":"running","Status":"Up"},
				{"Id":"ffffffffffff6666","Names":[""],"Image":"x","State":"running","Status":"Up"},
				{"Id":"aaaaaaaaaaaa1111","Names":["/ok"],"Image":"app:1","State":"running","Status":"Up 3 days","Labels":{"svc":"api"}}
			]`)
		case strings.HasPrefix(path, "/containers/") && strings.HasSuffix(path, "/stats"):
			fmt.Fprint(w, `{"memory_stats":{"usage":1048576}}`)
		default:
			t.Errorf("unexpected path: %s", path)
		}
	}))
	defer server.Close()

	for _, withTemplate := range []bool{false, true} {
		dm := newDockerManagerForVersionTest(server)
		dm.dockerVersionChecked = true
		dm.imageUpdatesDisabled = true
		if withTemplate {
			tmpl, err := parseContainerNameTemplate("svc")
			require.NoError(t, err)
			dm.nameTemplate = tmpl
		}
		var stats []*container.Stats
		require.NotPanics(t, func() {
			var err error
			stats, err = dm.getDockerStats(defaultCacheTimeMs)
			require.NoError(t, err)
		})
		require.Len(t, stats, 1)
		assert.Equal(t, "aaaaaaaaaaaa", stats[0].Id)
	}
}

func TestResolveContainerNamesSkipsNameless(t *testing.T) {
	tmpl, err := parseContainerNameTemplate("svc")
	require.NoError(t, err)
	ctrs := []*container.ApiInfo{{}, {Names: []string{""}}, {Names: []string{"/ok"}, Labels: map[string]string{"svc": "api"}}}
	require.NotPanics(t, func() {
		resolveContainerNames(ctrs, tmpl, func(string) bool { return false })
	})
	assert.Equal(t, "api", ctrs[2].DisplayName)
}
