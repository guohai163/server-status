package store

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"
)

const (
	trafficRefreshInterval = time.Minute
	trafficRefreshTimeout  = 75 * time.Second
	trafficMaxAge          = 3 * time.Minute
)

type trafficKey struct{ nodeID, interfaceID string }

type trafficSnapshot struct {
	at     time.Time
	values map[trafficKey]PrimaryNetworkUsage
}

// One writer publishes complete, immutable snapshots. ListNodes never waits for
// historical traffic, even during a cold start or a failed database refresh.
type primaryTrafficCache struct {
	current atomic.Pointer[trafficSnapshot]
}

func (store *Store) RunPrimaryTrafficRefresh(ctx context.Context, logger *slog.Logger) {
	store.traffic.run(ctx, logger, store.listPrimaryNetworkUsage)
}

func (cache *primaryTrafficCache) run(ctx context.Context, logger *slog.Logger, load func(context.Context, time.Time) (map[trafficKey]PrimaryNetworkUsage, error)) {
	// Delay after each attempt so a slow refresh cannot pile up queries.
	for ctx.Err() == nil {
		at := time.Now()
		queryCtx, cancel := context.WithTimeout(ctx, trafficRefreshTimeout)
		values, err := load(queryCtx, at)
		cancel()
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			logger.Warn("primary traffic refresh failed", "error", err, "elapsed", time.Since(at))
		} else {
			cache.current.Store(&trafficSnapshot{at: at, values: values})
			logger.Info("primary traffic refreshed", "interfaces", len(values), "elapsed", time.Since(at))
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(trafficRefreshInterval):
		}
	}
}

func (cache *primaryTrafficCache) attach(nodes []NodeSummary, now time.Time) {
	snapshot := cache.current.Load()
	// Do not label yesterday's totals as today's, or cross the UTC raw-data boundary.
	valid := snapshot != nil && now.Sub(snapshot.at) < trafficMaxAge &&
		networkUsageDay(now).Equal(networkUsageDay(snapshot.at)) &&
		networkUsageRawStart(now).Equal(networkUsageRawStart(snapshot.at))
	for i := range nodes {
		node := &nodes[i]
		if node.primaryInterfaceID == "" {
			continue
		}
		// An empty usage object means "pending", distinct from an unconfigured
		// interface, a zero byte total, and a completed query with no samples.
		var usage PrimaryNetworkUsage
		if valid {
			usage = snapshot.values[trafficKey{node.NodeID, node.primaryInterfaceID}]
		}
		node.PrimaryNetworkUsage = &usage
	}
}
