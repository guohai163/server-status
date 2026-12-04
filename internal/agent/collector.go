package agent

import (
	"bufio"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guohai/server-status/internal/report"
	"github.com/shirou/gopsutil/v4/common"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/mem"
	gnet "github.com/shirou/gopsutil/v4/net"
)

var Version = "dev"

type Collector struct {
	mu             sync.Mutex
	previousNet    map[string]gnet.IOCountersStat
	previousDisk   map[string]disk.IOCountersStat
	previousTasks  map[taskKey]taskSample
	lastCollection time.Time
}

func NewCollector() *Collector {
	return &Collector{
		previousNet:  make(map[string]gnet.IOCountersStat),
		previousDisk: make(map[string]disk.IOCountersStat),
	}
}

func (collector *Collector) Collect(ctx context.Context, config Config) (report.Report, error) {
	hostInfo, err := host.InfoWithContext(ctx)
	if err != nil {
		return report.Report{}, fmt.Errorf("collect host info: %w", err)
	}
	osName, osVersion := hostInfo.Platform, hostInfo.PlatformVersion
	if runtime.GOOS == "linux" {
		osName, osVersion = linuxReportedPlatform(ctx, osName, osVersion)
	}
	hostname, err := os.Hostname()
	if err != nil {
		return report.Report{}, fmt.Errorf("read hostname: %w", err)
	}
	machineType := classifyMachineType(hostInfo.VirtualizationRole)
	cpuInventory, err := collectCPUInventory(ctx)
	if err != nil {
		return report.Report{}, err
	}
	usage, err := cpu.PercentWithContext(ctx, time.Second, false)
	if err != nil || len(usage) == 0 {
		return report.Report{}, fmt.Errorf("collect CPU usage: %w", err)
	}
	loadAverage, err := load.AvgWithContext(ctx)
	if err != nil {
		return report.Report{}, fmt.Errorf("collect load average: %w", err)
	}
	virtualMemory, err := mem.VirtualMemoryWithContext(ctx)
	if err != nil {
		return report.Report{}, fmt.Errorf("collect memory: %w", err)
	}
	swapMemory, err := mem.SwapMemoryWithContext(ctx)
	if err != nil {
		return report.Report{}, fmt.Errorf("collect swap: %w", err)
	}

	memoryModules, _ := collectMemoryModules(ctx)
	if len(memoryModules) == 0 && virtualMemory.Total > 0 {
		memoryModules = []report.MemoryModule{{
			Key:       "system-memory-aggregate",
			SlotName:  "aggregate",
			ModelName: "System Memory (DMI unavailable)",
			SizeBytes: virtualMemory.Total,
		}}
	}
	blockDevices, err := collectBlockDevices("/sys")
	if err != nil {
		return report.Report{}, err
	}
	var smartSamples []smartSample
	if smartctlPath, lookupErr := exec.LookPath("smartctl"); lookupErr == nil {
		smartSamples = collectSMARTSamples(ctx, smartctlPath)
	}
	blockDevices, storageHealth := mergeSMARTSamples(blockDevices, smartSamples)
	raidControllers := collectRAIDStatus(ctx)
	diskMetrics, err := collector.collectDisk(ctx, blockDevices)
	if err != nil {
		return report.Report{}, err
	}
	filesystems, filesystemMetrics, err := collectFilesystems(ctx)
	if err != nil {
		return report.Report{}, err
	}
	networkInterfaces, networkMetrics, err := collector.collectNetwork(ctx)
	if err != nil {
		return report.Report{}, err
	}
	var networkRanks chan []report.ThreadIOUsage
	procRoot := ""
	if runtime.GOOS == "linux" {
		procRoot = hostPath(ctx, common.HostProcEnvKey, "/proc")
		networkRanks = make(chan []report.ThreadIOUsage, 1)
		go func() { networkRanks <- sampleThreadNetwork(ctx, procRoot) }()
	}
	gpus, gpuMetrics := collectNVIDIAGPUs(ctx)
	kvmVirtualMachines, kvmInventoryCollected := collectKVMVirtualMachines(ctx)
	temperatures := collectHWMONTemperatures("/sys/class/hwmon")
	hardwareSensors := []report.HardwareSensorMetric(nil)
	if machineType == "physical" {
		hardwareSensors = collectPhysicalHardwareSensors(ctx, "/sys/class/hwmon")
	}
	for _, metric := range gpuMetrics {
		if metric.TemperatureCelsius == nil {
			continue
		}
		temperatures = append(temperatures, report.TemperatureMetrics{
			Key: "nvidia:" + metric.GPUKey, Component: "gpu", Label: "NVIDIA GPU", TemperatureCelsius: *metric.TemperatureCelsius,
		})
	}
	sort.Slice(temperatures, func(i, j int) bool { return temperatures[i].Key < temperatures[j].Key })

	var rankings *report.ResourceRankings
	if networkRanks != nil {
		rankings = collector.collectTaskRankings(ctx, procRoot)
		rankings.Network = <-networkRanks
		addDockerContainerNames(ctx, procRoot, rankings)
	}
	now := time.Now().UTC()
	collector.mu.Lock()
	interval := config.Interval
	if !collector.lastCollection.IsZero() {
		interval = now.Sub(collector.lastCollection)
	}
	collector.lastCollection = now
	collector.mu.Unlock()
	intervalSeconds := int(interval.Round(time.Second) / time.Second)
	if intervalSeconds < 1 {
		intervalSeconds = 1
	}
	if intervalSeconds > 3600 {
		intervalSeconds = 3600
	}

	payload := report.Report{
		Version:         report.Version,
		CollectedAt:     now,
		IntervalSeconds: intervalSeconds,
		Agent: report.AgentInfo{
			ID:            config.AgentID,
			Hostname:      hostname,
			OSName:        osName,
			OSVersion:     osVersion,
			KernelVersion: hostInfo.KernelVersion,
			Architecture:  runtime.GOARCH,
			AgentVersion:  Version,
			MachineType:   machineType,
			SystemModel:   collectSystemModel(hostInfo.VirtualizationRole),
			PrimaryIP:     preferredBridgeIPv4(networkInterfaces, isBridgeInterface),
			Labels:        config.Labels,
		},
		Inventory: report.Inventory{
			CPUPackages:           cpuInventory,
			MemoryModules:         memoryModules,
			BlockDevices:          blockDevices,
			Filesystems:           filesystems,
			NetworkInterfaces:     networkInterfaces,
			GPUs:                  gpus,
			KVMInventoryCollected: kvmInventoryCollected,
			KVMVirtualMachines:    kvmVirtualMachines,
		},
		Metrics: report.Metrics{
			CPU: report.CPUMetrics{
				UsagePercent: usage[0],
				Load1:        loadAverage.Load1,
				Load5:        loadAverage.Load5,
				Load15:       loadAverage.Load15,
			},
			Memory: report.MemoryMetrics{
				TotalBytes:     virtualMemory.Total,
				UsedBytes:      virtualMemory.Used,
				AvailableBytes: virtualMemory.Available,
				CachedBytes:    virtualMemory.Cached,
				BuffersBytes:   virtualMemory.Buffers,
				SwapTotalBytes: swapMemory.Total,
				SwapUsedBytes:  swapMemory.Used,
				UptimeSeconds:  hostInfo.Uptime,
			},
			Disk:             diskMetrics,
			Filesystems:      filesystemMetrics,
			Network:          networkMetrics,
			GPUs:             gpuMetrics,
			Temperatures:     temperatures,
			HardwareSensors:  hardwareSensors,
			StorageHealth:    storageHealth,
			RAIDControllers:  raidControllers,
			ResourceRankings: rankings,
		},
	}
	report.NormalizeInventory(&payload.Inventory)
	payload.InventoryFingerprint, err = report.InventoryFingerprint(payload.Inventory)
	if err != nil {
		return report.Report{}, fmt.Errorf("fingerprint inventory: %w", err)
	}
	return payload, nil
}

