package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/guohai/server-status/internal/report"
	"github.com/jackc/pgx/v5"
)

type NodeSummary struct {
	NodeID                string            `json:"node_id"`
	AgentID               string            `json:"agent_id"`
	Hostname              string            `json:"hostname"`
	DisplayName           string            `json:"display_name,omitempty"`
	OSName                string            `json:"os_name"`
	OSVersion             string            `json:"os_version,omitempty"`
	Architecture          string            `json:"architecture"`
	AgentVersion          string            `json:"agent_version"`
	Labels                map[string]string `json:"labels"`
	Tags                  []string          `json:"tags"`
	MachineType           string            `json:"machine_type,omitempty"`
	SystemModel           string            `json:"system_model,omitempty"`
	HasNVIDIAGPU          bool              `json:"has_nvidia_gpu"`
	LastSeenAt            time.Time         `json:"last_seen_at"`
	Status                string            `json:"status"`
	PrimaryIP             string            `json:"primary_ip,omitempty"`
	SecondsSinceLastSeen  int64             `json:"seconds_since_last_seen"`
	LatestBucketAt        *time.Time        `json:"latest_bucket_at,omitempty"`
	CPUUsagePercent       float64           `json:"cpu_usage_percent"`
	Load1                 float64           `json:"load_1"`
	Load5                 float64           `json:"load_5"`
	Load15                float64           `json:"load_15"`
	MemoryTotalBytes      int64             `json:"memory_total_bytes"`
	MemoryUsedBytes       int64             `json:"memory_used_bytes"`
	MemoryUsagePercent    float64           `json:"memory_usage_percent"`
	UptimeSeconds         int64             `json:"uptime_seconds"`
	CPUPackageCount       int               `json:"cpu_package_count"`
	CPUPhysicalCoreCount  int               `json:"cpu_physical_core_count"`
	CPULogicalThreadCount int               `json:"cpu_logical_thread_count"`
	CPUThreadsPerPackage  []int64           `json:"cpu_threads_per_package"`
	CPUModels             []string          `json:"cpu_models"`
	MemoryModuleCount     int               `json:"memory_module_count"`
	InventoryMemoryBytes  int64             `json:"inventory_memory_bytes"`
	MemoryModels          []string          `json:"memory_models"`
	DiskCount             int               `json:"disk_count"`
	DiskTotalBytes        int64             `json:"disk_total_bytes"`
	DiskModels            []string          `json:"disk_models"`
	DiskUsagePercent      float64           `json:"disk_usage_percent"`
	DiskReadBytesPerSec   float64           `json:"disk_read_bytes_per_second"`
	DiskWriteBytesPerSec  float64           `json:"disk_write_bytes_per_second"`
	NetworkRXBytesPerSec  float64           `json:"network_rx_bytes_per_second"`
	NetworkTXBytesPerSec  float64           `json:"network_tx_bytes_per_second"`

	primaryInterfaceID  string
	PrimaryNetworkUsage *PrimaryNetworkUsage `json:"primary_network_usage,omitempty"`
}

type FilesystemStatus struct {
	FilesystemID   string     `json:"filesystem_id"`
	DeviceName     string     `json:"device_name"`
	FilesystemType string     `json:"filesystem_type"`
	MountPoint     string     `json:"mount_point"`
	BucketAt       *time.Time `json:"bucket_at,omitempty"`
	TotalBytes     int64      `json:"total_bytes"`
	UsedBytes      int64      `json:"used_bytes"`
	AvailableBytes int64      `json:"available_bytes"`
	UsedPercent    float64    `json:"used_percent"`
}

type NetworkStatus struct {
	InterfaceID     string     `json:"interface_id"`
	Name            string     `json:"name"`
	IsPrimary       bool       `json:"is_primary"`
	MACAddress      string     `json:"mac_address,omitempty"`
	MTU             int        `json:"mtu"`
	LinkSpeedMbps   int        `json:"link_speed_mbps"`
	Addresses       []string   `json:"addresses"`
	BucketAt        *time.Time `json:"bucket_at,omitempty"`
	LinkUp          bool       `json:"link_up"`
	RXBytesTotal    int64      `json:"rx_bytes_total"`
	TXBytesTotal    int64      `json:"tx_bytes_total"`
	RXBitsPerSecond float64    `json:"rx_bits_per_second"`
	TXBitsPerSecond float64    `json:"tx_bits_per_second"`
}

type CPUHardware struct {
	PackageIndex     int     `json:"package_index"`
	Vendor           string  `json:"vendor,omitempty"`
	ModelName        string  `json:"model_name"`
	PhysicalCores    int     `json:"physical_cores"`
	LogicalThreads   int     `json:"logical_threads"`
	PerformanceCores int     `json:"performance_cores"`
	EfficiencyCores  int     `json:"efficiency_cores"`
	MaxFrequencyMHz  float64 `json:"max_frequency_mhz"`
}

type MemoryHardware struct {
	SlotName     string `json:"slot_name,omitempty"`
	Manufacturer string `json:"manufacturer,omitempty"`
	ModelName    string `json:"model_name,omitempty"`
	PartNumber   string `json:"part_number,omitempty"`
	SerialNumber string `json:"serial_number,omitempty"`
	MemoryType   string `json:"memory_type,omitempty"`
	SizeBytes    int64  `json:"size_bytes"`
	SpeedMTs     int    `json:"speed_mts"`
}

type BlockDeviceHardware struct {
	DeviceName               string     `json:"device_name"`
	DeviceKind               string     `json:"device_kind"`
	Vendor                   string     `json:"vendor,omitempty"`
	ModelName                string     `json:"model_name,omitempty"`
	SerialNumber             string     `json:"serial_number,omitempty"`
	WWN                      string     `json:"wwn,omitempty"`
	SizeBytes                int64      `json:"size_bytes"`
	Rotational               *bool      `json:"rotational,omitempty"`
	Protocol                 string     `json:"protocol,omitempty"`
	SMARTDeviceType          string     `json:"smart_device_type,omitempty"`
	RAIDPassthrough          bool       `json:"raid_passthrough"`
	HealthCollectedAt        *time.Time `json:"health_collected_at,omitempty"`
	SMARTAvailable           bool       `json:"smart_available"`
	SMARTEnabled             bool       `json:"smart_enabled"`
	SMARTStatus              string     `json:"smart_status,omitempty"`
	RiskLevel                string     `json:"risk_level,omitempty"`
	RiskReasons              []string   `json:"risk_reasons,omitempty"`
	TemperatureCelsius       *float64   `json:"temperature_celsius,omitempty"`
	PowerOnHours             *int64     `json:"power_on_hours,omitempty"`
	ErrorCount               *int64     `json:"error_count,omitempty"`
	ReadErrorRateNormalized  *int64     `json:"read_error_rate_normalized,omitempty"`
	ReadErrorRateRaw         *int64     `json:"read_error_rate_raw,omitempty"`
	ReallocatedSectors       *int64     `json:"reallocated_sectors,omitempty"`
	PendingSectors           *int64     `json:"pending_sectors,omitempty"`
	UncorrectableSectors     *int64     `json:"uncorrectable_sectors,omitempty"`
	SCSIGrownDefects         *int64     `json:"scsi_grown_defects,omitempty"`
	SCSIECCCorrected         *int64     `json:"scsi_ecc_corrected,omitempty"`
	SCSIECCCorrectedDelta    *int64     `json:"scsi_ecc_corrected_delta,omitempty"`
	SCSINonMediumErrors      *int64     `json:"scsi_non_medium_errors,omitempty"`
	SCSINonMediumErrorsDelta *int64     `json:"scsi_non_medium_errors_delta,omitempty"`
	HostWritesBytes          *int64     `json:"host_writes_bytes,omitempty"`
	PercentageUsed           *float64   `json:"percentage_used,omitempty"`
}

