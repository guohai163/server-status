package agent

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/guohai/server-status/internal/report"
)

func TestParseSMARTScanIncludesRAIDPassthroughDevices(t *testing.T) {
	devices := parseSMARTScan([]byte(`{
  "devices": [
    {"name":"/dev/sda","type":"sat","protocol":"ATA"},
    {"name":"/dev/bus/0","type":"megaraid,0","protocol":"SCSI"},
    {"name":"/dev/bus/0","type":"megaraid,1","protocol":"SCSI"}
  ]
}`))
	if len(devices) != 3 || devices[1].Type != "megaraid,0" || devices[2].Type != "megaraid,1" {
		t.Fatalf("unexpected SMART scan: %+v", devices)
	}
}

func TestSMARTCTLDeviceArgsIncludeBackgroundLogForSCSIAndSAS(t *testing.T) {
	tests := []struct {
		name     string
		device   smartDevice
		expected []string
	}{
		{
			name:     "SCSI RAID passthrough",
			device:   smartDevice{Name: "/dev/bus/0", Type: "megaraid,10", Protocol: "SCSI"},
			expected: []string{"--all", "--json=o", "--nocheck=standby", "--log=background", "--device=megaraid,10", "/dev/bus/0"},
		},
		{
			name:     "SAS protocol",
			device:   smartDevice{Name: "/dev/sda", Protocol: " sas "},
			expected: []string{"--all", "--json=o", "--nocheck=standby", "--log=background", "/dev/sda"},
		},
		{
			name:     "ATA device",
			device:   smartDevice{Name: "/dev/sdb", Type: "sat", Protocol: "ATA"},
			expected: []string{"--all", "--json=o", "--nocheck=standby", "--device=sat", "/dev/sdb"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if args := smartctlDeviceArgs(test.device); !reflect.DeepEqual(args, test.expected) {
				t.Fatalf("unexpected smartctl arguments: got %q, want %q", args, test.expected)
			}
		})
	}
}

func TestSMARTATAHealthRiskAndCounters(t *testing.T) {
	document, err := parseSMARTDocument([]byte(`{
  "smartctl":{"exit_status":64},
  "device":{"name":"/dev/sda","type":"sat","protocol":"ATA"},
  "model_name":"Example SSD","serial_number":"ATA-1",
  "smart_support":{"available":true,"enabled":true},
  "smart_status":{"passed":true},
	  "temperature":{"current":41},
	  "power_on_time":{"hours":12345},
	  "logical_block_size":512,
	  "ata_smart_error_log":{"summary":{"count":2}},
	  "ata_smart_attributes":{"table":[
	    {"id":1,"name":"Raw_Read_Error_Rate","value":100,"raw":{"value":7}},
	    {"id":5,"name":"Reallocated_Sector_Ct","value":99,"raw":{"value":3}},
	    {"id":197,"name":"Current_Pending_Sector","value":100,"raw":{"value":0}},
	    {"id":198,"name":"Offline_Uncorrectable","value":100,"raw":{"value":0}},
	    {"id":241,"name":"Total_LBAs_Written","value":100,"raw":{"value":123456789}}
  ]}
}`))
	if err != nil {
		t.Fatal(err)
	}
	metric := storageHealthFromSMART("ATA-1", document)
	if metric.RiskLevel != "warning" || metric.PowerOnHours == nil || *metric.PowerOnHours != 12345 {
		t.Fatalf("unexpected ATA health: %+v", metric)
	}
	if metric.ReadErrorRateNormalized == nil || *metric.ReadErrorRateNormalized != 100 || metric.ReadErrorRateRaw == nil || *metric.ReadErrorRateRaw != 7 {
		t.Fatalf("unexpected ATA read error rate: %+v", metric)
	}
	if metric.ReallocatedSectors == nil || *metric.ReallocatedSectors != 3 || metric.ErrorCount == nil || *metric.ErrorCount != 2 {
		t.Fatalf("unexpected ATA counters: %+v", metric)
	}
	if metric.HostWritesBytes == nil || *metric.HostWritesBytes != 123456789*512 {
		t.Fatalf("unexpected ATA host writes: %+v", metric)
	}
}

func TestSMARTNVMeCriticalHealth(t *testing.T) {
	document, err := parseSMARTDocument([]byte(`{
  "smartctl":{"exit_status":0},
  "device":{"name":"/dev/nvme0","type":"nvme","protocol":"NVMe"},
  "model_name":"Example NVMe","serial_number":"NVME-1",
  "smart_support":{"available":true,"enabled":true},
  "smart_status":{"passed":false},
  "nvme_smart_health_information_log":{
    "critical_warning":1,"temperature":57,"percentage_used":101,
	    "media_errors":4,"num_err_log_entries":8,"power_on_hours":2200,
	    "data_units_written":{"value":12345678,"string":"6.32 TB"}
  }
}`))
	if err != nil {
		t.Fatal(err)
	}
	metric := storageHealthFromSMART("NVME-1", document)
	if metric.RiskLevel != "critical" || metric.SMARTStatus != "failed" {
		t.Fatalf("unexpected NVMe risk: %+v", metric)
	}
	if metric.ErrorCount == nil || *metric.ErrorCount != 4 || metric.PercentageUsed == nil || *metric.PercentageUsed != 101 {
		t.Fatalf("unexpected NVMe counters: %+v", metric)
	}
	if metric.HostWritesBytes == nil || *metric.HostWritesBytes != 12345678*512000 {
		t.Fatalf("unexpected NVMe host writes: %+v", metric)
	}
}