func collectNVIDIAGPUs(ctx context.Context) ([]report.GPU, []report.GPUMetrics) {
	path, err := exec.LookPath("nvidia-smi")
	if err != nil {
		return nil, nil
	}
	commandContext, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(commandContext, path,
		"--query-gpu=uuid,name,index,utilization.gpu,memory.used,memory.total,temperature.gpu",
		"--format=csv,noheader,nounits").Output()
	if err != nil {
		return nil, nil
	}
	return parseNVIDIASMI(string(output))
}

func parseNVIDIASMI(output string) ([]report.GPU, []report.GPUMetrics) {
	reader := csv.NewReader(strings.NewReader(output))
	reader.TrimLeadingSpace = true
	reader.FieldsPerRecord = -1
	rows, err := reader.ReadAll()
	if err != nil {
		return nil, nil
	}
	type gpuSample struct {
		inventory report.GPU
		metric    report.GPUMetrics
	}
	samples := make([]gpuSample, 0, len(rows))
	for _, row := range rows {
		if len(row) != 7 {
			continue
		}
		for index := range row {
			row[index] = strings.TrimSpace(row[index])
		}
		gpuIndex, indexErr := strconv.Atoi(row[2])
		utilization, utilizationErr := strconv.ParseFloat(row[3], 64)
		memoryUsedMiB, usedErr := strconv.ParseUint(row[4], 10, 64)
		memoryTotalMiB, totalErr := strconv.ParseUint(row[5], 10, 64)
		temperature, temperatureErr := strconv.ParseFloat(row[6], 64)
		if row[0] == "" || row[1] == "" || indexErr != nil || utilizationErr != nil || usedErr != nil || totalErr != nil || memoryTotalMiB == 0 {
			continue
		}
		var temperatureCelsius *float64
		if temperatureErr == nil && temperature >= -273.15 && temperature <= 1000 {
			temperatureCelsius = &temperature
		}
		const mebibyte = uint64(1024 * 1024)
		samples = append(samples, gpuSample{
			inventory: report.GPU{Key: row[0], UUID: row[0], ModelName: row[1], Index: gpuIndex, MemoryTotalBytes: memoryTotalMiB * mebibyte},
			metric:    report.GPUMetrics{GPUKey: row[0], UtilizationPercent: utilization, MemoryUsedBytes: memoryUsedMiB * mebibyte, TemperatureCelsius: temperatureCelsius},
		})
	}
	sort.Slice(samples, func(i, j int) bool { return samples[i].inventory.Index < samples[j].inventory.Index })
	inventory := make([]report.GPU, 0, len(samples))
	metrics := make([]report.GPUMetrics, 0, len(samples))
	for _, sample := range samples {
		inventory = append(inventory, sample.inventory)
		metrics = append(metrics, sample.metric)
	}
	return inventory, metrics
}

