package agent

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/guohai/server-status/internal/report"
	"github.com/shirou/gopsutil/v4/common"
	"github.com/shirou/gopsutil/v4/disk"
)

func TestCollectBlockDevicesUsesISCSITargetAndLUN(t *testing.T) {
	root := t.TempDir()
	blockRoot := filepath.Join(root, "block")
	sessionRoot := filepath.Join(root, "class", "iscsi_session")
	const sharedWWID = "naa.60000000000000000e00000000010001"
	fixtures := []struct {
		name, session, address, target, key string
	}{
		{"sdb", "session6", "7:0:0:1", "iqn.2019-10.io.longhorn:pvc-one", "iscsi:iqn.2019-10.io.longhorn:pvc-one:lun:1"},
		{"sdc", "session44", "8:0:0:1", "iqn.2019-10.io.longhorn:pvc-two", "iscsi:iqn.2019-10.io.longhorn:pvc-two:lun:1"},
		{"sdd", "session44", "8:0:0:2", "iqn.2019-10.io.longhorn:pvc-two", "iscsi:iqn.2019-10.io.longhorn:pvc-two:lun:2"},
		{"sde", "host9", "9:0:0:1", "", sharedWWID},
	}
	for _, fixture := range fixtures {
		block := filepath.Join(blockRoot, fixture.name)
		device := filepath.Join(root, "devices", fixture.session, "target", fixture.address)
		for _, directory := range []string{block, device, filepath.Join(sessionRoot, fixture.session)} {
			if err := os.MkdirAll(directory, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Symlink(device, filepath.Join(block, "device")); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(device, "wwid"), []byte(sharedWWID+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if fixture.target != "" {
			if err := os.WriteFile(filepath.Join(sessionRoot, fixture.session, "targetname"), []byte(fixture.target+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}

	devices, err := collectBlockDevices(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != len(fixtures) {
		t.Fatalf("got %d block devices, want %d", len(devices), len(fixtures))
	}
	for index, fixture := range fixtures {
		device := devices[index]
		if device.Key != fixture.key || device.WWN != sharedWWID {
			t.Errorf("%s: got key %q and WWID %q, want %q and %q", fixture.name, device.Key, device.WWN, fixture.key, sharedWWID)
		}
	}
}

func TestParseDMIMemoryModules(t *testing.T) {
	input := `
Memory Device
	Size: 16 GB
	Locator: DIMM_A1
	Manufacturer: Example
	Part Number: MEM-16G
	Serial Number: ABC123
	Type: DDR4
	Configured Memory Speed: 3200 MT/s
Memory Device
	Size: No Module Installed
	Locator: DIMM_A2
`
	modules := parseDMIMemoryModules(input)
	if len(modules) != 1 {
		t.Fatalf("expected 1 module, got %d", len(modules))
	}
	if modules[0].Key != "DIMM_A1" || modules[0].SizeBytes != 16*1024*1024*1024 || modules[0].SpeedMTs != 3200 {
		t.Fatalf("unexpected module: %+v", modules[0])
	}
}

func TestCounterDeltaHandlesReset(t *testing.T) {
	if got := counterDelta(150, 100); got != 50 {
		t.Fatalf("expected delta 50, got %d", got)
	}
	if got := counterDelta(10, 100); got != 0 {
		t.Fatalf("counter reset should produce zero, got %d", got)
	}
}

func TestAddressScope(t *testing.T) {
	tests := map[string]string{
		"127.0.0.1/8":    "host",
		"169.254.1.1/16": "link",
		"10.0.0.1/24":    "private",
		"8.8.8.8/32":     "global",
	}
	for address, expected := range tests {
		if got := addressScope(address); got != expected {
			t.Errorf("scope for %s: expected %s, got %s", address, expected, got)
		}
	}
}

func TestPreferredBridgeIPv4(t *testing.T) {
	interfaces := []report.NetworkInterface{
		{Name: "eno1", Addresses: []report.NetworkAddress{{Address: "10.100.119.241/24", Scope: "private"}}},
		{Name: "vmbr0", Addresses: []report.NetworkAddress{
			{Address: "2001:db8::1/64", Scope: "global"},
			{Address: "10.100.119.183/24", Scope: "private"},
		}},
	}
	isBridge := func(name string) bool { return name == "vmbr0" }
	if got := preferredBridgeIPv4(interfaces, isBridge); got != "10.100.119.183" {
		t.Fatalf("expected bridge IPv4, got %q", got)
	}
	if got := preferredBridgeIPv4(interfaces, func(string) bool { return false }); got != "" {
		t.Fatalf("expected no preferred address without a bridge, got %q", got)
	}
}

func TestLinuxReportedPlatform(t *testing.T) {
	tests := []struct {
		name, platform, version, osRelease, wantPlatform, wantVersion string
	}{
		{
			name: "Ubuntu misidentified as Debian", platform: "debian", version: "forky/sid",
			osRelease:    "PRETTY_NAME=\"Ubuntu 26.10\"\nVERSION_ID=\"26.10\"\nID=ubuntu\nID_LIKE=debian\n",
			wantPlatform: "ubuntu", wantVersion: "26.10",
		},
		{
			name: "Debian testing", platform: "debian", version: "forky/sid",
			osRelease: "ID=debian\nVERSION_CODENAME=forky\n", wantPlatform: "debian", wantVersion: "forky/sid",
		},
		{
			name: "derivative without version", platform: "debian", version: "forky/sid",
			osRelease: "ID='example'\nID_LIKE=debian\n", wantPlatform: "example",
		},
		{
			name: "legacy Debian", platform: "debian", version: "7.11",
			wantPlatform: "debian", wantVersion: "7.11",
		},
		{
			name: "other gopsutil platform", platform: "redhat", version: "9.6",
			osRelease: "ID=rhel\nVERSION_ID=9.6\n", wantPlatform: "redhat", wantVersion: "9.6",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			etcDir := t.TempDir()
			if tt.osRelease != "" {
				if err := os.WriteFile(filepath.Join(etcDir, "os-release"), []byte(tt.osRelease), 0644); err != nil {
					t.Fatal(err)
				}
			}
			ctx := context.WithValue(t.Context(), common.EnvKey, common.EnvMap{common.HostEtcEnvKey: etcDir})
			platform, version := linuxReportedPlatform(ctx, tt.platform, tt.version)
			if platform != tt.wantPlatform || version != tt.wantVersion {
				t.Fatalf("got %q %q, want %q %q", platform, version, tt.wantPlatform, tt.wantVersion)
			}
		})
	}
}

func TestClassifyMachineType(t *testing.T) {
	if got := classifyMachineType("guest"); got != "virtual" {
		t.Fatalf("guest classified as %q", got)
	}
	for _, role := range []string{"host", ""} {
		if got := classifyMachineType(role); got != "physical" {
			t.Fatalf("role %q classified as %q", role, got)
		}
	}
}

func TestFormatSystemModel(t *testing.T) {
	tests := []struct {
		name, productName, productSKU, want string
	}{
		{name: "product and SKU", productName: "ThinkSystem SR630", productSKU: "7X02CTO1WW", want: "ThinkSystem SR630 -[7X02CTO1WW]-"},
		{name: "product only", productName: "PowerEdge R650", want: "PowerEdge R650"},
		{name: "unavailable product", productName: "Not Specified", productSKU: "7X02CTO1WW", want: ""},
		{name: "unavailable SKU", productName: "ThinkSystem SR630", productSKU: "None", want: "ThinkSystem SR630"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := formatSystemModel(test.productName, test.productSKU); got != test.want {
				t.Fatalf("formatSystemModel() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestBlockDeviceKind(t *testing.T) {
	if blockDeviceKind("md0") != "raid" || blockDeviceKind("dm-0") != "virtual" || blockDeviceKind("nvme0n1") != "disk" {
		t.Fatal("block device kind classification is incorrect")
	}
}

func TestFallbackBlockModel(t *testing.T) {
	if got := fallbackBlockModel("vda", "0x1af4"); got != "Virtio Block Device (vda)" {
		t.Fatalf("unexpected virtio fallback model: %s", got)
	}
	if got := fallbackBlockModel("sda", ""); got != "Block Device (sda)" {
		t.Fatalf("unexpected generic fallback model: %s", got)
	}
}

func TestDiskCounterDeltaAggregation(t *testing.T) {
	collector := NewCollector()
	collector.previousDisk["sda"] = disk.IOCountersStat{ReadBytes: 100, WriteBytes: 200, ReadCount: 4, WriteCount: 8}
	metric := aggregateDiskCounters(collector.previousDisk, []string{"sda"}, map[string]disk.IOCountersStat{
		"sda": {ReadBytes: 160, WriteBytes: 290, ReadCount: 7, WriteCount: 10},
	})
	if metric.ReadBytesDelta != 60 || metric.WriteBytesDelta != 90 || metric.ReadOpsDelta != 3 || metric.WriteOpsDelta != 2 {
		t.Fatalf("unexpected disk deltas: %+v", metric)
	}
}

func TestCollectDiskIgnoresRAIDPassthroughPseudoDevices(t *testing.T) {
	collector := NewCollector()
	metric, err := collector.collectDisk(t.Context(), []report.BlockDevice{{
		Key: "raid-member", DeviceName: "/dev/bus/0", DeviceKind: "disk", RAIDPassthrough: true,
	}})
	if err != nil {
		t.Fatal(err)
	}
	if metric != (report.DiskMetrics{}) {
		t.Fatalf("unexpected disk counters for a RAID passthrough member: %+v", metric)
	}
}

func TestCollectFilesystemStatsDeduplicatesUUID(t *testing.T) {
	partitions := []disk.PartitionStat{
		{Device: "/dev/sdb1", Mountpoint: "/data0", Fstype: "ext4"},
		{Device: "/dev/sdb1", Mountpoint: "/log0", Fstype: "ext4"},
		{Device: "/dev/sdb1", Mountpoint: "/backup0", Fstype: "ext4"},
	}
	usageCalls := 0
	inventory, metrics, err := collectFilesystemStats(partitions, map[string]string{
		"/dev/sdb1": "f5dbe7ae-4f59-4731-aa7a-6ab4595dab77",
	}, func(string) (*disk.UsageStat, error) {
		usageCalls++
		return &disk.UsageStat{Total: 1000, Used: 400, Free: 600}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(inventory) != 1 || len(metrics) != 1 || usageCalls != 1 {
		t.Fatalf("expected one filesystem sample, got inventory=%d metrics=%d usage_calls=%d", len(inventory), len(metrics), usageCalls)
	}
	if inventory[0].Key != "f5dbe7ae-4f59-4731-aa7a-6ab4595dab77" || inventory[0].MountPoint != "/data0" {
		t.Fatalf("unexpected filesystem: %+v", inventory[0])
	}
}

func TestCollectFilesystemStatsRetriesDuplicateUUIDAfterUsageFailure(t *testing.T) {
	partitions := []disk.PartitionStat{
		{Device: "/dev/sdb1", Mountpoint: "/data0", Fstype: "ext4"},
		{Device: "/dev/sdb1", Mountpoint: "/log0", Fstype: "ext4"},
	}
	inventory, metrics, err := collectFilesystemStats(partitions, map[string]string{
		"/dev/sdb1": "filesystem-uuid",
	}, func(mountpoint string) (*disk.UsageStat, error) {
		if mountpoint == "/data0" {
			return nil, errors.New("unavailable")
		}
		return &disk.UsageStat{Total: 1000, Used: 400, Free: 600}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(inventory) != 1 || len(metrics) != 1 || inventory[0].MountPoint != "/log0" {
		t.Fatalf("expected fallback mountpoint, got inventory=%+v metrics=%+v", inventory, metrics)
	}
}

func TestParseNVIDIASMIMultipleGPUs(t *testing.T) {
	inventory, metrics := parseNVIDIASMI(`GPU-b, NVIDIA RTX 4090, 1, 88, 16384, 24564, 72
GPU-a, NVIDIA GeForce RTX 3060, 0, 37, 2048, 12288, 51
`)
	if len(inventory) != 2 || len(metrics) != 2 {
		t.Fatalf("expected two GPUs, got inventory=%d metrics=%d", len(inventory), len(metrics))
	}
	if inventory[0].UUID != "GPU-a" || inventory[0].Index != 0 || inventory[0].MemoryTotalBytes != 12288*1024*1024 {
		t.Fatalf("unexpected first GPU: %+v", inventory[0])
	}
	if metrics[1].GPUKey != "GPU-b" || metrics[1].UtilizationPercent != 88 || metrics[1].MemoryUsedBytes != 16384*1024*1024 {
		t.Fatalf("unexpected second GPU metrics: %+v", metrics[1])
	}
	if metrics[0].TemperatureCelsius == nil || *metrics[0].TemperatureCelsius != 51 {
		t.Fatalf("unexpected GPU temperature: %+v", metrics[0])
	}
}

func TestParseNVIDIASMISkipsUnavailableRows(t *testing.T) {
	inventory, metrics := parseNVIDIASMI("malformed,row\nGPU-a, NVIDIA GPU, 0, [N/A], 0, 8192, 50\nGPU-b, NVIDIA GPU, 1, 50, 1024, 8192, 60\n")
	if len(inventory) != 1 || len(metrics) != 1 || inventory[0].UUID != "GPU-b" {
		t.Fatalf("expected malformed and unavailable rows to be skipped: inventory=%+v metrics=%+v", inventory, metrics)
	}
}

func TestParseNVIDIASMIKeepsGPUWithoutTemperature(t *testing.T) {
	inventory, metrics := parseNVIDIASMI("GPU-a, NVIDIA GPU, 0, 50, 1024, 8192, [N/A]\n")
	if len(inventory) != 1 || len(metrics) != 1 || metrics[0].TemperatureCelsius != nil {
		t.Fatalf("expected GPU metrics without an unavailable temperature: inventory=%+v metrics=%+v", inventory, metrics)
	}
}
