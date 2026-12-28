/*
 *  Copyright (c) Huawei Technologies Co., Ltd. 2026-2026. All rights reserved.
 *
 *  Licensed under the Apache License, Version 2.0 (the "License");
 *  you may not use this file except in compliance with the License.
 *  You may obtain a copy of the License at
 *
 *       http://www.apache.org/licenses/LICENSE-2.0
 *
 *  Unless required by applicable law or agreed to in writing, software
 *  distributed under the License is distributed on an "AS IS" BASIS,
 *  WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 *  See the License for the specific language governing permissions and
 *  limitations under the License.
 */

package scanner

import (
	"context"
	"testing"

	"github.com/agiledragon/gomonkey/v2"
	"github.com/stretchr/testify/assert"

	"github.com/Huawei/eSDK_K8S_Plugin/v4/connector"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/connector/nvme"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/csi/app"
	cfg "github.com/Huawei/eSDK_K8S_Plugin/v4/csi/app/config"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/pkg/constants"
)

// stubNVMeScannerDeps patches all external dependencies of NVMeScanner.Scan
// for the "single portal, already connected, scan succeeds" scenario.
// Returns a cleanup func that restores all originals.
func stubNVMeScannerDeps(t *testing.T, transport string, enableRoCEConnect bool) func() {
	t.Helper()

	origGetSubSysInfo := connector.GetSubSysInfo
	origDoScanNVMeDevice := connector.DoScanNVMeDevice
	origGetGlobalConfig := app.GetGlobalConfig

	connector.GetSubSysInfo = func(ctx context.Context) (map[string]interface{}, error) {
		return map[string]interface{}{
			"Subsystems": []interface{}{
				map[string]interface{}{
					"NQN":   "nqn.test:sn-12345",
					"Paths": []interface{}{map[string]interface{}{"Name": "nvme0", "Transport": transport, "State": "live", "Address": "traddr=10.0.0.1"}},
				},
			},
		}, nil
	}
	connector.DoScanNVMeDevice = func(ctx context.Context, devicePort string) error { return nil }

	mockCfg := cfg.MockCompletedConfig()
	mockCfg.EnableRoCEConnect = enableRoCEConnect
	app.GetGlobalConfig = func() *cfg.CompletedConfig { return mockCfg }

	p := gomonkey.NewPatches()
	p.ApplyFuncReturn(nvme.EnsureConnected, map[string]string{"10.0.0.1:4420": "nqn.test:sn-12345"}, nil)
	p.ApplyFuncReturn(nvme.GetSubSysPaths, []interface{}{
		map[string]interface{}{"Name": "nvme0", "Transport": transport, "State": "live", "Address": "traddr=10.0.0.1"},
	})
	p.ApplyFuncReturn(nvme.GetSubSysPort, "nvme0")
	p.ApplyFuncReturn(connector.GetNVMeDevice, "nvme0n1", nil)

	return func() {
		p.Reset()
		connector.GetSubSysInfo = origGetSubSysInfo
		connector.DoScanNVMeDevice = origDoScanNVMeDevice
		app.GetGlobalConfig = origGetGlobalConfig
	}
}

// TestNVMeScanner_Scan_HappyPath covers three scenarios that share identical
// mock setup except for Protocol and EnableRoCEConnect:
//   - RoCE-NVMe with EnableRoCEConnect=true (connect path)
//   - RoCE-NVMe with EnableRoCEConnect=false (skip-connect, rely on session pre-check)
//   - TCP-NVMe with EnableRoCEConnect=false (skip-connect)
func TestNVMeScanner_Scan_HappyPath(t *testing.T) {
	tests := []struct {
		name              string
		protocol          string
		transport         string
		enableRoCEConnect bool
	}{
		{"RoCE_EnableRoCEConnectTrue", constants.ProtocolRoceNVMe, "rdma", true},
		{"RoCE_EnableRoCEConnectFalse", constants.ProtocolRoceNVMe, "rdma", false},
		{"TCP_EnableRoCEConnectFalse", constants.ProtocolTCPNVMe, "tcp", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			lunInfo := NVMeLunInfo{
				TgtPortals: []string{"10.0.0.1:4420"},
				TgtLunGuid: "guid-001",
				Protocol:   tt.protocol,
			}

			cleanup := stubNVMeScannerDeps(t, tt.transport, tt.enableRoCEConnect)
			defer cleanup()

			// act
			err := (&NVMeScanner{}).Scan(context.Background(), lunInfo)

			// assert
			assert.NoError(t, err)
		})
	}
}

func TestNVMeScanner_Scan_EnsureConnectedError_ReturnsError(t *testing.T) {
	// arrange — EnsureConnected failure should propagate as scanner failure.
	lunInfo := NVMeLunInfo{
		TgtPortals: []string{"10.0.0.1:4420"},
		TgtLunGuid: "guid-001",
		Protocol:   constants.ProtocolRoceNVMe,
	}

	origGetGlobalConfig := app.GetGlobalConfig
	defer func() { app.GetGlobalConfig = origGetGlobalConfig }()
	app.GetGlobalConfig = func() *cfg.CompletedConfig { return cfg.MockCompletedConfig() }

	p := gomonkey.NewPatches()
	defer p.Reset()
	p.ApplyFuncReturn(nvme.EnsureConnected, nil, assert.AnError)

	// act
	err := (&NVMeScanner{}).Scan(context.Background(), lunInfo)

	// assert
	assert.Error(t, err)
}