func linuxReportedPlatform(ctx context.Context, platform, version string) (string, string) {
	// gopsutil checks debian_version before os-release, so Debian derivatives can be reported as Debian.
	if platform != "debian" {
		return platform, version
	}

	etcDir := hostPath(ctx, common.HostEtcEnvKey, "/etc")
	contents, err := os.ReadFile(filepath.Join(etcDir, "os-release"))
	if errors.Is(err, os.ErrNotExist) && filepath.Clean(etcDir) == "/etc" {
		contents, err = os.ReadFile("/usr/lib/os-release")
	}
	if err != nil {
		return platform, version
	}

	var releaseID, releaseVersion string
	for line := range strings.SplitSeq(string(contents), "\n") {
		key, value, found := strings.Cut(strings.TrimSpace(line), "=")
		if !found {
			continue
		}
		switch key {
		case "ID":
			releaseID = strings.Trim(value, `"'`)
		case "VERSION_ID":
			releaseVersion = strings.Trim(value, `"'`)
		}
	}
	if releaseID == "" || releaseID == platform {
		return platform, version
	}
	return releaseID, releaseVersion
}

func hostPath(ctx context.Context, key common.EnvKeyType, fallback string) string {
	hostEnv, _ := ctx.Value(common.EnvKey).(common.EnvMap)
	return firstNonEmpty(hostEnv[key], os.Getenv(string(key)), fallback)
}

func classifyMachineType(virtualizationRole string) string {
	if strings.EqualFold(strings.TrimSpace(virtualizationRole), "guest") {
		return "virtual"
	}
	return "physical"
}

// collectSystemModel reads SMBIOS type 1 values when exposed by the Linux kernel.
func collectSystemModel(virtualizationRole string) string {
	if classifyMachineType(virtualizationRole) != "physical" {
		return ""
	}
	return formatSystemModel(
		readTrimmed("/sys/class/dmi/id/product_name"),
		readTrimmed("/sys/class/dmi/id/product_sku"),
	)
}

func formatSystemModel(productName, productSKU string) string {
	productName = cleanDMIValue(productName)
	productSKU = cleanDMIValue(productSKU)
	if productName == "" {
		return ""
	}
	if productSKU == "" {
		return productName
	}
	return fmt.Sprintf("%s -[%s]-", productName, productSKU)
}

