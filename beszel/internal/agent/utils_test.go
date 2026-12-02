package agent

import "testing"

func TestSubtractOrZero(t *testing.T) {
	if got := subtractOrZero(10, 3); got != 7 {
		t.Fatalf("expected 7, got %d", got)
	}
	if got := subtractOrZero(3, 10); got != 0 {
		t.Fatalf("expected 0 on underflow, got %d", got)
	}
}