func TestNVMeScanner_Scan_EmptyNQN_SkipsPortalWithWarning(t *testing.T) {
	// arrange — EnsureConnected returns empty NQN map (EnableRoCEConnect=false,
	// portal not connected). Scan should skip with warning, not error.
	lunInfo := NVMeLunInfo{
		TgtPortals: []string{"10.0.0.1:4420"},
		TgtLunGuid: "guid-001",
		Protocol:   constants.ProtocolRoceNVMe,
	}

	origGetSubSysInfo := connector.GetSubSysInfo
	origDoScanNVMeDevice := connector.DoScanNVMeDevice
	origGetGlobalConfig := app.GetGlobalConfig
	defer func() {
		connector.GetSubSysInfo = origGetSubSysInfo
		connector.DoScanNVMeDevice = origDoScanNVMeDevice
		app.GetGlobalConfig = origGetGlobalConfig
	}()
	connector.GetSubSysInfo = func(ctx context.Context) (map[string]interface{}, error) {
		return map[string]interface{}{"Subsystems": []interface{}{}}, nil
	}
	app.GetGlobalConfig = func() *cfg.CompletedConfig { return cfg.MockCompletedConfig() }

	p := gomonkey.NewPatches()
	defer p.Reset()
	p.ApplyFuncReturn(nvme.EnsureConnected, map[string]string{}, nil)

	scanCalled := false
	connector.DoScanNVMeDevice = func(ctx context.Context, devicePort string) error {
		scanCalled = true
		return nil
	}

	// act
	err := (&NVMeScanner{}).Scan(context.Background(), lunInfo)

	// assert
	assert.NoError(t, err, "empty NQN should skip portal, not return error")
	assert.False(t, scanCalled, "DoScanNVMeDevice should NOT be called for empty-NQN portal")
}

func TestNVMeScanner_Scan_MultiPortal_OneFails_ContinuesOthers(t *testing.T) {
	// arrange — dual-active: first DoScanNVMeDevice fails, second should still
	// be scanned. Scan returns joined error but must have attempted both portals.
	lunInfo := NVMeLunInfo{
		TgtPortals: []string{"10.0.0.1:4420", "10.0.0.2:4420"},
		TgtLunGuid: "guid-001",
		Protocol:   constants.ProtocolRoceNVMe,
	}

	origGetSubSysInfo := connector.GetSubSysInfo
	origDoScanNVMeDevice := connector.DoScanNVMeDevice
	origGetGlobalConfig := app.GetGlobalConfig
	defer func() {
		connector.GetSubSysInfo = origGetSubSysInfo
		connector.DoScanNVMeDevice = origDoScanNVMeDevice
		app.GetGlobalConfig = origGetGlobalConfig
	}()
	connector.GetSubSysInfo = func(ctx context.Context) (map[string]interface{}, error) {
		return map[string]interface{}{
			"Subsystems": []interface{}{
				map[string]interface{}{
					"NQN": "nqn.test:sn-12345",
					"Paths": []interface{}{
						map[string]interface{}{"Name": "nvme0", "Transport": "rdma", "State": "live", "Address": "traddr=10.0.0.1"},
						map[string]interface{}{"Name": "nvme1", "Transport": "rdma", "State": "live", "Address": "traddr=10.0.0.2"},
					},
				},
			},
		}, nil
	}
	app.GetGlobalConfig = func() *cfg.CompletedConfig { return cfg.MockCompletedConfig() }

	scanCallCount := 0
	connector.DoScanNVMeDevice = func(ctx context.Context, devicePort string) error {
		scanCallCount++
		if scanCallCount == 1 {
			return assert.AnError // first portal fails
		}
		return nil // second portal succeeds
	}

	p := gomonkey.NewPatches()
	defer p.Reset()
	p.ApplyFuncReturn(nvme.EnsureConnected, map[string]string{
		"10.0.0.1:4420": "nqn.test:sn-12345",
		"10.0.0.2:4420": "nqn.test:sn-12345",
	}, nil)
	p.ApplyFuncReturn(nvme.GetSubSysPaths, []interface{}{
		map[string]interface{}{"Name": "nvme0", "Transport": "rdma", "State": "live", "Address": "traddr=10.0.0.1"},
		map[string]interface{}{"Name": "nvme1", "Transport": "rdma", "State": "live", "Address": "traddr=10.0.0.2"},
	})
	p.ApplyFuncReturn(nvme.GetSubSysPort, "nvme0")
	p.ApplyFuncReturn(connector.GetNVMeDevice, "nvme0n1", nil)

	// act
	err := (&NVMeScanner{}).Scan(context.Background(), lunInfo)

	// assert
	assert.Error(t, err, "should return joined error from first portal failure")
	assert.Equal(t, 2, scanCallCount, "both portals should be scanned despite first failure")
}
