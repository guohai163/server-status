package store

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

const dashboardRankingLimit = 5
const dashboardAlertPreviewLimit = 5

type DashboardOptions struct {
	Environment string
	Tag         string
}

type DashboardSummary struct {
	Monitored int `json:"monitored"`
	Normal    int `json:"normal"`
	Offline   int `json:"offline"`
	Alerting  int `json:"alerting"`
}

type DashboardFilters struct {
	Environments []string `json:"environments"`
	Tags         []string `json:"tags"`
}

type DashboardRankingEntry struct {
	NodeID           string  `json:"node_id"`
	Hostname         string  `json:"hostname"`
	DisplayName      string  `json:"display_name,omitempty"`
	Value            float64 `json:"value"`
	MountPoint       *string `json:"mount_point,omitempty"`
	AvailableBytes   *int64  `json:"available_bytes,omitempty"`
	MemoryUsedBytes  *int64  `json:"memory_used_bytes,omitempty"`
	MemoryTotalBytes *int64  `json:"memory_total_bytes,omitempty"`
}

type DashboardRanking struct {
	SampleCount int                     `json:"sample_count"`
	Entries     []DashboardRankingEntry `json:"entries"`
}

type Dashboard struct {
	GeneratedAt time.Time                   `json:"generated_at"`
	Summary     DashboardSummary            `json:"summary"`
	Filters     DashboardFilters            `json:"filters"`
	AlertTotal  int64                       `json:"alert_total"`
	Alerts      []AlertEvent                `json:"alerts"`
	Rankings    map[string]DashboardRanking `json:"rankings"`
}

func (store *Store) GetDashboard(ctx context.Context, options DashboardOptions) (Dashboard, error) {
	tx, err := store.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return Dashboard{}, fmt.Errorf("begin dashboard snapshot: %w", err)
	}
	defer tx.Rollback(ctx)

	var dashboard Dashboard
	if err := tx.QueryRow(ctx, dashboardFiltersSQL).Scan(&dashboard.GeneratedAt, &dashboard.Filters.Environments, &dashboard.Filters.Tags); err != nil {
		return Dashboard{}, fmt.Errorf("query dashboard filters: %w", err)
	}
	dashboard.GeneratedAt = dashboard.GeneratedAt.UTC()
	if err := dashboard.loadRankings(ctx, tx, options); err != nil {
		return Dashboard{}, err
	}
	if err := dashboard.loadAlerts(ctx, tx, options); err != nil {
		return Dashboard{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Dashboard{}, fmt.Errorf("commit dashboard snapshot: %w", err)
	}
	return dashboard, nil
}