func (collector *Collector) collectDisk(ctx context.Context, devices []report.BlockDevice) (report.DiskMetrics, error) {
	names := make([]string, 0, len(devices))
	for _, device := range devices {
		if device.DeviceKind == "disk" && !device.RAIDPassthrough {
			names = append(names, filepath.Base(device.DeviceName))
		}
	}
	if len(names) == 0 {
		return report.DiskMetrics{}, nil
	}
	counters, err := disk.IOCountersWithContext(ctx, names...)
	if err != nil {
		return report.DiskMetrics{}, fmt.Errorf("collect disk counters: %w", err)
	}
	var metric report.DiskMetrics
	collector.mu.Lock()
	defer collector.mu.Unlock()
	metric = aggregateDiskCounters(collector.previousDisk, names, counters)
	return metric, nil
}

func aggregateDiskCounters(previousByName map[string]disk.IOCountersStat, names []string, counters map[string]disk.IOCountersStat) report.DiskMetrics {
	var metric report.DiskMetrics
	for _, name := range names {
		current, ok := counters[name]
		if !ok {
			continue
		}
		metric.ReadBytesTotal += current.ReadBytes
		metric.WriteBytesTotal += current.WriteBytes
		if previous, exists := previousByName[name]; exists {
			metric.ReadBytesDelta += counterDelta(current.ReadBytes, previous.ReadBytes)
			metric.WriteBytesDelta += counterDelta(current.WriteBytes, previous.WriteBytes)
			metric.ReadOpsDelta += counterDelta(current.ReadCount, previous.ReadCount)
			metric.WriteOpsDelta += counterDelta(current.WriteCount, previous.WriteCount)
		}
		previousByName[name] = current
	}
	return metric
}

func collectCPUInventory(ctx context.Context) ([]report.CPUPackage, error) {
	info, err := cpu.InfoWithContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("collect CPU inventory: %w", err)
	}
	type aggregate struct {
		vendor, model string
		cores         int
		threads       int
		mhz           float64
	}
	groups := make(map[string]*aggregate)
	for _, item := range info {
		key := strings.TrimSpace(item.PhysicalID)
		if key == "" {
			key = "0"
		}
		group := groups[key]
		if group == nil {
			group = &aggregate{vendor: item.VendorID, model: item.ModelName}
			groups[key] = group
		}
		group.threads++
		if int(item.Cores) > group.cores {
			group.cores = int(item.Cores)
		}
		if item.Mhz > group.mhz {
			group.mhz = item.Mhz
		}
	}
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	result := make([]report.CPUPackage, 0, len(keys))
	for index, key := range keys {
		group := groups[key]
		if group.cores < 1 {
			group.cores = group.threads
		}
		if group.threads < group.cores {
			group.threads = group.cores
		}
		model := strings.TrimSpace(group.model)
		if model == "" {
			model = "unknown"
		}
		result = append(result, report.CPUPackage{
			Key:             "cpu-package-" + key,
			PackageIndex:    index,
			Vendor:          strings.TrimSpace(group.vendor),
			ModelName:       model,
			PhysicalCores:   group.cores,
			LogicalThreads:  group.threads,
			MaxFrequencyMHz: group.mhz,
		})
	}
	if len(result) == 0 {
		return nil, errors.New("no CPU packages found")
	}
	return result, nil
}

func collectMemoryModules(ctx context.Context) ([]report.MemoryModule, error) {
	path, err := exec.LookPath("dmidecode")
	if err != nil {
		return []report.MemoryModule{}, nil
	}
	commandContext, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(commandContext, path, "--type", "17").Output()
	if err != nil {
		return []report.MemoryModule{}, nil
	}
	return parseDMIMemoryModules(string(output)), nil
}

func parseDMIMemoryModules(output string) []report.MemoryModule {
	sections := strings.Split(output, "Memory Device")
	result := make([]report.MemoryModule, 0)
	for _, section := range sections[1:] {
		fields := make(map[string]string)
		scanner := bufio.NewScanner(strings.NewReader(section))
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			key, value, ok := strings.Cut(line, ":")
			if ok {
				fields[strings.TrimSpace(key)] = strings.TrimSpace(value)
			}
		}
		size := parseMemorySize(fields["Size"])
		if size == 0 {
			continue
		}
		slot := fields["Locator"]
		key := slot
		if key == "" {
			key = fields["Bank Locator"]
		}
		if key == "" {
			key = fmt.Sprintf("memory-%d", len(result))
		}
		speed := parseLeadingInt(fields["Configured Memory Speed"])
		if speed == 0 {
			speed = parseLeadingInt(fields["Speed"])
		}
		result = append(result, report.MemoryModule{
			Key:          key,
			SlotName:     slot,
			Manufacturer: cleanDMIValue(fields["Manufacturer"]),
			ModelName:    cleanDMIValue(fields["Part Number"]),
			PartNumber:   cleanDMIValue(fields["Part Number"]),
			SerialNumber: cleanDMIValue(fields["Serial Number"]),
			MemoryType:   cleanDMIValue(fields["Type"]),
			SizeBytes:    size,
			SpeedMTs:     speed,
		})
	}
	return result
}