type RAIDControllerStatus struct {
	ControllerID       int                       `json:"controller_id"`
	Model              string                    `json:"model"`
	State              string                    `json:"state"`
	PhysicalDriveCount int                       `json:"physical_drive_count"`
	DriveGroupCount    int                       `json:"drive_group_count"`
	VirtualDriveCount  int                       `json:"virtual_drive_count"`
	CollectedAt        time.Time                 `json:"collected_at"`
	VirtualDrives      []RAIDVirtualDriveStatus  `json:"virtual_drives"`
	PhysicalDrives     []RAIDPhysicalDriveStatus `json:"physical_drives"`
}

type RAIDVirtualDriveStatus struct {
	DriveGroupID   int    `json:"drive_group_id"`
	VirtualDriveID int    `json:"virtual_drive_id"`
	RAIDLevel      string `json:"raid_level"`
	State          string `json:"state"`
	Access         string `json:"access,omitempty"`
	Consistency    string `json:"consistency,omitempty"`
	Cache          string `json:"cache,omitempty"`
	SizeBytes      int64  `json:"size_bytes"`
	Name           string `json:"name,omitempty"`
}

type RAIDPhysicalDriveStatus struct {
	EnclosureID       *int     `json:"enclosure_id,omitempty"`
	Slot              int      `json:"slot"`
	DeviceID          int      `json:"device_id"`
	State             string   `json:"state"`
	DriveGroupID      *int     `json:"drive_group_id,omitempty"`
	SizeBytes         int64    `json:"size_bytes"`
	Interface         string   `json:"interface"`
	MediaType         string   `json:"media_type"`
	SectorSizeBytes   int64    `json:"sector_size_bytes,omitempty"`
	Model             string   `json:"model"`
	Spun              string   `json:"spun,omitempty"`
	DriveType         string   `json:"drive_type,omitempty"`
	RebuildProgress   *float64 `json:"rebuild_progress,omitempty"`
	RebuildStatus     string   `json:"rebuild_status,omitempty"`
	EstimatedTimeLeft string   `json:"estimated_time_left,omitempty"`
}

type TemperatureStatus struct {
	Key                string    `json:"key"`
	Component          string    `json:"component"`
	Label              string    `json:"label"`
	BucketAt           time.Time `json:"bucket_at"`
	TemperatureCelsius float64   `json:"temperature_celsius"`
	HighCelsius        *float64  `json:"high_celsius,omitempty"`
	CriticalCelsius    *float64  `json:"critical_celsius,omitempty"`
}

type HardwareSensorStatus struct {
	Key           string    `json:"key"`
	SensorType    string    `json:"sensor_type"`
	Label         string    `json:"label"`
	BucketAt      time.Time `json:"bucket_at"`
	Value         float64   `json:"value"`
	MinValue      *float64  `json:"min_value,omitempty"`
	MaxValue      *float64  `json:"max_value,omitempty"`
	CriticalValue *float64  `json:"critical_value,omitempty"`
	Alarm         bool      `json:"alarm"`
	Fault         bool      `json:"fault"`
}

type GPUStatus struct {
	GPUDeviceID        string     `json:"gpu_device_id"`
	Index              int        `json:"index"`
	UUID               string     `json:"uuid"`
	ModelName          string     `json:"model_name"`
	BucketAt           *time.Time `json:"bucket_at,omitempty"`
	UtilizationPercent float64    `json:"utilization_percent"`
	MemoryTotalBytes   int64      `json:"memory_total_bytes"`
	MemoryUsedBytes    int64      `json:"memory_used_bytes"`
	MemoryUsagePercent float64    `json:"memory_usage_percent"`
}

type KVMVirtualMachine struct {
	UUID         string `json:"uuid"`
	Name         string `json:"name"`
	State        string `json:"state"`
	VCPUs        int    `json:"vcpus"`
	MemoryBytes  int64  `json:"memory_bytes"`
	DiskBytes    int64  `json:"disk_bytes"`
	OSName       string `json:"os_name,omitempty"`
	OSType       string `json:"os_type,omitempty"`
	Architecture string `json:"architecture,omitempty"`
	MachineType  string `json:"machine_type,omitempty"`
}

type NodeDetail struct {
	Node               NodeSummary            `json:"node"`
	CPUPackages        []CPUHardware          `json:"cpu_packages"`
	MemoryModules      []MemoryHardware       `json:"memory_modules"`
	BlockDevices       []BlockDeviceHardware  `json:"block_devices"`
	RAIDControllers    []RAIDControllerStatus `json:"raid_controllers"`
	Temperatures       []TemperatureStatus    `json:"temperatures"`
	HardwareSensors    []HardwareSensorStatus `json:"hardware_sensors"`
	GPUs               []GPUStatus            `json:"gpus"`
	KVMVirtualMachines []KVMVirtualMachine    `json:"kvm_virtual_machines"`
	Filesystems        []FilesystemStatus     `json:"filesystems"`
	Network            []NetworkStatus        `json:"network"`
	ResourceRankings   *ResourceRankings      `json:"resource_rankings,omitempty"`
}

type ResourceRankings struct {
	CollectedAt time.Time `json:"collected_at"`
	report.ResourceRankings
}

type HistoryPoint struct {
	BucketAt                time.Time `json:"bucket_at"`
	CPUUsagePercent         float64   `json:"cpu_usage_percent"`
	MemoryUsagePercent      float64   `json:"memory_usage_percent"`
	DiskUsagePercent        float64   `json:"disk_usage_percent"`
	DiskReadBytesPerSecond  float64   `json:"disk_read_bytes_per_second"`
	DiskWriteBytesPerSecond float64   `json:"disk_write_bytes_per_second"`
	NetworkRXBytesPerSecond float64   `json:"network_rx_bytes_per_second"`
	NetworkTXBytesPerSecond float64   `json:"network_tx_bytes_per_second"`
}

type GPUHistoryPoint struct {
	BucketAt           time.Time `json:"bucket_at"`
	UtilizationPercent float64   `json:"utilization_percent"`
	MemoryUsagePercent float64   `json:"memory_usage_percent"`
}

type GPUHistorySeries struct {
	GPUDeviceID string            `json:"gpu_device_id"`
	Index       int               `json:"index"`
	UUID        string            `json:"uuid"`
	ModelName   string            `json:"model_name"`
	Points      []GPUHistoryPoint `json:"points"`
}

type NodeHistory struct {
	NodeID     string             `json:"node_id"`
	Range      string             `json:"range"`
	Resolution string             `json:"resolution"`
	Points     []HistoryPoint     `json:"points"`
	GPUs       []GPUHistorySeries `json:"gpus"`
}

