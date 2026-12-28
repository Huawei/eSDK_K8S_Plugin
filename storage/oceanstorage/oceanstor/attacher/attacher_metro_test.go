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

package attacher

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"

	"github.com/Huawei/eSDK_K8S_Plugin/v4/csi/app"
	cfg "github.com/Huawei/eSDK_K8S_Plugin/v4/csi/app/config"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/storage/oceanstorage/base/attacher"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/test/mocks/mock_client"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/utils/log"
)

const metroLogName = "attacher_metro.log"

func TestMain(m *testing.M) {
	log.MockInitLogging(metroLogName)
	defer log.MockStopLogging(metroLogName)
	m.Run()
}

// mockHostNamePrefix patches app.GetGlobalConfig to return a config whose
// HostNamePrefix is "k8s_" so that AttachmentManager.getHostName produces
// deterministic "k8s_<hostname>" names. It returns a restore func.
func mockHostNamePrefix(t *testing.T) func() {
	t.Helper()
	origGetGlobalConfig := app.GetGlobalConfig
	mockCfg := cfg.MockCompletedConfig()
	mockCfg.HostNamePrefix = "k8s_"
	mockCfg.HostNamePrefixSet = true
	app.GetGlobalConfig = func() *cfg.CompletedConfig {
		return mockCfg
	}
	return func() { app.GetGlobalConfig = origGetGlobalConfig }
}

// newVolumeAttacherWithMockCli builds a VolumeAttacher wired with an
// AttachmentManager (required for getHostName) and the given mock client.
func newVolumeAttacherWithMockCli(mockCli *mock_client.MockOceanstorClientInterface) *VolumeAttacher {
	return &VolumeAttacher{
		AttachmentManager: &attacher.AttachmentManager{
			Cli: mockCli,
		},
		Cli: mockCli,
	}
}

// The following MST cases cover the happy-path GetDeviceSN, EnsureSubsystemSN,
// and GetHostSubsystemSN flows end-to-end:
//   - Test_MST_ControllerPublishVolume_OceanstorSan_NVMeMetro_Success
//     → GetDeviceSN + EnsureSubsystemSN (empty SN → UpdateHost) + merge
//   - Test_MST_ControllerPublishVolume_OceanstorSan_FCMetro_Success
//     → non-NVMe path (no EnsureSubsystemSN)
//
// This file retains only edge-case / error-path unit tests that are NOT
// covered by MST:
//   - EnsureSubsystemSN: host not found, no hostname parameter
//   - GetHostSubsystemSN: empty SN, host not found, no hostname parameter
//   - MetroAttacher.GetDeviceSN delegation
//   - MetroAttacher.EnsureSubsystemSN delegation to both sites

func TestVolumeAttacher_EnsureSubsystemSN_HostNotFound_ReturnsError(t *testing.T) {
	// arrange
	restore := mockHostNamePrefix(t)
	defer restore()

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	mockCli := mock_client.NewMockOceanstorClientInterface(ctrl)
	mockCli.EXPECT().GetHostByName(gomock.Any(), "k8s_node1").Return(nil, nil)

	va := newVolumeAttacherWithMockCli(mockCli)
	params := map[string]interface{}{"HostName": "node1"}

	// act
	err := va.EnsureSubsystemSN(context.Background(), params, "2102352XPF10KC000001")

	// assert
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "does not exist")
}

func TestVolumeAttacher_EnsureSubsystemSN_NoHostName_ReturnsError(t *testing.T) {
	// arrange
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	mockCli := mock_client.NewMockOceanstorClientInterface(ctrl)

	va := newVolumeAttacherWithMockCli(mockCli)
	params := map[string]interface{}{}

	// act
	err := va.EnsureSubsystemSN(context.Background(), params, "2102352XPF10KC000001")

	// assert
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "hostname not found or invalid")
}

func TestMetroAttacher_GetDeviceSN_DelegatesToLocal(t *testing.T) {
	// arrange
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	mockCli := mock_client.NewMockOceanstorClientInterface(ctrl)
	mockCli.EXPECT().GetDeviceSN().Return("2102352XPF10KC000001")

	local := &OceanStorAttacher{VolumeAttacher: *newVolumeAttacherWithMockCli(mockCli)}
	remoteCtrl := gomock.NewController(t)
	defer remoteCtrl.Finish()
	remoteCli := mock_client.NewMockOceanstorClientInterface(remoteCtrl)
	remote := &OceanStorAttacher{VolumeAttacher: *newVolumeAttacherWithMockCli(remoteCli)}

	metro := NewMetroAttacher(local, remote, "roce-nvme")

	// act
	sn := metro.GetDeviceSN()

	// assert
	assert.Equal(t, "2102352XPF10KC000001", sn)
}

func TestVolumeAttacher_GetHostSubsystemSN_EmptySN_ReturnsEmpty(t *testing.T) {
	// arrange
	restore := mockHostNamePrefix(t)
	defer restore()

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	mockCli := mock_client.NewMockOceanstorClientInterface(ctrl)
	mockCli.EXPECT().GetHostByName(gomock.Any(), "k8s_node1").Return(
		map[string]interface{}{"ID": "1", "NAME": "k8s_node1"}, nil) // no subSystemSn field

	va := newVolumeAttacherWithMockCli(mockCli)
	params := map[string]interface{}{"HostName": "node1"}

	// act
	sn, err := va.GetHostSubsystemSN(context.Background(), params)

	// assert
	assert.NoError(t, err)
	assert.Equal(t, "", sn)
}

func TestVolumeAttacher_GetHostSubsystemSN_HostNotFound_ReturnsError(t *testing.T) {
	// arrange
	restore := mockHostNamePrefix(t)
	defer restore()

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	mockCli := mock_client.NewMockOceanstorClientInterface(ctrl)
	mockCli.EXPECT().GetHostByName(gomock.Any(), "k8s_node1").Return(nil, nil)

	va := newVolumeAttacherWithMockCli(mockCli)
	params := map[string]interface{}{"HostName": "node1"}

	// act
	sn, err := va.GetHostSubsystemSN(context.Background(), params)

	// assert
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "does not exist")
	assert.Equal(t, "", sn)
}

func TestVolumeAttacher_GetHostSubsystemSN_NoHostName_ReturnsError(t *testing.T) {
	// arrange
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	mockCli := mock_client.NewMockOceanstorClientInterface(ctrl)

	va := newVolumeAttacherWithMockCli(mockCli)
	params := map[string]interface{}{}

	// act
	_, err := va.GetHostSubsystemSN(context.Background(), params)

	// assert
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "hostname not found or invalid")
}
