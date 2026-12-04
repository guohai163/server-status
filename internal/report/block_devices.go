package report

import (
	"slices"
	"strconv"
	"strings"
)

// DisambiguateBlockDeviceKeys uses device paths to distinguish colliding identifiers.
func DisambiguateBlockDeviceKeys(devices []BlockDevice) {
	disambiguateBlockDeviceKeys(devices, blockDeviceKeyCounts(devices))
}

func blockDeviceKeyCounts(devices []BlockDevice) map[string]int {
	counts := make(map[string]int, len(devices))
	for _, device := range devices {
		counts[strings.TrimSpace(device.Key)]++
	}
	return counts
}

func disambiguateBlockDeviceKeys(devices []BlockDevice, keys map[string]int) {
	for index := range devices {
		device := &devices[index]
		key := strings.TrimSpace(device.Key)
		if key == "" || keys[key] == 1 {
			continue
		}
		// Keep the original duplicate key reserved so it cannot identify the wrong disk.
		fallback := key + "|" + strings.TrimSpace(device.DeviceName)
		if device.RAIDPassthrough {
			fallback += "|" + strings.TrimSpace(device.SMARTDeviceType)
		}
		device.Key = fallback
		for suffix := 2; keys[device.Key] > 0; suffix++ {
			device.Key = fallback + "|" + strconv.Itoa(suffix)
		}
		keys[device.Key] = 1
	}
}

// RepairLegacyBlockDeviceKeys lets an older Agent with duplicate device keys
// report successfully and receive its update. SMART samples with ambiguous keys
// cannot be reliably attributed to a device and are omitted.
func (r *Report) RepairLegacyBlockDeviceKeys() bool {
	devices := r.Inventory.BlockDevices
	health := r.Metrics.StorageHealth
	if len(devices) > 4096 {
		return false
	}
	keys := blockDeviceKeyCounts(devices)
	if keys[""] != 0 || !slices.ContainsFunc(devices, func(device BlockDevice) bool {
		return keys[strings.TrimSpace(device.Key)] > 1
	}) {
		return false
	}
	fingerprint, err := InventoryFingerprint(r.Inventory)
	if err != nil || fingerprint != r.InventoryFingerprint {
		return false
	}
	if err := validateMetrics(r.Inventory, r.Metrics); err != nil {
		return false
	}
	disambiguateBlockDeviceKeys(devices, keys)
	r.Metrics.StorageHealth = slices.DeleteFunc(health, func(sample StorageHealth) bool {
		return keys[strings.TrimSpace(sample.BlockDeviceKey)] > 1
	})
	r.InventoryFingerprint, err = InventoryFingerprint(r.Inventory)
	return err == nil
}