func (store *Store) ListNodes(ctx context.Context) ([]NodeSummary, error) {
	rows, err := store.pool.Query(ctx, nodeSummarySQL+nodeListNetworkUsageSQL+nodeListOrderSQL)
	if err != nil {
		return nil, fmt.Errorf("query nodes: %w", err)
	}
	defer rows.Close()
	result := make([]NodeSummary, 0)
	for rows.Next() {
		item, err := scanNodeSummary(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate nodes: %w", err)
	}
	store.traffic.attach(result, time.Now())
	return result, nil
}

func (store *Store) GetNode(ctx context.Context, nodeID string) (NodeDetail, error) {
	row := store.pool.QueryRow(ctx, nodeSummarySQL+nodeDetailNetworkUsageSQL+` WHERE status.node_id = $1::uuid`, nodeID)
	summary, err := scanNodeSummary(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return NodeDetail{}, ErrNotFound
	}
	if err != nil {
		return NodeDetail{}, err
	}
	filesystems, err := store.listFilesystems(ctx, nodeID)
	if err != nil {
		return NodeDetail{}, err
	}
	network, err := store.listNetwork(ctx, nodeID)
	if err != nil {
		return NodeDetail{}, err
	}
	cpuPackages, err := store.listCPUPackages(ctx, nodeID)
	if err != nil {
		return NodeDetail{}, err
	}
	memoryModules, err := store.listMemoryModules(ctx, nodeID)
	if err != nil {
		return NodeDetail{}, err
	}
	blockDevices, err := store.listBlockDevices(ctx, nodeID)
	if err != nil {
		return NodeDetail{}, err
	}
	raidControllers, err := store.listRAIDControllers(ctx, nodeID)
	if err != nil {
		return NodeDetail{}, err
	}
	gpus, err := store.listGPUs(ctx, nodeID)
	if err != nil {
		return NodeDetail{}, err
	}
	kvmVirtualMachines, err := store.listKVMVirtualMachines(ctx, nodeID)
	if err != nil {
		return NodeDetail{}, err
	}
	temperatures, err := store.listTemperatures(ctx, nodeID)
	if err != nil {
		return NodeDetail{}, err
	}
	hardwareSensors := make([]HardwareSensorStatus, 0)
	if summary.MachineType == "physical" {
		hardwareSensors, err = store.listHardwareSensors(ctx, nodeID)
		if err != nil {
			return NodeDetail{}, err
		}
	}
	rankings := new(ResourceRankings)
	err = store.pool.QueryRow(ctx, `
		SELECT collected_at, rankings
		  FROM monitoring.node_resource_rankings
		 WHERE node_id = $1::uuid AND rankings IS NOT NULL
	`, nodeID).Scan(&rankings.CollectedAt, &rankings.ResourceRankings)
	if errors.Is(err, pgx.ErrNoRows) {
		rankings = nil
	} else if err != nil {
		return NodeDetail{}, fmt.Errorf("get resource rankings: %w", err)
	}
	return NodeDetail{
		Node: summary, CPUPackages: cpuPackages, MemoryModules: memoryModules,
		BlockDevices: blockDevices, RAIDControllers: raidControllers, Temperatures: temperatures,
		HardwareSensors: hardwareSensors, GPUs: gpus, KVMVirtualMachines: kvmVirtualMachines,
		Filesystems: filesystems, Network: network, ResourceRankings: rankings,
	}, nil
}

func (store *Store) listKVMVirtualMachines(ctx context.Context, nodeID string) ([]KVMVirtualMachine, error) {
	rows, err := store.pool.Query(ctx, kvmVirtualMachineDetailSQL, nodeID)
	if err != nil {
		return nil, fmt.Errorf("query KVM virtual machines: %w", err)
	}
	defer rows.Close()
	result := make([]KVMVirtualMachine, 0)
	for rows.Next() {
		var item KVMVirtualMachine
		if err := rows.Scan(&item.UUID, &item.Name, &item.State, &item.VCPUs,
			&item.MemoryBytes, &item.DiskBytes, &item.OSName, &item.OSType,
			&item.Architecture, &item.MachineType); err != nil {
			return nil, fmt.Errorf("scan KVM virtual machine: %w", err)
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

const kvmVirtualMachineDetailSQL = `
	SELECT domain_uuid, name, state, vcpu_count, memory_bytes, disk_bytes,
	       COALESCE(os_name, ''), COALESCE(os_type, ''),
	       COALESCE(architecture, ''), COALESCE(machine_type, '')
	  FROM monitoring.kvm_virtual_machines
	 WHERE node_id = $1::uuid AND removed_at IS NULL
	 ORDER BY name, domain_uuid
`

const nodeListOrderSQL = `
	 ORDER BY CASE WHEN primary_address.is_preferred THEN primary_address.sort_address
	               ELSE COALESCE(NULLIF(status.labels->>'` + primaryIPLabelKey + `', '')::inet, primary_address.sort_address)
	          END NULLS LAST,
	          status.hostname`

const writableFilesystemPredicateSQL = `NOT (filesystem.mount_options && ARRAY['ro', 'read-only']::text[])`

const summarizedFilesystemPredicateSQL = writableFilesystemPredicateSQL + `
		   AND lower(filesystem.filesystem_type) NOT IN (
		       'autofs', 'binfmt_misc', 'bpf', 'cgroup', 'cgroup2', 'configfs',
		       'debugfs', 'devpts', 'devtmpfs', 'efivarfs', 'fusectl',
		       'hugetlbfs', 'mqueue', 'proc', 'pstore', 'ramfs', 'rpc_pipefs',
		       'securityfs', 'squashfs', 'sysfs', 'tmpfs', 'tracefs'
		   )
		   AND filesystem.device_name !~ '^/dev/loop[0-9]+$'
		   AND filesystem.mount_point <> '/snap'
		   AND filesystem.mount_point NOT LIKE '/snap/%'`

const nodeSummarySQL = `
	SELECT
		status.node_id::text,
		status.agent_id::text,
		status.hostname,
		COALESCE(status.display_name, ''),
		status.os_name,
		COALESCE(status.os_version, ''),
		status.architecture,
		status.agent_version,
		status.labels,
		node.tags,
		COALESCE(status.labels->>'server_status.machine_type', ''),
		COALESCE(status.labels->>'server_status.system_model', ''),
		EXISTS (
			SELECT 1 FROM monitoring.gpu_devices gpu
			 WHERE gpu.node_id = status.node_id AND gpu.removed_at IS NULL
		),
		status.last_seen_at,
		status.status,
		COALESCE(CASE WHEN primary_address.is_preferred THEN primary_address.address END,
		         NULLIF(status.labels->>'server_status.primary_ip', ''), primary_address.address, ''),
		status.seconds_since_last_seen,
		status.latest_bucket_at,
		COALESCE(status.cpu_usage_percent, 0)::double precision,
		COALESCE(status.load_1, 0)::double precision,
		COALESCE(status.load_5, 0)::double precision,
		COALESCE(status.load_15, 0)::double precision,
		COALESCE(status.memory_total_bytes, 0),
		COALESCE(status.memory_used_bytes, 0),
		COALESCE(status.memory_usage_percent, 0)::double precision,
		COALESCE(status.uptime_seconds, 0),
		hardware.cpu_package_count,
		hardware.cpu_physical_core_count,
		hardware.cpu_logical_thread_count,
		COALESCE(cpu_detail.threads_per_package, ARRAY[]::bigint[]),
		COALESCE(hardware.cpu_models, ARRAY[]::text[]),
		hardware.memory_module_count,
		hardware.memory_total_bytes,
		COALESCE(hardware.memory_models, ARRAY[]::text[]),
		hardware.disk_count,
		COALESCE(NULLIF(filesystem_summary.total_bytes, 0), hardware.disk_total_bytes),
		COALESCE(hardware.disk_models, ARRAY[]::text[]),
		COALESCE(
		    CASE WHEN filesystem_summary.total_bytes > 0
		         THEN filesystem_summary.used_bytes::numeric * 100 / filesystem_summary.total_bytes
		    END,
		    0
		)::double precision,
		COALESCE(current_metric.disk_read_bytes_per_second, 0)::double precision,
		COALESCE(current_metric.disk_write_bytes_per_second, 0)::double precision,
		COALESCE(network_usage.rx_bytes_per_second, 0)::double precision,
		COALESCE(network_usage.tx_bytes_per_second, 0)::double precision,
		COALESCE(preferred_interface.id::text, '')
	  FROM monitoring.v_node_status status
	  JOIN monitoring.nodes node ON node.id = status.node_id
	  JOIN monitoring.v_node_hardware_summary hardware ON hardware.node_id = status.node_id
	  LEFT JOIN LATERAL (
		SELECT array_agg(cpu.logical_threads::bigint ORDER BY cpu.package_index, cpu.id) AS threads_per_package
		  FROM monitoring.cpu_packages cpu
		 WHERE cpu.node_id = status.node_id AND cpu.removed_at IS NULL
	  ) cpu_detail ON true
	  LEFT JOIN monitoring.node_current_metrics current_metric ON current_metric.node_id = status.node_id
	  LEFT JOIN monitoring.node_network_preferences network_preference
	    ON network_preference.node_id = status.node_id
	  LEFT JOIN monitoring.network_interfaces preferred_interface
	    ON preferred_interface.id = network_preference.interface_id
	   AND preferred_interface.node_id = network_preference.node_id
	   AND preferred_interface.removed_at IS NULL
	  LEFT JOIN LATERAL (
		SELECT host(network_address.address)::text AS address,
		       network_address.address AS sort_address,
		       network_interface.id = network_preference.interface_id AS is_preferred
		  FROM monitoring.network_addresses network_address
		  JOIN monitoring.network_interfaces network_interface
		    ON network_interface.node_id = network_address.node_id
		   AND network_interface.id = network_address.interface_id
		 WHERE network_address.node_id = status.node_id
		   AND network_address.removed_at IS NULL
		   AND network_interface.removed_at IS NULL
		 ORDER BY CASE WHEN network_interface.id = network_preference.interface_id THEN 0 ELSE 1 END,
		          CASE network_address.address_scope WHEN 'global' THEN 0 WHEN 'private' THEN 1 WHEN 'link' THEN 2 ELSE 3 END,
		          family(network_address.address), network_address.address
		 LIMIT 1
	  ) primary_address ON true
	  LEFT JOIN LATERAL (
		SELECT sum(selected_filesystem.total_bytes)::bigint AS total_bytes,
		       sum(selected_filesystem.used_bytes)::bigint AS used_bytes
		  FROM (
			SELECT DISTINCT ON (
			       COALESCE(NULLIF(filesystem.filesystem_uuid, ''), filesystem.device_name)
			       )
			       filesystem_metric.total_bytes,
			       filesystem_metric.used_bytes,
			       filesystem.mount_point
			  FROM monitoring.filesystem_current_metrics filesystem_metric
			  JOIN monitoring.filesystems filesystem
			    ON filesystem.node_id = filesystem_metric.node_id
			   AND filesystem.id = filesystem_metric.filesystem_id
			 WHERE filesystem_metric.node_id = status.node_id
			   AND filesystem.removed_at IS NULL
			   AND filesystem_metric.total_bytes > 0
			   AND ` + summarizedFilesystemPredicateSQL + `
			 ORDER BY COALESCE(NULLIF(filesystem.filesystem_uuid, ''), filesystem.device_name),
			          CASE WHEN filesystem.mount_point = '/' THEN 0 ELSE 1 END,
			          length(filesystem.mount_point),
			          filesystem.mount_point
		  ) selected_filesystem
	  ) filesystem_summary ON true
`

const nodeListNetworkUsageSQL = `
	  LEFT JOIN (
		SELECT node_id, sum(rx_bits_per_second) / 8 AS rx_bytes_per_second,
		       sum(tx_bits_per_second) / 8 AS tx_bytes_per_second
		  FROM monitoring.network_current_metrics
		 GROUP BY node_id
	  ) network_usage ON network_usage.node_id = status.node_id
`

const nodeDetailNetworkUsageSQL = `
	  LEFT JOIN LATERAL (
		SELECT sum(rx_bits_per_second) / 8 AS rx_bytes_per_second,
		       sum(tx_bits_per_second) / 8 AS tx_bytes_per_second
		  FROM monitoring.network_current_metrics
		 WHERE node_id = status.node_id
	  ) network_usage ON true
`

type scanner interface {
	Scan(dest ...any) error
}

func scanNodeSummary(row scanner) (NodeSummary, error) {
	var item NodeSummary
	var labelsJSON []byte
	err := row.Scan(
		&item.NodeID, &item.AgentID, &item.Hostname, &item.DisplayName,
		&item.OSName, &item.OSVersion, &item.Architecture, &item.AgentVersion,
		&labelsJSON, &item.Tags, &item.MachineType, &item.SystemModel, &item.HasNVIDIAGPU,
		&item.LastSeenAt, &item.Status, &item.PrimaryIP, &item.SecondsSinceLastSeen,
		&item.LatestBucketAt, &item.CPUUsagePercent, &item.Load1, &item.Load5, &item.Load15,
		&item.MemoryTotalBytes, &item.MemoryUsedBytes, &item.MemoryUsagePercent, &item.UptimeSeconds,
		&item.CPUPackageCount, &item.CPUPhysicalCoreCount, &item.CPULogicalThreadCount,
		&item.CPUThreadsPerPackage, &item.CPUModels,
		&item.MemoryModuleCount, &item.InventoryMemoryBytes, &item.MemoryModels,
		&item.DiskCount, &item.DiskTotalBytes, &item.DiskModels,
		&item.DiskUsagePercent, &item.DiskReadBytesPerSec, &item.DiskWriteBytesPerSec,
		&item.NetworkRXBytesPerSec, &item.NetworkTXBytesPerSec, &item.primaryInterfaceID,
	)
	if err != nil {
		return NodeSummary{}, fmt.Errorf("scan node summary: %w", err)
	}
	if err := json.Unmarshal(labelsJSON, &item.Labels); err != nil {
		return NodeSummary{}, fmt.Errorf("decode node labels: %w", err)
	}
	normalizeNodeSummary(&item)
	return item, nil
}

func normalizeNodeSummary(item *NodeSummary) {
	if item.Tags == nil {
		item.Tags = []string{}
	}
	if item.LatestBucketAt == nil && item.Status != "disabled" {
		item.Status = "pending"
	}
}

func (store *Store) UpdateNodeTags(ctx context.Context, nodeID string, tags []string) error {
	command, err := store.pool.Exec(ctx, `
		UPDATE monitoring.nodes
		   SET tags = $2::text[], updated_at = CURRENT_TIMESTAMP
		 WHERE id = $1::uuid
	`, nodeID, tags)
	if err != nil {
		return fmt.Errorf("update node tags: %w", err)
	}
	if command.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (store *Store) listFilesystems(ctx context.Context, nodeID string) ([]FilesystemStatus, error) {
	rows, err := store.pool.Query(ctx, `
		SELECT filesystem_id::text, device_name, filesystem_type, mount_point, bucket_at,
		       COALESCE(total_bytes, 0), COALESCE(used_bytes, 0), COALESCE(available_bytes, 0),
		       COALESCE(used_percent, 0)::double precision
		  FROM monitoring.v_filesystem_status
		 WHERE node_id = $1::uuid
		 ORDER BY mount_point
	`, nodeID)
	if err != nil {
		return nil, fmt.Errorf("query filesystem status: %w", err)
	}
	defer rows.Close()
	result := make([]FilesystemStatus, 0)
	for rows.Next() {
		var item FilesystemStatus
		if err := rows.Scan(&item.FilesystemID, &item.DeviceName, &item.FilesystemType, &item.MountPoint, &item.BucketAt, &item.TotalBytes, &item.UsedBytes, &item.AvailableBytes, &item.UsedPercent); err != nil {
			return nil, fmt.Errorf("scan filesystem status: %w", err)
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (store *Store) listNetwork(ctx context.Context, nodeID string) ([]NetworkStatus, error) {
	rows, err := store.pool.Query(ctx, `
		SELECT network.interface_id::text, network.interface_name,
		       COALESCE(preference.interface_id = network.interface_id, false),
		       COALESCE(network.mac_address::text, ''),
		       COALESCE(network.mtu, 0), COALESCE(network.link_speed_mbps, 0), COALESCE(network.addresses, ARRAY[]::text[]),
		       network.bucket_at, COALESCE(network.link_up, false), COALESCE(network.rx_bytes_total, 0), COALESCE(network.tx_bytes_total, 0),
		       COALESCE(network.rx_bits_per_second, 0)::double precision,
		       COALESCE(network.tx_bits_per_second, 0)::double precision
		  FROM monitoring.v_network_status network
		  LEFT JOIN monitoring.node_network_preferences preference
		    ON preference.node_id = network.node_id
		 WHERE network.node_id = $1::uuid
		 ORDER BY network.interface_name
	`, nodeID)
	if err != nil {
		return nil, fmt.Errorf("query network status: %w", err)
	}
	defer rows.Close()
	result := make([]NetworkStatus, 0)
	for rows.Next() {
		var item NetworkStatus
		if err := rows.Scan(&item.InterfaceID, &item.Name, &item.IsPrimary, &item.MACAddress, &item.MTU, &item.LinkSpeedMbps, &item.Addresses, &item.BucketAt, &item.LinkUp, &item.RXBytesTotal, &item.TXBytesTotal, &item.RXBitsPerSecond, &item.TXBitsPerSecond); err != nil {
			return nil, fmt.Errorf("scan network status: %w", err)
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

// SetPrimaryNetworkInterface stores the active interface whose address should identify and order a node on the dashboard.
func (store *Store) SetPrimaryNetworkInterface(ctx context.Context, nodeID, interfaceID string) error {
	command, err := store.pool.Exec(ctx, `
		INSERT INTO monitoring.node_network_preferences (node_id, interface_id)
		SELECT network_interface.node_id, network_interface.id
		  FROM monitoring.network_interfaces network_interface
		 WHERE network_interface.node_id = $1::uuid
		   AND network_interface.id = $2::uuid
		   AND network_interface.removed_at IS NULL
		ON CONFLICT (node_id) DO UPDATE SET
			interface_id = EXCLUDED.interface_id,
			updated_at = CURRENT_TIMESTAMP
	`, nodeID, interfaceID)
	if err != nil {
		return fmt.Errorf("set primary network interface: %w", err)
	}
	if command.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (store *Store) listCPUPackages(ctx context.Context, nodeID string) ([]CPUHardware, error) {
	rows, err := store.pool.Query(ctx, `
		SELECT package_index, COALESCE(vendor, ''), model_name, physical_cores,
		       logical_threads, performance_cores, efficiency_cores,
		       COALESCE(max_frequency_mhz, 0)::double precision
		  FROM monitoring.cpu_packages
		 WHERE node_id = $1::uuid AND removed_at IS NULL
		 ORDER BY package_index
	`, nodeID)
	if err != nil {
		return nil, fmt.Errorf("query CPU packages: %w", err)
	}
	defer rows.Close()
	result := make([]CPUHardware, 0)
	for rows.Next() {
		var item CPUHardware
		if err := rows.Scan(&item.PackageIndex, &item.Vendor, &item.ModelName, &item.PhysicalCores,
			&item.LogicalThreads, &item.PerformanceCores, &item.EfficiencyCores, &item.MaxFrequencyMHz); err != nil {
			return nil, fmt.Errorf("scan CPU package: %w", err)
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (store *Store) listMemoryModules(ctx context.Context, nodeID string) ([]MemoryHardware, error) {
	rows, err := store.pool.Query(ctx, `
		SELECT COALESCE(slot_name, ''), COALESCE(manufacturer, ''), COALESCE(model_name, ''),
		       COALESCE(part_number, ''), COALESCE(serial_number, ''), COALESCE(memory_type, ''),
		       size_bytes, COALESCE(speed_mts, 0)
		  FROM monitoring.memory_modules
		 WHERE node_id = $1::uuid AND removed_at IS NULL
		 ORDER BY slot_name NULLS LAST, id
	`, nodeID)
	if err != nil {
		return nil, fmt.Errorf("query memory modules: %w", err)
	}
	defer rows.Close()
	result := make([]MemoryHardware, 0)
	for rows.Next() {
		var item MemoryHardware
		if err := rows.Scan(&item.SlotName, &item.Manufacturer, &item.ModelName, &item.PartNumber, &item.SerialNumber, &item.MemoryType, &item.SizeBytes, &item.SpeedMTs); err != nil {
			return nil, fmt.Errorf("scan memory module: %w", err)
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (store *Store) listBlockDevices(ctx context.Context, nodeID string) ([]BlockDeviceHardware, error) {
	rows, err := store.pool.Query(ctx, blockDeviceDetailSQL, nodeID)
	if err != nil {
		return nil, fmt.Errorf("query block devices: %w", err)
	}
	defer rows.Close()
	result := make([]BlockDeviceHardware, 0)
	for rows.Next() {
		var item BlockDeviceHardware
		if err := rows.Scan(
			&item.DeviceName, &item.DeviceKind, &item.Vendor, &item.ModelName,
			&item.SerialNumber, &item.WWN, &item.SizeBytes, &item.Rotational,
			&item.Protocol, &item.SMARTDeviceType, &item.RAIDPassthrough,
			&item.HealthCollectedAt, &item.SMARTAvailable, &item.SMARTEnabled,
			&item.SMARTStatus, &item.RiskLevel, &item.RiskReasons, &item.TemperatureCelsius,
			&item.PowerOnHours, &item.ErrorCount, &item.ReadErrorRateNormalized,
			&item.ReadErrorRateRaw, &item.ReallocatedSectors, &item.PendingSectors,
			&item.UncorrectableSectors, &item.SCSIGrownDefects, &item.SCSIECCCorrected,
			&item.SCSIECCCorrectedDelta, &item.SCSINonMediumErrors,
			&item.SCSINonMediumErrorsDelta, &item.HostWritesBytes, &item.PercentageUsed,
		); err != nil {
			return nil, fmt.Errorf("scan block device: %w", err)
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

const blockDeviceDetailSQL = `
		SELECT device_name, device_kind, COALESCE(vendor, ''), COALESCE(model_name, ''),
		       COALESCE(serial_number, ''), COALESCE(wwn, ''), size_bytes, rotational,
		       COALESCE(device.protocol, ''), COALESCE(device.smart_device_type, ''), device.raid_passthrough,
		       health.bucket_at, COALESCE(health.smart_available, false), COALESCE(health.smart_enabled, false),
		       COALESCE(health.smart_status, ''), COALESCE(health.risk_level, ''),
		       COALESCE(health.risk_reasons, ARRAY[]::text[]), health.temperature_celsius,
		       health.power_on_hours, health.error_count, health.read_error_rate_normalized,
		       health.read_error_rate_raw, health.reallocated_sectors, health.pending_sectors,
		       health.uncorrectable_sectors, health.scsi_grown_defects,
		       health.scsi_ecc_corrected, health.scsi_ecc_corrected_delta,
		       health.scsi_non_medium_errors, health.scsi_non_medium_errors_delta,
		       health.host_writes_bytes, health.percentage_used
		  FROM monitoring.block_devices device
		  LEFT JOIN monitoring.storage_health_current_metrics health
		    ON health.node_id = device.node_id AND health.block_device_id = device.id
		 WHERE device.node_id = $1::uuid AND device.removed_at IS NULL
	 ORDER BY device.device_name, device.smart_device_type
`

func (store *Store) listRAIDControllers(ctx context.Context, nodeID string) ([]RAIDControllerStatus, error) {
	rows, err := store.pool.Query(ctx, `
		SELECT controller.controller_id, controller.model, controller.state,
		       controller.physical_drive_count, controller.drive_group_count,
		       controller.virtual_drive_count, snapshot.collected_at
		  FROM monitoring.raid_controller_current_metrics controller
		  JOIN monitoring.raid_status_current_snapshots snapshot
		    ON snapshot.node_id = controller.node_id
		 WHERE controller.node_id = $1::uuid
		 ORDER BY controller.controller_id
	`, nodeID)
	if err != nil {
		return nil, fmt.Errorf("query RAID controllers: %w", err)
	}
	controllers := make([]RAIDControllerStatus, 0)
	positions := make(map[int]int)
	for rows.Next() {
		var item RAIDControllerStatus
		if err := rows.Scan(
			&item.ControllerID, &item.Model, &item.State,
			&item.PhysicalDriveCount, &item.DriveGroupCount, &item.VirtualDriveCount,
			&item.CollectedAt,
		); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan RAID controller: %w", err)
		}
		item.VirtualDrives = []RAIDVirtualDriveStatus{}
		item.PhysicalDrives = []RAIDPhysicalDriveStatus{}
		positions[item.ControllerID] = len(controllers)
		controllers = append(controllers, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("iterate RAID controllers: %w", err)
	}
	rows.Close()
	if len(controllers) == 0 {
		return controllers, nil
	}

	virtualRows, err := store.pool.Query(ctx, `
		SELECT controller_id, drive_group_id, virtual_drive_id, raid_level, state,
		       COALESCE(access, ''), COALESCE(consistency, ''), COALESCE(cache, ''),
		       size_bytes, COALESCE(name, '')
		  FROM monitoring.raid_virtual_drive_current_metrics
		 WHERE node_id = $1::uuid
		 ORDER BY controller_id, drive_group_id, virtual_drive_id
	`, nodeID)
	if err != nil {
		return nil, fmt.Errorf("query RAID virtual drives: %w", err)
	}
	for virtualRows.Next() {
		var controllerID int
		var item RAIDVirtualDriveStatus
		if err := virtualRows.Scan(
			&controllerID, &item.DriveGroupID, &item.VirtualDriveID, &item.RAIDLevel,
			&item.State, &item.Access, &item.Consistency, &item.Cache, &item.SizeBytes, &item.Name,
		); err != nil {
			virtualRows.Close()
			return nil, fmt.Errorf("scan RAID virtual drive: %w", err)
		}
		if position, ok := positions[controllerID]; ok {
			controllers[position].VirtualDrives = append(controllers[position].VirtualDrives, item)
		}
	}
	if err := virtualRows.Err(); err != nil {
		virtualRows.Close()
		return nil, fmt.Errorf("iterate RAID virtual drives: %w", err)
	}
	virtualRows.Close()

	physicalRows, err := store.pool.Query(ctx, `
		SELECT controller_id, NULLIF(enclosure_id, -1), slot, device_id, state,
		       drive_group_id, size_bytes, interface, media_type,
		       COALESCE(sector_size_bytes, 0), model, COALESCE(spun, ''),
		       COALESCE(drive_type, ''), rebuild_progress::double precision,
		       COALESCE(rebuild_status, ''), COALESCE(estimated_time_left, '')
		  FROM monitoring.raid_physical_drive_current_metrics
		 WHERE node_id = $1::uuid
		 ORDER BY controller_id, enclosure_id, slot
	`, nodeID)
	if err != nil {
		return nil, fmt.Errorf("query RAID physical drives: %w", err)
	}
	defer physicalRows.Close()
	for physicalRows.Next() {
		var controllerID int
		var item RAIDPhysicalDriveStatus
		if err := physicalRows.Scan(
			&controllerID, &item.EnclosureID, &item.Slot, &item.DeviceID, &item.State,
			&item.DriveGroupID, &item.SizeBytes, &item.Interface, &item.MediaType,
			&item.SectorSizeBytes, &item.Model, &item.Spun, &item.DriveType,
			&item.RebuildProgress, &item.RebuildStatus, &item.EstimatedTimeLeft,
		); err != nil {
			return nil, fmt.Errorf("scan RAID physical drive: %w", err)
		}
		if position, ok := positions[controllerID]; ok {
			controllers[position].PhysicalDrives = append(controllers[position].PhysicalDrives, item)
		}
	}
	if err := physicalRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate RAID physical drives: %w", err)
	}
	return controllers, nil
}

func (store *Store) listTemperatures(ctx context.Context, nodeID string) ([]TemperatureStatus, error) {
	rows, err := store.pool.Query(ctx, temperatureDetailSQL, nodeID)
	if err != nil {
		return nil, fmt.Errorf("query temperatures: %w", err)
	}
	defer rows.Close()
	result := make([]TemperatureStatus, 0)
	for rows.Next() {
		var item TemperatureStatus
		if err := rows.Scan(
			&item.Key, &item.Component, &item.Label, &item.BucketAt,
			&item.TemperatureCelsius, &item.HighCelsius, &item.CriticalCelsius,
		); err != nil {
			return nil, fmt.Errorf("scan temperature: %w", err)
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

const temperatureDetailSQL = `
		SELECT sensor_key, component, label, bucket_at, temperature_celsius::double precision,
		       high_celsius::double precision, critical_celsius::double precision
		  FROM monitoring.temperature_current_metrics
		 WHERE node_id = $1::uuid
		 ORDER BY CASE component
		              WHEN 'cpu' THEN 1 WHEN 'motherboard' THEN 2 WHEN 'gpu' THEN 3
		              WHEN 'storage' THEN 4 ELSE 5
		          END, label, sensor_key
`

func (store *Store) listHardwareSensors(ctx context.Context, nodeID string) ([]HardwareSensorStatus, error) {
	rows, err := store.pool.Query(ctx, hardwareSensorDetailSQL, nodeID)
	if err != nil {
		return nil, fmt.Errorf("query hardware sensors: %w", err)
	}
	defer rows.Close()
	result := make([]HardwareSensorStatus, 0)
	for rows.Next() {
		var item HardwareSensorStatus
		if err := rows.Scan(
			&item.Key, &item.SensorType, &item.Label, &item.BucketAt, &item.Value,
			&item.MinValue, &item.MaxValue, &item.CriticalValue, &item.Alarm, &item.Fault,
		); err != nil {
			return nil, fmt.Errorf("scan hardware sensor: %w", err)
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

const hardwareSensorDetailSQL = `
		SELECT metric.sensor_key, metric.sensor_type, metric.label, snapshot.bucket_at,
		       metric.value, metric.min_value, metric.max_value, metric.critical_value,
		       metric.alarm, metric.fault
		  FROM monitoring.hardware_sensor_current_metrics metric
		  JOIN monitoring.hardware_sensor_current_snapshots snapshot USING (node_id)
		 WHERE metric.node_id = $1::uuid
		 ORDER BY CASE metric.sensor_type
		              WHEN 'fan' THEN 1 WHEN 'voltage' THEN 2
		              WHEN 'current' THEN 3 ELSE 4
		          END, metric.label, metric.sensor_key
`

func (store *Store) listGPUs(ctx context.Context, nodeID string) ([]GPUStatus, error) {
	rows, err := store.pool.Query(ctx, `
		SELECT gpu.id::text, gpu.device_index, gpu.gpu_uuid, gpu.model_name,
		       current.bucket_at,
		       COALESCE(current.utilization_percent, 0)::double precision,
		       gpu.memory_total_bytes,
		       COALESCE(current.memory_used_bytes, 0),
		       CASE WHEN gpu.memory_total_bytes = 0 THEN 0
		            ELSE COALESCE(current.memory_used_bytes, 0)::numeric * 100 / gpu.memory_total_bytes
		       END::double precision
		  FROM monitoring.gpu_devices gpu
		  LEFT JOIN monitoring.gpu_current_metrics current
		    ON current.node_id = gpu.node_id AND current.gpu_id = gpu.id
		 WHERE gpu.node_id = $1::uuid AND gpu.removed_at IS NULL
		 ORDER BY gpu.device_index, gpu.gpu_uuid
	`, nodeID)
	if err != nil {
		return nil, fmt.Errorf("query GPU status: %w", err)
	}
	defer rows.Close()
	result := make([]GPUStatus, 0)
	for rows.Next() {
		var item GPUStatus
		if err := rows.Scan(
			&item.GPUDeviceID, &item.Index, &item.UUID, &item.ModelName,
			&item.BucketAt, &item.UtilizationPercent, &item.MemoryTotalBytes,
			&item.MemoryUsedBytes, &item.MemoryUsagePercent,
		); err != nil {
			return nil, fmt.Errorf("scan GPU status: %w", err)
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate GPU status: %w", err)
	}
	return result, nil
}

var historyDurations = map[string]time.Duration{
	"1h":  time.Hour,
	"6h":  6 * time.Hour,
	"24h": 24 * time.Hour,
	"7d":  7 * 24 * time.Hour,
	"30d": 30 * 24 * time.Hour,
	"90d": 90 * 24 * time.Hour,
}

func ValidHistoryRange(value string) bool {
	_, ok := historyDurations[value]
	return ok
}

type historyQuerySpec struct {
	resolution    string
	nodeQuery     string
	gpuQuery      string
	bucketMinutes int
}

func historyQueries(duration time.Duration) historyQuerySpec {
	if duration > 24*time.Hour {
		return historyQuerySpec{
			resolution: "hour",
			nodeQuery:  hourlyHistorySQL,
			gpuQuery:   hourlyGPUHistorySQL,
		}
	}
	bucketMinutes := 1
	resolution := "minute"
	if duration == 24*time.Hour {
		bucketMinutes = 5
		resolution = "5minute"
	}
	return historyQuerySpec{
		resolution:    resolution,
		nodeQuery:     rawHistorySQL,
		gpuQuery:      rawGPUHistorySQL,
		bucketMinutes: bucketMinutes,
	}
}

func (store *Store) GetNodeHistory(ctx context.Context, nodeID, window string) (NodeHistory, error) {
	duration, ok := historyDurations[window]
	if !ok {
		return NodeHistory{}, fmt.Errorf("invalid history range %q", window)
	}
	var exists bool
	if err := store.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM monitoring.nodes WHERE id = $1::uuid)`, nodeID).Scan(&exists); err != nil {
		return NodeHistory{}, fmt.Errorf("check history node: %w", err)
	}
	if !exists {
		return NodeHistory{}, ErrNotFound
	}

	start := time.Now().UTC().Add(-duration)
	spec := historyQueries(duration)
	queryArgs := []any{nodeID, start}
	if spec.bucketMinutes > 0 {
		queryArgs = append(queryArgs, spec.bucketMinutes)
	}
	rows, err := store.pool.Query(ctx, spec.nodeQuery, queryArgs...)
	if err != nil {
		return NodeHistory{}, fmt.Errorf("query node history: %w", err)
	}
	defer rows.Close()
	points := make([]HistoryPoint, 0)
	for rows.Next() {
		var point HistoryPoint
		if err := rows.Scan(
			&point.BucketAt, &point.CPUUsagePercent, &point.MemoryUsagePercent,
			&point.DiskUsagePercent, &point.DiskReadBytesPerSecond, &point.DiskWriteBytesPerSecond,
			&point.NetworkRXBytesPerSecond, &point.NetworkTXBytesPerSecond,
		); err != nil {
			return NodeHistory{}, fmt.Errorf("scan node history: %w", err)
		}
		points = append(points, point)
	}
	if err := rows.Err(); err != nil {
		return NodeHistory{}, fmt.Errorf("iterate node history: %w", err)
	}
	rows.Close()
	gpus, err := store.queryGPUHistory(ctx, spec.gpuQuery, queryArgs...)
	if err != nil {
		return NodeHistory{}, err
	}
	return NodeHistory{
		NodeID: nodeID, Range: window, Resolution: spec.resolution,
		Points: points, GPUs: gpus,
	}, nil
}

func (store *Store) queryGPUHistory(ctx context.Context, query string, args ...any) ([]GPUHistorySeries, error) {
	rows, err := store.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query GPU history: %w", err)
	}
	defer rows.Close()

	result := make([]GPUHistorySeries, 0)
	positions := make(map[string]int)
	for rows.Next() {
		var deviceID, uuid, modelName string
		var deviceIndex int
		var point GPUHistoryPoint
		if err := rows.Scan(
			&deviceID, &deviceIndex, &uuid, &modelName,
			&point.BucketAt, &point.UtilizationPercent, &point.MemoryUsagePercent,
		); err != nil {
			return nil, fmt.Errorf("scan GPU history: %w", err)
		}
		position, ok := positions[deviceID]
		if !ok {
			position = len(result)
			positions[deviceID] = position
			result = append(result, GPUHistorySeries{
				GPUDeviceID: deviceID,
				Index:       deviceIndex,
				UUID:        uuid,
				ModelName:   modelName,
				Points:      make([]GPUHistoryPoint, 0),
			})
		}
		result[position].Points = append(result[position].Points, point)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate GPU history: %w", err)
	}
	return result, nil
}

const rawHistorySQL = `
	WITH filesystem_by_bucket AS (
		SELECT filesystem_sample.bucket_at,
		       max(filesystem_sample.used_percent) AS used_percent
		  FROM monitoring.filesystem_metric_samples filesystem_sample
		  JOIN monitoring.filesystems filesystem
		    ON filesystem.node_id = filesystem_sample.node_id
		   AND filesystem.id = filesystem_sample.filesystem_id
		 WHERE filesystem_sample.node_id = $1::uuid
		   AND filesystem_sample.bucket_at >= $2
		   AND ` + writableFilesystemPredicateSQL + `
		 GROUP BY filesystem_sample.bucket_at
	), network_by_bucket AS (
		SELECT network_sample.bucket_at,
		       sum(network_sample.rx_bytes_delta) AS rx_bytes_delta,
		       sum(network_sample.tx_bytes_delta) AS tx_bytes_delta
		  FROM monitoring.network_metric_samples network_sample
		 WHERE network_sample.node_id = $1::uuid
		   AND network_sample.bucket_at >= $2
		 GROUP BY network_sample.bucket_at
	), minute_points AS (
		SELECT date_trunc('hour', sample.bucket_at)
		         + ((extract(minute FROM sample.bucket_at)::integer / $3::integer) * $3::integer) * interval '1 minute' AS bucket_at,
		       sample.cpu_usage_percent::double precision AS cpu_usage_percent,
		       CASE WHEN sample.memory_total_bytes = 0 THEN 0
		            ELSE sample.memory_used_bytes::double precision * 100 / sample.memory_total_bytes END AS memory_usage_percent,
		       COALESCE(filesystem.used_percent, 0)::double precision AS disk_usage_percent,
		       sample.disk_read_bytes_delta::double precision AS disk_read_bytes_delta,
		       sample.disk_write_bytes_delta::double precision AS disk_write_bytes_delta,
		       COALESCE(network.rx_bytes_delta, 0)::double precision AS network_rx_bytes_delta,
		       COALESCE(network.tx_bytes_delta, 0)::double precision AS network_tx_bytes_delta,
		       sample.interval_seconds::double precision AS interval_seconds
		  FROM monitoring.node_metric_samples sample
		  LEFT JOIN filesystem_by_bucket filesystem ON filesystem.bucket_at = sample.bucket_at
		  LEFT JOIN network_by_bucket network ON network.bucket_at = sample.bucket_at
		 WHERE sample.node_id = $1::uuid AND sample.bucket_at >= $2
	)
	SELECT bucket_at,
	       avg(cpu_usage_percent)::double precision,
	       avg(memory_usage_percent)::double precision,
	       avg(disk_usage_percent)::double precision,
	       sum(disk_read_bytes_delta)::double precision / NULLIF(sum(interval_seconds), 0),
	       sum(disk_write_bytes_delta)::double precision / NULLIF(sum(interval_seconds), 0),
	       sum(network_rx_bytes_delta)::double precision / NULLIF(sum(interval_seconds), 0),
	       sum(network_tx_bytes_delta)::double precision / NULLIF(sum(interval_seconds), 0)
	  FROM minute_points
	 GROUP BY bucket_at
	 ORDER BY bucket_at
`

const hourlyHistorySQL = `
	WITH filesystem_by_hour AS (
		SELECT filesystem_sample.hour_at,
		       max(filesystem_sample.usage_avg) AS used_percent
		  FROM monitoring.filesystem_metric_hourly filesystem_sample
		  JOIN monitoring.filesystems filesystem
		    ON filesystem.node_id = filesystem_sample.node_id
		   AND filesystem.id = filesystem_sample.filesystem_id
		 WHERE filesystem_sample.node_id = $1::uuid
		   AND filesystem_sample.hour_at >= $2
		   AND ` + writableFilesystemPredicateSQL + `
		 GROUP BY filesystem_sample.hour_at
	), network_by_hour AS (
		SELECT network_sample.hour_at,
		       sum(network_sample.rx_bits_per_second_avg) / 8 AS rx_bytes_per_second,
		       sum(network_sample.tx_bits_per_second_avg) / 8 AS tx_bytes_per_second
		  FROM monitoring.network_metric_hourly network_sample
		 WHERE network_sample.node_id = $1::uuid
		   AND network_sample.hour_at >= $2
		 GROUP BY network_sample.hour_at
	)
	SELECT sample.hour_at,
	       sample.cpu_usage_avg::double precision,
	       sample.memory_usage_avg::double precision,
	       COALESCE(filesystem.used_percent, 0)::double precision,
	       sample.disk_read_bytes_per_second_avg::double precision,
	       sample.disk_write_bytes_per_second_avg::double precision,
	       COALESCE(network.rx_bytes_per_second, 0)::double precision,
	       COALESCE(network.tx_bytes_per_second, 0)::double precision
	  FROM monitoring.node_metric_hourly sample
	  LEFT JOIN filesystem_by_hour filesystem ON filesystem.hour_at = sample.hour_at
	  LEFT JOIN network_by_hour network ON network.hour_at = sample.hour_at
	 WHERE sample.node_id = $1::uuid AND sample.hour_at >= $2
	 ORDER BY sample.hour_at
`

const rawGPUHistorySQL = `
	WITH gpu_points AS (
		SELECT gpu.id, gpu.device_index, gpu.gpu_uuid, gpu.model_name,
		       date_trunc('hour', sample.bucket_at)
		         + ((extract(minute FROM sample.bucket_at)::integer / $3::integer) * $3::integer) * interval '1 minute' AS bucket_at,
		       sample.utilization_percent,
		       sample.memory_usage_percent
		  FROM monitoring.gpu_metric_samples sample
		  JOIN monitoring.gpu_devices gpu
		    ON gpu.node_id = sample.node_id AND gpu.id = sample.gpu_id
		 WHERE sample.node_id = $1::uuid AND sample.bucket_at >= $2
	)
	SELECT id::text, device_index, gpu_uuid, model_name, bucket_at,
	       avg(utilization_percent)::double precision,
	       avg(memory_usage_percent)::double precision
	  FROM gpu_points
	 GROUP BY id, device_index, gpu_uuid, model_name, bucket_at
	 ORDER BY device_index, gpu_uuid, bucket_at
`

const hourlyGPUHistorySQL = `
	SELECT gpu.id::text, gpu.device_index, gpu.gpu_uuid, gpu.model_name,
	       sample.hour_at,
	       sample.utilization_avg::double precision,
	       sample.memory_usage_avg::double precision
	  FROM monitoring.gpu_metric_hourly sample
	  JOIN monitoring.gpu_devices gpu
	    ON gpu.node_id = sample.node_id AND gpu.id = sample.gpu_id
	 WHERE sample.node_id = $1::uuid AND sample.hour_at >= $2
	 ORDER BY gpu.device_index, gpu.gpu_uuid, sample.hour_at
`