func TestATAHostWritesRequiresKnownUnits(t *testing.T) {
	document, err := parseSMARTDocument([]byte(`{
  "device":{"name":"/dev/sda","type":"sat","protocol":"ATA"},
  "model_name":"Example SSD","serial_number":"ATA-1",
  "ata_smart_attributes":{"table":[
    {"id":241,"name":"Total_LBAs_Written","value":100,"raw":{"value":123456789}}
  ]}
}`))
	if err != nil {
		t.Fatal(err)
	}
	if metric := storageHealthFromSMART("ATA-1", document); metric.HostWritesBytes != nil {
		t.Fatalf("host writes with unknown units must be omitted: %+v", metric)
	}
}

func TestSMARTHostWritesRejectsOverflow(t *testing.T) {
	document, err := parseSMARTDocument([]byte(`{
  "device":{"name":"/dev/nvme0","type":"nvme","protocol":"NVMe"},
  "model_name":"Example NVMe","serial_number":"NVME-1",
  "nvme_smart_health_information_log":{
    "data_units_written":{"value":18014398509481984}
  }
}`))
	if err != nil {
		t.Fatal(err)
	}
	if math.MaxInt64/nvmeDataUnitBytes >= 18014398509481984 {
		t.Fatal("test fixture no longer overflows the supported storage range")
	}
	if metric := storageHealthFromSMART("NVME-1", document); metric.HostWritesBytes != nil {
		t.Fatalf("overflowing host writes must be omitted: %+v", metric)
	}
}

func TestSMARTSCSIHealthCounters(t *testing.T) {
	document, err := parseSMARTDocument([]byte(`{
  "smartctl":{"exit_status":0,"output":["Non-medium error count:       41"]},
  "device":{"name":"/dev/bus/1","type":"megaraid,11","protocol":"SCSI"},
  "scsi_vendor":"TOSHIBA","scsi_product":"MG03SCA200","serial_number":"SAS-1",
  "smart_support":{"available":true,"enabled":true},"smart_status":{"passed":true},
  "scsi_grown_defect_list":0,
  "scsi_error_counter_log":{
    "read":{"errors_corrected_by_eccfast":2,"errors_corrected_by_eccdelayed":3,"total_uncorrected_errors":0},
    "write":{"errors_corrected_by_eccfast":4,"errors_corrected_by_eccdelayed":0,"total_uncorrected_errors":0},
    "verify":{"errors_corrected_by_eccfast":0,"errors_corrected_by_eccdelayed":5,"total_uncorrected_errors":0}
  }
}`))
	if err != nil {
		t.Fatal(err)
	}
	metric := storageHealthFromSMART("SAS-1", document)
	if metric.ErrorCount == nil || *metric.ErrorCount != 0 ||
		metric.SCSIGrownDefects == nil || *metric.SCSIGrownDefects != 0 ||
		metric.SCSIECCCorrected == nil || *metric.SCSIECCCorrected != 14 ||
		metric.SCSINonMediumErrors == nil || *metric.SCSINonMediumErrors != 41 {
		t.Fatalf("unexpected SCSI counters: %+v", metric)
	}
	if metric.RiskLevel != "healthy" || len(metric.RiskReasons) != 0 {
		t.Fatalf("cumulative SCSI ECC/non-medium counters caused a warning: %+v", metric)
	}
	document.SCSIGrownDefects = "1"
	metric = storageHealthFromSMART("SAS-1", document)
	if metric.RiskLevel != "warning" || !hasStorageRiskReason(metric.RiskReasons, "scsi_grown_defects") {
		t.Fatalf("SCSI grown defect did not cause a warning: %+v", metric)
	}
}

func hasStorageRiskReason(reasons []string, expected string) bool {
	for _, reason := range reasons {
		if reason == expected {
			return true
		}
	}
	return false
}

func TestMergeSMARTAddsRAIDMember(t *testing.T) {
	document, err := parseSMARTDocument([]byte(`{
  "smartctl":{"exit_status":0},
  "device":{"name":"/dev/bus/0","type":"megaraid,4","protocol":"SCSI"},
  "scsi_vendor":"SEAGATE","scsi_product":"ST1200MM0009","serial_number":"RAID-DISK-4",
  "user_capacity":{"bytes":1200243695616},
  "smart_support":{"available":true,"enabled":true},"smart_status":{"passed":true}
}`))
	if err != nil {
		t.Fatal(err)
	}
	devices, health := mergeSMARTSamples(nil, []smartSample{{device: document.Device, doc: document, ok: true}})
	if len(devices) != 1 || len(health) != 1 || !devices[0].RAIDPassthrough || devices[0].SMARTDeviceType != "megaraid,4" {
		t.Fatalf("unexpected RAID SMART merge: devices=%+v health=%+v", devices, health)
	}
}

