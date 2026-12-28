/*
 *  Copyright (c) Huawei Technologies Co., Ltd. 2025-2025. All rights reserved.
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

package nvme

import (
	"context"
	"errors"
	"testing"

	"github.com/agiledragon/gomonkey/v2"
	"github.com/prashantv/gostub"
	"github.com/stretchr/testify/assert"

	"github.com/Huawei/eSDK_K8S_Plugin/v4/connector"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/csi/app"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/csi/app/config"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/pkg/constants"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/utils"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/utils/log"
)

const (
	logName = "roce.log"
)

func TestMain(m *testing.M) {
	stubs := gostub.StubFunc(&app.GetGlobalConfig, config.MockCompletedConfig())
	defer stubs.Reset()

	log.MockInitLogging(logName)
	defer log.MockStopLogging(logName)

	m.Run()
}

func Test_parseRoCEInfo(t *testing.T) {
	// arrange
	connectionProperties := map[string]interface{}{
		"tgtPortals":         []string{"127.0.0.1", "127::1"},
		"tgtLunGuid":         "lun_guid",
		"volumeUseMultiPath": true,
		"multiPathType":      "type",
		"protocol":           constants.ProtocolTCPNVMe,
	}
	wantConnInfo := &connectorInfo{
		tgtPortals:         []string{"127.0.0.1", "127::1"},
		tgtLunGUID:         "lun_guid",
		volumeUseMultiPath: true,
		multiPathType:      "type",
		transport:          transportOfTcp,
	}
	ctx := context.Background()

	// mock
	mock := gomonkey.ApplyFuncReturn(utils.ExecShellCmd, "", nil)

	// action
	gotConnInfo, gotErr := parseNVMeInfo(ctx, connectionProperties)

	// assert
	assert.NoError(t, gotErr, "Test_parseRoCEInfo() failed, error: %v", gotErr)
	assert.Equal(t, wantConnInfo, &gotConnInfo, "Test_parseRoCEInfo() failed, "+
		"want: %v, got: %v", wantConnInfo, &gotConnInfo)

	// cleanup
	t.Cleanup(func() {
		mock.Reset()
	})
}

func TestGetTargetNQN_ParsesNQNFromDiscoverOutput(t *testing.T) {
	// arrange
	discoverOutput := "Discovery Log Number of Records 1\n" +
		"Generation Counter 2\n" +
		"=====Discovery Log Entry 0======\n" +
		"trtype:  rdma\n" +
		"adrfam:  ipv4\n" +
		"subtype: nvme subsystem\n" +
		"treq:    not specified\n" +
		"port:    4420\n" +
		"traddr:  10.0.0.1\n" +
		"subnqn:  nqn.2018-01.com.huawei:oceanstor:sn-12345\n"

	p := gomonkey.NewPatches()
	defer p.Reset()
	p.ApplyFuncReturn(utils.ExecShellCmdFilterLog, discoverOutput, nil)

	// act
	nqn, err := GetTargetNQN(context.Background(), "10.0.0.1", "rdma")

	// assert
	assert.NoError(t, err)
	assert.Equal(t, "nqn.2018-01.com.huawei:oceanstor:sn-12345", nqn)
}

func TestConnectPortal_ToleratesAlreadyConnected(t *testing.T) {
	// arrange
	p := gomonkey.NewPatches()
	defer p.Reset()
	p.ApplyFuncReturn(utils.ExecShellCmdFilterLog, "Input/output error", nil)

	// act
	err := ConnectPortal(context.Background(), "10.0.0.1", "rdma",
		"nqn.2018-01.com.huawei:oceanstor:sn-12345")

	// assert
	assert.NoError(t, err)
}

func TestConnectPortal_ToleratesAlreadyConnectedOutput(t *testing.T) {
	// arrange
	p := gomonkey.NewPatches()
	defer p.Reset()
	p.ApplyFuncReturn(utils.ExecShellCmdFilterLog, "already connected\n",
		errors.New("exit status 1"))

	// act
	err := ConnectPortal(context.Background(), "10.0.0.1", "rdma",
		"nqn.2020-02.huawei.nvme:nvm-subsystem-sn-2102352XPF10KC000001")

	// assert
	assert.NoError(t, err)
}

func TestGetSubSysPaths_FindsMatchingSubsystem(t *testing.T) {
	// arrange
	nvmeConnectInfo := map[string]interface{}{
		"Subsystems": []interface{}{
			map[string]interface{}{
				"NQN":   "nqn.2018-01.com.huawei:oceanstor:sn-12345",
				"Paths": []interface{}{"path1", "path2"},
			},
		},
	}

	// act
	paths := GetSubSysPaths(context.Background(), nvmeConnectInfo,
		"nqn.2018-01.com.huawei:oceanstor:sn-12345")

	// assert
	assert.Equal(t, 2, len(paths))
}

func TestEnsureConnected_AlreadyConnected_SkipsConnect(t *testing.T) {
	// arrange
	p := gomonkey.NewPatches()
	defer p.Reset()

	// mock
	p.ApplyFunc(connector.GetNVMeSnapshot, func(ctx context.Context) (map[string]interface{}, error) {
		return map[string]interface{}{
			"Subsystems": []interface{}{
				map[string]interface{}{
					"NQN": "nqn.2018-01.com.huawei:oceanstor:sn-12345",
					"Paths": []interface{}{
						map[string]interface{}{
							"Name":      "nvme0",
							"Transport": "rdma",
							"State":     "live",
							"Address":   "traddr=10.0.0.1",
						},
					},
				},
			},
		}, nil
	})

	connectCalled := false
	p.ApplyFunc(ConnectPortal, func(ctx context.Context, portal, transport, targetNQN string) error {
		connectCalled = true
		return nil
	})
	p.ApplyFuncReturn(GetTargetNQN, "nqn.2018-01.com.huawei:oceanstor:sn-12345", nil)

	// act
	nqns, err := EnsureConnected(context.Background(), []string{"10.0.0.1"}, "rdma")

	// assert
	assert.NoError(t, err)
	assert.False(t, connectCalled, "ConnectPortal should NOT be called for already-connected portal")
	assert.Equal(t, "nqn.2018-01.com.huawei:oceanstor:sn-12345", nqns["10.0.0.1"])
}

func TestEnsureConnected_NotConnected_EnableRoCEConnectTrue_Connects(t *testing.T) {
	// arrange
	p := gomonkey.NewPatches()
	defer p.Reset()

	p.ApplyFunc(connector.GetNVMeSnapshot, func(ctx context.Context) (map[string]interface{}, error) {
		return map[string]interface{}{"Subsystems": []interface{}{}}, nil
	})

	connectCalled := false
	p.ApplyFuncReturn(GetTargetNQN, "nqn.2018-01.com.huawei:oceanstor:sn-12345", nil)
	p.ApplyFunc(ConnectPortal, func(ctx context.Context, portal, transport, targetNQN string) error {
		connectCalled = true
		assert.Equal(t, "10.0.0.1", portal)
		assert.Equal(t, "rdma", transport)
		assert.Equal(t, "nqn.2018-01.com.huawei:oceanstor:sn-12345", targetNQN)
		return nil
	})

	// act
	nqns, err := EnsureConnected(context.Background(), []string{"10.0.0.1"}, "rdma")

	// assert
	assert.NoError(t, err)
	assert.True(t, connectCalled, "ConnectPortal should be called for not-connected portal")
	assert.Equal(t, "nqn.2018-01.com.huawei:oceanstor:sn-12345", nqns["10.0.0.1"])
}

func TestEnsureConnected_NotConnected_EnableRoCEConnectFalse_SkipsConnect(t *testing.T) {
	// arrange
	origGetGlobalConfig := app.GetGlobalConfig
	defer func() { app.GetGlobalConfig = origGetGlobalConfig }()
	mockCfg := config.MockCompletedConfig()
	mockCfg.EnableRoCEConnect = false
	app.GetGlobalConfig = func() *config.CompletedConfig { return mockCfg }

	p := gomonkey.NewPatches()
	defer p.Reset()
	p.ApplyFunc(connector.GetNVMeSnapshot, func(ctx context.Context) (map[string]interface{}, error) {
		return map[string]interface{}{"Subsystems": []interface{}{}}, nil
	})

	connectCalled := false
	discoverCalled := false
	p.ApplyFunc(ConnectPortal, func(ctx context.Context, portal, transport, targetNQN string) error {
		connectCalled = true
		return nil
	})
	p.ApplyFunc(GetTargetNQN, func(ctx context.Context, tgtPortal, transport string) (string, error) {
		discoverCalled = true
		return "nqn.2018-01.com.huawei:oceanstor:sn-12345", nil
	})

	// act
	nqns, err := EnsureConnected(context.Background(), []string{"10.0.0.1"}, "rdma")

	// assert
	assert.NoError(t, err)
	assert.False(t, connectCalled, "ConnectPortal should NOT be called when EnableRoCEConnect=false")
	assert.False(t, discoverCalled, "GetTargetNQN should NOT be called when EnableRoCEConnect=false")
	_, hasNQN := nqns["10.0.0.1"]
	assert.False(t, hasNQN, "NQN map should not contain unconnected portal when connect is skipped")
}

func TestEnsureConnected_TCPNVMe_EnableRoCEConnectFalse_SkipsConnect(t *testing.T) {
	// arrange
	origGetGlobalConfig := app.GetGlobalConfig
	defer func() { app.GetGlobalConfig = origGetGlobalConfig }()
	mockCfg := config.MockCompletedConfig()
	mockCfg.EnableRoCEConnect = false
	app.GetGlobalConfig = func() *config.CompletedConfig { return mockCfg }

	p := gomonkey.NewPatches()
	defer p.Reset()
	p.ApplyFunc(connector.GetNVMeSnapshot, func(ctx context.Context) (map[string]interface{}, error) {
		return map[string]interface{}{"Subsystems": []interface{}{}}, nil
	})

	connectCalled := false
	p.ApplyFunc(ConnectPortal, func(ctx context.Context, portal, transport, targetNQN string) error {
		connectCalled = true
		return nil
	})

	// act
	_, err := EnsureConnected(context.Background(), []string{"10.0.0.1"}, "tcp")

	// assert
	assert.NoError(t, err)
	assert.False(t, connectCalled, "ConnectPortal should NOT be called for TCP-NVMe when EnableRoCEConnect=false")
}

func TestEnsureConnected_GetExistSessionsError_ReturnsError(t *testing.T) {
	// arrange — GetNVMeSnapshot failure during session pre-check should return error.
	p := gomonkey.NewPatches()
	defer p.Reset()
	p.ApplyFunc(connector.GetNVMeSnapshot, func(ctx context.Context) (map[string]interface{}, error) {
		return nil, errors.New("nvme list-subsys failed")
	})

	// act
	_, err := EnsureConnected(context.Background(), []string{"10.0.0.1"}, "rdma")

	// assert
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "nvme list-subsys failed")
}

func TestEnsureConnected_GetTargetNQNError_ReturnsError(t *testing.T) {
	// arrange
	p := gomonkey.NewPatches()
	defer p.Reset()
	p.ApplyFunc(connector.GetNVMeSnapshot, func(ctx context.Context) (map[string]interface{}, error) {
		return map[string]interface{}{"Subsystems": []interface{}{}}, nil
	})
	p.ApplyFuncReturn(GetTargetNQN, "", errors.New("discover failed"))

	// act
	_, err := EnsureConnected(context.Background(), []string{"10.0.0.1"}, "rdma")

	// assert
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "discover failed")
}

func TestEnsureConnected_ConnectPortalError_ReturnsError(t *testing.T) {
	// arrange
	p := gomonkey.NewPatches()
	defer p.Reset()
	p.ApplyFunc(connector.GetNVMeSnapshot, func(ctx context.Context) (map[string]interface{}, error) {
		return map[string]interface{}{"Subsystems": []interface{}{}}, nil
	})
	p.ApplyFuncReturn(GetTargetNQN, "nqn.2018-01.com.huawei:oceanstor:sn-12345", nil)
	p.ApplyFuncReturn(ConnectPortal, errors.New("connect timeout"))

	// act
	_, err := EnsureConnected(context.Background(), []string{"10.0.0.1"}, "rdma")

	// assert
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "connect timeout")
}

func TestEnsureConnected_SubsystemsTypeAssertionFail_ReturnsError(t *testing.T) {
	// arrange
	p := gomonkey.NewPatches()
	defer p.Reset()
	p.ApplyFunc(connector.GetNVMeSnapshot, func(ctx context.Context) (map[string]interface{}, error) {
		return map[string]interface{}{"Subsystems": "not-an-array"}, nil
	})

	// act
	_, err := EnsureConnected(context.Background(), []string{"10.0.0.1"}, "rdma")

	// assert
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "subsystems not found or type assertion failed")
}
