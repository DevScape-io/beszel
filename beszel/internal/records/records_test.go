package records

import (
	"testing"
)

func TestAverageSystemStatsDoesNotCarryOverValues(t *testing.T) {
	rm := &RecordManager{}
	records := RecordStats{
		{Stats: []byte(`{"cpu":10,"t":{"cpu0":50},"efs":{"sdb":{"d":100,"du":50}}}`)},
		{Stats: []byte(`{"cpu":20}`)},
		{Stats: []byte(`not json`)},
	}
	stats := rm.AverageSystemStats(records)
	if stats.Cpu != 15 {
		t.Fatalf("expected cpu average 15 (malformed record skipped), got %v", stats.Cpu)
	}
	// temps only exist in one record, so the average must be that record's value
	if got := stats.Temperatures["cpu0"]; got != 50 {
		t.Fatalf("expected temperature 50, got %v", got)
	}
	if fs := stats.ExtraFs["sdb"]; fs == nil || fs.DiskTotal != 50 {
		t.Fatalf("expected extra fs total averaged over all records (50), got %+v", fs)
	}
}

func TestAverageSystemStatsEmpty(t *testing.T) {
	rm := &RecordManager{}
	stats := rm.AverageSystemStats(RecordStats{{Stats: []byte(`bad`)}})
	if stats.Cpu != 0 {
		t.Fatalf("expected zero stats, got %+v", stats)
	}
}

func TestAverageContainerStatsSkipsMalformed(t *testing.T) {
	rm := &RecordManager{}
	records := RecordStats{
		{Stats: []byte(`[{"n":"web","c":10,"m":100}]`)},
		{Stats: []byte(`bad`)},
		{Stats: []byte(`[{"n":"web","c":20}]`)},
	}
	result := rm.AverageContainerStats(records)
	if len(result) != 1 {
		t.Fatalf("expected 1 container, got %d", len(result))
	}
	if result[0].Cpu != 15 || result[0].Mem != 50 {
		t.Fatalf("unexpected averages: %+v", result[0])
	}
}
