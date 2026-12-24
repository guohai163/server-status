package store

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"golang.org/x/sync/semaphore"
)

func TestPrimaryTrafficRefreshIsIndependentOfNodeReads(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var cache primaryTrafficCache
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		var calls atomic.Int64
		block := make(chan struct{})
		go cache.run(ctx, slog.New(slog.DiscardHandler), func(q context.Context, at time.Time) (map[trafficKey]PrimaryNetworkUsage, error) {
			attempt := calls.Add(1)
			switch attempt {
			case 1:
				select {
				case <-block:
				case <-q.Done():
					return nil, q.Err()
				}
			case 2:
				return nil, errors.New("failed aggregate")
			case 3:
				<-q.Done()
				return nil, q.Err()
			}
			v := attempt
			return map[trafficKey]PrimaryNetworkUsage{{"n", "eth"}: {AsOf: at, TodayBytes: &v}}, nil
		})
		read := func(want int64) {
			t.Helper()
			rows := []NodeSummary{{NodeID: "n", primaryInterfaceID: "eth", Status: "online"}}
			cache.attach(rows, time.Now())
			got := rows[0].PrimaryNetworkUsage
			if rows[0].Status != "online" || got == nil {
				t.Fatal("missing live status or configured interface")
			}
			if want == 0 {
				if !got.AsOf.IsZero() || got.TodayBytes != nil {
					t.Fatal("expected pending totals")
				}
			} else if got.TodayBytes == nil || *got.TodayBytes != want {
				t.Fatalf("expected snapshot %d, got %+v", want, got)
			}
		}
		synctest.Wait()
		time.Sleep(12 * time.Second)
		read(0)
		close(block)
		synctest.Wait()
		read(1)
		time.Sleep(trafficRefreshInterval)
		synctest.Wait()
		read(1)
		time.Sleep(trafficRefreshInterval)
		synctest.Wait()
		read(1)
		time.Sleep(trafficRefreshTimeout)
		synctest.Wait()
		read(0)
		if calls.Load() != 3 {
			t.Fatalf("unexpected refresh count %d", calls.Load())
		}
		time.Sleep(trafficRefreshInterval)
		synctest.Wait()
		read(4)
		stop()
		synctest.Wait()
		time.Sleep(2 * trafficRefreshInterval)
		if calls.Load() != 4 {
			t.Fatal("refresh outlived cancellation")
		}
	})
}

func TestPrimaryTrafficIdentityAndCalendar(t *testing.T) {
	start := time.Date(2026, 12, 24, 14, 0, 0, 0, time.UTC)
	zero := int64(0)
	for _, tc := range []struct {
		label   string
		at      time.Time
		delay   time.Duration
		id, nic string
		want    bool
	}{
		{"fresh zero", start, time.Minute, "a", "en0", true},
		{"expired", start, trafficMaxAge, "a", "en0", false},
		{"different interface", start, time.Second, "a", "en1", false},
		{"different node", start, time.Second, "b", "en0", false},
		{"Shanghai midnight", start.Add(2*time.Hour - time.Second), time.Second, "a", "en0", false},
		{"UTC raw rollover", start.Add(10*time.Hour - time.Second), time.Second, "a", "en0", false},
	} {
		t.Run(tc.label, func(t *testing.T) {
			var cache primaryTrafficCache
			cache.current.Store(&trafficSnapshot{tc.at, map[trafficKey]PrimaryNetworkUsage{
				{"a", "en0"}: {AsOf: tc.at, TodayBytes: &zero},
			}})
			nodes := []NodeSummary{{NodeID: tc.id, primaryInterfaceID: tc.nic}, {NodeID: "other"}}
			cache.attach(nodes, tc.at.Add(tc.delay))
			u := nodes[0].PrimaryNetworkUsage
			if u == nil || nodes[1].PrimaryNetworkUsage != nil {
				t.Fatal("incorrect interface presence")
			}
			b, err := json.Marshal(u)
			if err != nil || strings.Contains(string(b), "as_of") != tc.want || strings.Contains(string(b), `"today_bytes":0`) != tc.want || u.YesterdayBytes != nil {
				t.Fatalf("incorrect totals: %s", b)
			}
		})
	}
}

func TestPrimaryTrafficWaitsForPartitionMaintenance(t *testing.T) {
	s := &Store{partitionGate: semaphore.NewWeighted(1)}
	if err := s.partitionGate.Acquire(t.Context(), 1); err != nil {
		t.Fatal(err)
	}
	defer s.partitionGate.Release(1)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	if _, err := s.listPrimaryNetworkUsage(ctx, time.Now()); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected traffic wait to respect cancellation: %v", err)
	}
	if err := s.MaintainPartitions(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected maintenance wait to respect cancellation: %v", err)
	}
}

func TestPrimaryTrafficNoSamplesIsNotPending(t *testing.T) {
	now := time.Now()
	var cache primaryTrafficCache
	cache.current.Store(&trafficSnapshot{at: now, values: map[trafficKey]PrimaryNetworkUsage{
		{"a", "eth0"}: {AsOf: now},
	}})
	nodes := []NodeSummary{{NodeID: "a", primaryInterfaceID: "eth0"}}
	cache.attach(nodes, now)
	data, err := json.Marshal(nodes[0].PrimaryNetworkUsage)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	if len(fields) != 4 || fields["as_of"] == nil || fields["yesterday_bytes"] != nil || fields["today_bytes"] != nil || fields["month_to_date_bytes"] != nil {
		t.Fatalf("expected a timestamp and null totals, got %s", data)
	}
}