func parseMemorySize(value string) uint64 {
	parts := strings.Fields(value)
	if len(parts) < 2 {
		return 0
	}
	amount, err := strconv.ParseUint(parts[0], 10, 64)
	if err != nil {
		return 0
	}
	switch strings.ToUpper(parts[1]) {
	case "KB":
		return amount * 1024
	case "MB":
		return amount * 1024 * 1024
	case "GB":
		return amount * 1024 * 1024 * 1024
	case "TB":
		return amount * 1024 * 1024 * 1024 * 1024
	default:
		return 0
	}
}

func parseLeadingInt(value string) int {
	parts := strings.Fields(value)
	if len(parts) == 0 {
		return 0
	}
	parsed, _ := strconv.Atoi(parts[0])
	return parsed
}

func cleanDMIValue(value string) string {
	value = strings.TrimSpace(value)
	switch strings.ToLower(value) {
	case "", "unknown", "not specified", "no module installed", "none", "to be filled by o.e.m.":
		return ""
	default:
		return value
	}
}

func collectBlockDevices(sysRoot string) ([]report.BlockDevice, error) {
	blockRoot := filepath.Join(sysRoot, "block")
	entries, err := os.ReadDir(blockRoot)
	if err != nil {
		return nil, fmt.Errorf("read /sys/block: %w", err)
	}
	result := make([]report.BlockDevice, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, "loop") || strings.HasPrefix(name, "ram") || strings.HasPrefix(name, "fd") || strings.HasPrefix(name, "sr") {
			continue
		}
		base := filepath.Join(blockRoot, name)
		sizeSectors, _ := strconv.ParseUint(readTrimmed(filepath.Join(base, "size")), 10, 64)
		rotationalValue := readTrimmed(filepath.Join(base, "queue", "rotational"))
		var rotational *bool
		if rotationalValue == "0" || rotationalValue == "1" {
			value := rotationalValue == "1"
			rotational = &value
		}
		serial := readTrimmed(filepath.Join(base, "device", "serial"))
		wwn := readTrimmed(filepath.Join(base, "device", "wwid"))
		vendor := readTrimmed(filepath.Join(base, "device", "vendor"))
		model := readTrimmed(filepath.Join(base, "device", "model"))
		if model == "" {
			model = fallbackBlockModel(name, vendor)
		}
		key := firstNonEmpty(iscsiBlockDeviceKey(sysRoot, base), serial, wwn, name)
		result = append(result, report.BlockDevice{
			Key:          key,
			DeviceName:   "/dev/" + name,
			DeviceKind:   blockDeviceKind(name),
			Vendor:       vendor,
			ModelName:    model,
			SerialNumber: serial,
			WWN:          wwn,
			SizeBytes:    sizeSectors * 512,
			Rotational:   rotational,
		})
	}
	return result, nil
}

func iscsiBlockDeviceKey(sysRoot, blockPath string) string {
	device, err := filepath.EvalSymlinks(filepath.Join(blockPath, "device"))
	if err != nil {
		return ""
	}
	scsiAddress := strings.Split(filepath.Base(device), ":")
	if len(scsiAddress) != 4 {
		return ""
	}
	lun, err := strconv.ParseUint(scsiAddress[3], 10, 64)
	if err != nil {
		return ""
	}
	for _, component := range strings.Split(filepath.Dir(device), string(filepath.Separator)) {
		sessionNumber, ok := strings.CutPrefix(component, "session")
		if !ok {
			continue
		}
		if _, err := strconv.ParseUint(sessionNumber, 10, 64); err != nil {
			continue
		}
		target := readTrimmed(filepath.Join(sysRoot, "class", "iscsi_session", component, "targetname"))
		if target != "" {
			return "iscsi:" + target + ":lun:" + strconv.FormatUint(lun, 10)
		}
	}
	return ""
}