func (dashboard *Dashboard) loadRankings(ctx context.Context, tx pgx.Tx, options DashboardOptions) error {
	latestBucket := dashboard.GeneratedAt.Truncate(time.Minute)
	firstBucket := latestBucket.Add(-4 * time.Minute)
	rows, err := tx.Query(ctx, dashboardMetricsSQL, options.Environment, options.Tag, firstBucket, latestBucket)
	if err != nil {
		return fmt.Errorf("query dashboard metrics: %w", err)
	}
	defer rows.Close()

	entries := map[string][]DashboardRankingEntry{
		"cpu": {}, "memory": {}, "filesystem": {},
		"network_tx": {}, "network_rx": {}, "disk_read": {}, "disk_write": {},
	}
	for rows.Next() {
		var (
			node                          DashboardRankingEntry
			status                        string
			alerting                      bool
			cpu, memory, filesystem       *float64
			diskRead, diskWrite, rx, tx   *float64
			memoryUsed, memoryTotal, free *int64
			mountPoint                    *string
		)
		if err := rows.Scan(
			&node.NodeID, &node.Hostname, &node.DisplayName, &status, &alerting,
			&cpu, &memory, &memoryUsed, &memoryTotal, &diskRead, &diskWrite,
			&rx, &tx, &filesystem, &mountPoint, &free,
		); err != nil {
			return fmt.Errorf("scan dashboard metrics: %w", err)
		}
		dashboard.Summary.Monitored++
		switch {
		case status == "offline":
			dashboard.Summary.Offline++
			continue
		case alerting:
			dashboard.Summary.Alerting++
		default:
			dashboard.Summary.Normal++
		}
		for key, value := range map[string]*float64{
			"cpu": cpu, "memory": memory, "filesystem": filesystem,
			"network_tx": tx, "network_rx": rx, "disk_read": diskRead, "disk_write": diskWrite,
		} {
			if value == nil {
				continue
			}
			entry := node
			entry.Value = *value
			switch key {
			case "memory":
				entry.MemoryUsedBytes, entry.MemoryTotalBytes = memoryUsed, memoryTotal
			case "filesystem":
				entry.MountPoint, entry.AvailableBytes = mountPoint, free
			}
			entries[key] = append(entries[key], entry)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate dashboard metrics: %w", err)
	}
	dashboard.Rankings = make(map[string]DashboardRanking, len(entries))
	for key, ranking := range entries {
		slices.SortFunc(ranking, func(a, b DashboardRankingEntry) int {
			if comparison := cmp.Compare(b.Value, a.Value); comparison != 0 {
				return comparison
			}
			return cmp.Compare(a.NodeID, b.NodeID)
		})
		dashboard.Rankings[key] = DashboardRanking{
			SampleCount: len(ranking),
			Entries:     ranking[:min(len(ranking), dashboardRankingLimit)],
		}
	}
	return nil
}

func (dashboard *Dashboard) loadAlerts(ctx context.Context, tx pgx.Tx, options DashboardOptions) error {
	rows, err := tx.Query(ctx, dashboardAlertsSQL, options.Environment, options.Tag, dashboardAlertPreviewLimit)
	if err != nil {
		return fmt.Errorf("query dashboard alerts: %w", err)
	}
	defer rows.Close()
	dashboard.Alerts = make([]AlertEvent, 0, dashboardAlertPreviewLimit)
	for rows.Next() {
		alert, err := scanAlertEvent(rows, dashboard.GeneratedAt, &dashboard.AlertTotal)
		if err != nil {
			return err
		}
		dashboard.Alerts = append(dashboard.Alerts, alert)
	}
	return rows.Err()
}

const dashboardFiltersSQL = `
	WITH monitored AS (
		SELECT NULLIF(node.labels->>'environment', '') AS environment, node.tags
		  FROM monitoring.nodes node
		  JOIN monitoring.node_current_metrics current_metric ON current_metric.node_id = node.id
		 WHERE node.disabled_at IS NULL
	)
	SELECT CURRENT_TIMESTAMP,
	       ARRAY(SELECT DISTINCT environment FROM monitored WHERE environment IS NOT NULL ORDER BY environment),
	       ARRAY(
	           SELECT min(tag) AS label
	             FROM monitored CROSS JOIN LATERAL unnest(tags) AS node_tag(tag)
	            GROUP BY lower(tag)
	            ORDER BY label
	       )
`

const dashboardScopeSQL = `
	status.latest_bucket_at IS NOT NULL AND status.status IN ('online', 'offline')
	AND ($1::text = '' OR node.labels->>'environment' = $1)
	AND ($2::text = '' OR EXISTS (
	    SELECT 1 FROM unnest(node.tags) AS node_tag(tag) WHERE lower(tag) = lower($2)
	))`

const dashboardMetricsSQL = `
	SELECT node.id::text, node.hostname, COALESCE(node.display_name, ''), status.status,
	       EXISTS (
	           SELECT 1 FROM monitoring.alert_events alert
	            WHERE alert.node_id = node.id AND alert.resolved_at IS NULL AND alert.category <> 'offline'
	       ),
	       recent.cpu, recent.memory_usage, recent.memory_used, recent.memory_total,
	       recent.disk_read, recent.disk_write, network.rx, network.tx,
	       filesystem_peak.used_percent, filesystem_peak.mount_point, filesystem_peak.available_bytes
	  FROM monitoring.v_node_status status
	  JOIN monitoring.nodes node ON node.id = status.node_id
	  LEFT JOIN LATERAL (
		SELECT avg(sample.cpu_usage_percent) AS cpu,
		       avg(sample.memory_used_bytes::double precision * 100 / NULLIF(sample.memory_total_bytes, 0)) AS memory_usage,
		       (array_agg(sample.memory_used_bytes ORDER BY sample.bucket_at DESC)
		            FILTER (WHERE sample.memory_total_bytes > 0))[1] AS memory_used,
		       (array_agg(sample.memory_total_bytes ORDER BY sample.bucket_at DESC)
		            FILTER (WHERE sample.memory_total_bytes > 0))[1] AS memory_total,
		       sum(sample.disk_read_bytes_delta) FILTER (WHERE sample.has_disk_counters)::double precision
		           / NULLIF(sum(sample.interval_seconds) FILTER (WHERE sample.has_disk_counters), 0) AS disk_read,
		       sum(sample.disk_write_bytes_delta) FILTER (WHERE sample.has_disk_counters)::double precision
		           / NULLIF(sum(sample.interval_seconds) FILTER (WHERE sample.has_disk_counters), 0) AS disk_write
		  FROM (
			SELECT sample.*,
			       (sample.disk_read_bytes_total > 0 OR sample.disk_write_bytes_total > 0
			         OR sample.disk_read_bytes_delta > 0 OR sample.disk_write_bytes_delta > 0) AS has_disk_counters
			  FROM monitoring.node_metric_samples sample
			 WHERE sample.node_id = node.id AND status.status = 'online'
			   AND sample.bucket_at BETWEEN $3 AND $4
		  ) sample
	  ) recent ON true
	  LEFT JOIN LATERAL (
		SELECT sum(sample.rx_bytes_delta)::double precision * 8 / NULLIF(sum(node_sample.interval_seconds), 0) AS rx,
		       sum(sample.tx_bytes_delta)::double precision * 8 / NULLIF(sum(node_sample.interval_seconds), 0) AS tx
		  FROM monitoring.node_network_preferences preference
		  JOIN monitoring.network_interfaces interface
		    ON interface.node_id = preference.node_id AND interface.id = preference.interface_id
		  JOIN monitoring.network_metric_samples sample
		    ON sample.node_id = preference.node_id AND sample.interface_id = preference.interface_id
		  JOIN monitoring.node_metric_samples node_sample
		    ON node_sample.node_id = sample.node_id AND node_sample.bucket_at = sample.bucket_at
		 WHERE preference.node_id = node.id AND status.status = 'online'
		   AND interface.removed_at IS NULL
		   AND sample.bucket_at BETWEEN $3 AND $4
	  ) network ON true
	  LEFT JOIN LATERAL (
		SELECT metric.used_percent::double precision, filesystem.mount_point, metric.available_bytes
		  FROM monitoring.filesystem_current_metrics metric
		  JOIN monitoring.filesystems filesystem
		    ON filesystem.node_id = metric.node_id AND filesystem.id = metric.filesystem_id
		 WHERE metric.node_id = node.id AND status.status = 'online'
		   AND metric.bucket_at = status.latest_bucket_at
		   AND metric.bucket_at BETWEEN $3 AND $4
		   AND filesystem.removed_at IS NULL AND metric.total_bytes > 0
		   AND ` + summarizedFilesystemPredicateSQL + `
		 ORDER BY metric.used_percent DESC, metric.available_bytes, filesystem.mount_point, filesystem.id
		 LIMIT 1
	  ) filesystem_peak ON true
	 WHERE ` + dashboardScopeSQL

const dashboardAlertsSQL = alertListColumnsSQL + `, count(*) OVER ()` + alertListFromSQL + `
	  JOIN monitoring.v_node_status status ON status.node_id = alert.node_id
	 WHERE alert.resolved_at IS NULL AND ` + dashboardScopeSQL + `
	 ORDER BY CASE alert.severity WHEN 'critical' THEN 0 ELSE 1 END, alert.opened_at, alert.id
	 LIMIT $3
`