func TestMergeSMARTKeepsDuplicateIdentifiersOnTheirOwnDevices(t *testing.T) {
	const sharedWWID = "shared"
	inventory := []report.BlockDevice{
		{Key: sharedWWID, WWN: sharedWWID, DeviceName: "/dev/sdb", SizeBytes: 5000},
		{Key: sharedWWID, WWN: sharedWWID, DeviceName: "/dev/sdc", SizeBytes: 2000},
		{Key: sharedWWID + "|/dev/sdc", DeviceName: "/dev/sdd", SizeBytes: 1000},
	}
	document := smartctlDocument{
		Device: smartDevice{Name: "/dev/sdc"}, LogicalUnitID: sharedWWID,
	}
	document.UserCapacity.Bytes = "2000"
	devices, health := mergeSMARTSamples(inventory, []smartSample{{device: document.Device, doc: document, ok: true}})
	if len(devices) != 3 || len(health) != 1 {
		t.Fatalf("unexpected merged counts: devices=%+v health=%+v", devices, health)
	}
	byName := make(map[string]report.BlockDevice, len(devices))
	keys := make(map[string]bool, len(devices))
	for _, device := range devices {
		byName[device.DeviceName] = device
		if keys[device.Key] {
			t.Fatalf("duplicate device key %q", device.Key)
		}
		keys[device.Key] = true
	}
	if byName["/dev/sdb"].SizeBytes != 5000 || health[0].BlockDeviceKey != byName["/dev/sdc"].Key {
		t.Fatalf("SMART sample matched the wrong device: devices=%+v health=%+v", devices, health)
	}
	if byName["/dev/sdd"].Key != inventory[2].Key {
		t.Fatalf("unique device key changed: %+v", byName["/dev/sdd"])
	}
}

func TestCollectHWMONTemperatures(t *testing.T) {
	root := t.TempDir()
	chip := filepath.Join(root, "hwmon0")
	if err := os.Mkdir(chip, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"name":        "coretemp\n",
		"temp1_label": "Package id 0\n",
		"temp1_input": "53500\n",
		"temp1_max":   "90000\n",
		"temp1_crit":  "105000\n",
	}
	for name, value := range files {
		if err := os.WriteFile(filepath.Join(chip, name), []byte(value), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	metrics := collectHWMONTemperatures(root)
	if len(metrics) != 1 || metrics[0].Component != "cpu" || metrics[0].TemperatureCelsius != 53.5 {
		t.Fatalf("unexpected hwmon metrics: %+v", metrics)
	}
	if metrics[0].HighCelsius == nil || *metrics[0].HighCelsius != 90 || metrics[0].CriticalCelsius == nil || *metrics[0].CriticalCelsius != 105 {
		t.Fatalf("unexpected hwmon thresholds: %+v", metrics[0])
	}
}

func TestCollectHWMONSensorsScalesValuesAndReadsStatus(t *testing.T) {
	root := t.TempDir()
	chip := filepath.Join(root, "hwmon0")
	if err := os.Mkdir(chip, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"name":         "nct6775\n",
		"fan1_label":   "System Fan\n",
		"fan1_input":   "4200\n",
		"fan1_min":     "1200\n",
		"fan1_alarm":   "1\n",
		"fan2_input":   "-1\n",
		"in0_input":    "12100\n",
		"curr1_input":  "2500\n",
		"power1_input": "85000000\n",
		"power1_crit":  "120000000\n",
	}
	for name, value := range files {
		if err := os.WriteFile(filepath.Join(chip, name), []byte(value), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	metrics := collectHWMONSensors(root)
	if len(metrics) != 4 {
		t.Fatalf("expected four valid hwmon sensors, got %+v", metrics)
	}
	byType := make(map[string]report.HardwareSensorMetric, len(metrics))
	for _, metric := range metrics {
		byType[metric.SensorType] = metric
	}
	fan := byType["fan"]
	if fan.Label != "System Fan" || fan.Value != 4200 || fan.MinValue == nil || *fan.MinValue != 1200 || !fan.Alarm || fan.Fault {
		t.Fatalf("unexpected fan metric: %+v", fan)
	}
	if byType["voltage"].Value != 12.1 || byType["current"].Value != 2.5 {
		t.Fatalf("unexpected electrical sensor scaling: %+v", byType)
	}
	power := byType["power"]
	if power.Value != 85 || power.CriticalValue == nil || *power.CriticalValue != 120 {
		t.Fatalf("unexpected power metric: %+v", power)
	}
}