func fallbackBlockModel(name, vendor string) string {
	vendor = strings.TrimSpace(vendor)
	if strings.EqualFold(vendor, "0x1af4") {
		return "Virtio Block Device (" + name + ")"
	}
	if vendor != "" {
		return vendor + " Block Device (" + name + ")"
	}
	return "Block Device (" + name + ")"
}

func blockDeviceKind(name string) string {
	switch {
	case strings.HasPrefix(name, "md"):
		return "raid"
	case strings.HasPrefix(name, "dm-"):
		return "virtual"
	case strings.HasPrefix(name, "mpath"):
		return "multipath"
	default:
		return "disk"
	}
}

func collectFilesystems(ctx context.Context) ([]report.Filesystem, []report.FilesystemMetrics, error) {
	partitions, err := disk.PartitionsWithContext(ctx, false)
	if err != nil {
		return nil, nil, fmt.Errorf("collect filesystem inventory: %w", err)
	}
	return collectFilesystemStats(partitions, filesystemUUIDs(), func(mountpoint string) (*disk.UsageStat, error) {
		return disk.UsageWithContext(ctx, mountpoint)
	})
}

func collectFilesystemStats(partitions []disk.PartitionStat, uuidByDevice map[string]string, usageForMountpoint func(string) (*disk.UsageStat, error)) ([]report.Filesystem, []report.FilesystemMetrics, error) {
	inventory := make([]report.Filesystem, 0, len(partitions))
	metrics := make([]report.FilesystemMetrics, 0, len(partitions))
	seenMountpoints := make(map[string]struct{})
	seenKeys := make(map[string]struct{})
	for _, partition := range partitions {
		if _, ok := seenMountpoints[partition.Mountpoint]; ok {
			continue
		}
		device := canonicalDevice(partition.Device)
		uuid := uuidByDevice[device]
		key := uuid
		if key == "" {
			key = partition.Device + "|" + partition.Mountpoint
		}
		if _, ok := seenKeys[key]; ok {
			continue
		}
		usage, err := usageForMountpoint(partition.Mountpoint)
		if err != nil {
			continue
		}
		seenMountpoints[partition.Mountpoint] = struct{}{}
		seenKeys[key] = struct{}{}
		inventory = append(inventory, report.Filesystem{
			Key:            key,
			UUID:           uuid,
			DeviceName:     partition.Device,
			FilesystemType: partition.Fstype,
			MountPoint:     partition.Mountpoint,
			MountOptions:   append([]string(nil), partition.Opts...),
		})
		metrics = append(metrics, report.FilesystemMetrics{
			FilesystemKey:  key,
			TotalBytes:     usage.Total,
			UsedBytes:      usage.Used,
			AvailableBytes: usage.Free,
			TotalInodes:    usage.InodesTotal,
			UsedInodes:     usage.InodesUsed,
		})
	}
	sort.Slice(inventory, func(i, j int) bool { return inventory[i].Key < inventory[j].Key })
	sort.Slice(metrics, func(i, j int) bool { return metrics[i].FilesystemKey < metrics[j].FilesystemKey })
	return inventory, metrics, nil
}

func filesystemUUIDs() map[string]string {
	result := make(map[string]string)
	paths, _ := filepath.Glob("/dev/disk/by-uuid/*")
	for _, path := range paths {
		device, err := filepath.EvalSymlinks(path)
		if err == nil {
			result[device] = filepath.Base(path)
		}
	}
	return result
}

func canonicalDevice(device string) string {
	resolved, err := filepath.EvalSymlinks(device)
	if err != nil {
		return device
	}
	return resolved
}

