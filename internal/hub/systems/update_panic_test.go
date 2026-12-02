//go:build testing

package systems

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A panic during update() is recovered and returned as an error so the
// caller's normal failure path (setDown) runs instead of crashing the hub.
func TestUpdateRecoversFromPanic(t *testing.T) {
	t.Setenv("DISABLE_SSH", "false")
	t.Setenv("BESZEL_HUB_DISABLE_SSH", "false")

	// A system without a manager panics with a nil dereference as soon as it
	// tries to set up the SSH fallback.
	sys := &System{Id: "panicsys", Status: up}

	var err error
	require.NotPanics(t, func() { err = sys.update() })
	require.Error(t, err)
	assert.Contains(t, err.Error(), "panic during system update")
	assert.False(t, sys.updating.Load(), "update guard must be released after a panic")

	// a second update must run again (not be skipped by a stuck guard)
	require.NotPanics(t, func() { err = sys.update() })
	assert.Error(t, err)
}

// Overlapping updates for the same system are skipped.
func TestUpdateSkipsWhenAlreadyRunning(t *testing.T) {
	sys := &System{Id: "busysys", Status: up}
	sys.updating.Store(true)
	assert.NoError(t, sys.update(), "overlapping update should be skipped without error")
	assert.True(t, sys.updating.Load(), "skipped update must not release the running update's guard")
}

// A panic inside the SSH operation goroutine is delivered as an error on the
// result channel so the caller doesn't hang or crash.
func TestRunWithTimeoutRecoversFromPanic(t *testing.T) {
	done := make(chan struct{})
	var (
		retry bool
		err   error
	)
	go func() {
		defer close(done)
		retry, err = runWithTimeout(5*time.Second, func() (bool, error) {
			var m map[string]int
			m["boom"] = 1 // nil map write panics
			return true, nil
		}, nil)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("runWithTimeout did not return after op panicked")
	}
	assert.False(t, retry)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "panic during ssh operation")
}
