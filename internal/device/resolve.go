package device

import (
	"fmt"

	"github.com/danielpaulus/go-ios/ios"
)

// FromRSD 依 tunnel 資訊建立可連線 RSD 的 DeviceEntry。
func FromRSD(udid, address string, rsdPort int, userspace bool, userspacePort int) (ios.DeviceEntry, error) {
	if udid == "" {
		var err error
		device, err := ios.GetDevice("")
		if err != nil {
			return ios.DeviceEntry{}, fmt.Errorf("找不到裝置: %w", err)
		}
		udid = device.Properties.SerialNumber
	}

	device, err := ios.GetDevice(udid)
	if err != nil {
		return ios.DeviceEntry{}, fmt.Errorf("找不到裝置 %s: %w", udid, err)
	}

	if userspace {
		device.UserspaceTUN = true
		device.UserspaceTUNHost = ios.HttpApiHost()
		device.UserspaceTUNPort = userspacePort
	}

	rsdService, err := ios.NewWithAddrPortDevice(address, rsdPort, device)
	if err != nil {
		return ios.DeviceEntry{}, fmt.Errorf("無法連線 RSD %s:%d: %w", address, rsdPort, err)
	}
	defer rsdService.Close()

	rsdProvider, err := rsdService.Handshake()
	if err != nil {
		return ios.DeviceEntry{}, fmt.Errorf("RSD handshake 失敗: %w", err)
	}

	resolved, err := ios.GetDeviceWithAddress(udid, address, rsdProvider)
	if err != nil {
		return ios.DeviceEntry{}, fmt.Errorf("取得 RSD device 失敗: %w", err)
	}
	resolved.UserspaceTUN = device.UserspaceTUN
	resolved.UserspaceTUNHost = device.UserspaceTUNHost
	resolved.UserspaceTUNPort = device.UserspaceTUNPort
	return resolved, nil
}