func (collector *Collector) collectNetwork(ctx context.Context) ([]report.NetworkInterface, []report.NetworkMetrics, error) {
	interfaces, err := gnet.InterfacesWithContext(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("collect network interfaces: %w", err)
	}
	counters, err := gnet.IOCountersWithContext(ctx, true)
	if err != nil {
		return nil, nil, fmt.Errorf("collect network counters: %w", err)
	}
	counterByName := make(map[string]gnet.IOCountersStat, len(counters))
	for _, counter := range counters {
		counterByName[counter.Name] = counter
	}
	inventory := make([]report.NetworkInterface, 0, len(interfaces))
	metrics := make([]report.NetworkMetrics, 0, len(interfaces))
	collector.mu.Lock()
	defer collector.mu.Unlock()
	for _, item := range interfaces {
		if containsString(item.Flags, "loopback") {
			continue
		}
		key := item.Name
		if item.HardwareAddr != "" {
			key += "|" + strings.ToLower(item.HardwareAddr)
		}
		addresses := make([]report.NetworkAddress, 0, len(item.Addrs))
		for _, address := range item.Addrs {
			addresses = append(addresses, report.NetworkAddress{Address: address.Addr, Scope: addressScope(address.Addr)})
		}
		inventory = append(inventory, report.NetworkInterface{
			Key:           key,
			Name:          item.Name,
			MACAddress:    item.HardwareAddr,
			MTU:           item.MTU,
			LinkSpeedMbps: readLinkSpeed(item.Name),
			Addresses:     addresses,
		})
		current := counterByName[item.Name]
		previous, hasPrevious := collector.previousNet[key]
		metric := report.NetworkMetrics{
			InterfaceKey: key,
			LinkUp:       containsString(item.Flags, "up"),
			RXBytesTotal: current.BytesRecv,
			TXBytesTotal: current.BytesSent,
		}
		if hasPrevious {
			metric.RXBytesDelta = counterDelta(current.BytesRecv, previous.BytesRecv)
			metric.TXBytesDelta = counterDelta(current.BytesSent, previous.BytesSent)
			metric.RXPacketsDelta = counterDelta(current.PacketsRecv, previous.PacketsRecv)
			metric.TXPacketsDelta = counterDelta(current.PacketsSent, previous.PacketsSent)
			metric.RXErrorsDelta = counterDelta(current.Errin, previous.Errin)
			metric.TXErrorsDelta = counterDelta(current.Errout, previous.Errout)
			metric.RXDroppedDelta = counterDelta(current.Dropin, previous.Dropin)
			metric.TXDroppedDelta = counterDelta(current.Dropout, previous.Dropout)
		}
		collector.previousNet[key] = current
		metrics = append(metrics, metric)
	}
	sort.Slice(inventory, func(i, j int) bool { return inventory[i].Key < inventory[j].Key })
	sort.Slice(metrics, func(i, j int) bool { return metrics[i].InterfaceKey < metrics[j].InterfaceKey })
	return inventory, metrics, nil
}

func addressScope(value string) string {
	ipValue, _, err := net.ParseCIDR(value)
	if err != nil {
		return "unknown"
	}
	switch {
	case ipValue.IsLoopback():
		return "host"
	case ipValue.IsLinkLocalUnicast(), ipValue.IsLinkLocalMulticast():
		return "link"
	case ipValue.IsPrivate():
		return "private"
	case ipValue.IsMulticast():
		return "multicast"
	case ipValue.IsGlobalUnicast():
		return "global"
	default:
		return "unknown"
	}
}

func isBridgeInterface(name string) bool {
	info, err := os.Stat(filepath.Join("/sys/class/net", name, "bridge"))
	return err == nil && info.IsDir()
}

func preferredBridgeIPv4(interfaces []report.NetworkInterface, isBridge func(string) bool) string {
	type candidate struct {
		address netip.Addr
		scope   int
	}
	candidates := make([]candidate, 0)
	for _, networkInterface := range interfaces {
		if !isBridge(networkInterface.Name) {
			continue
		}
		for _, networkAddress := range networkInterface.Addresses {
			prefix, err := netip.ParsePrefix(networkAddress.Address)
			if err != nil {
				continue
			}
			address := prefix.Addr().Unmap()
			if !address.Is4() {
				continue
			}
			scope := 3
			switch networkAddress.Scope {
			case "global":
				scope = 0
			case "private":
				scope = 1
			case "link":
				scope = 2
			}
			candidates = append(candidates, candidate{address: address, scope: scope})
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].scope != candidates[j].scope {
			return candidates[i].scope < candidates[j].scope
		}
		return candidates[i].address.Compare(candidates[j].address) < 0
	})
	if len(candidates) == 0 {
		return ""
	}
	return candidates[0].address.String()
}

func readLinkSpeed(name string) int {
	value, err := strconv.Atoi(readTrimmed(filepath.Join("/sys/class/net", name, "speed")))
	if err != nil || value < 0 {
		return 0
	}
	return value
}

func counterDelta(current, previous uint64) uint64 {
	if current < previous {
		return 0
	}
	return current - previous
}

func readTrimmed(path string) string {
	content, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(content))
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
