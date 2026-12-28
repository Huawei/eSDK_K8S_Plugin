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

// Package expand_volume includes the integration tests of volume expanding
package expand_volume

import (
	"context"
	"testing"

	"github.com/agiledragon/gomonkey/v2"
	"github.com/container-storage-interface/spec/lib/go/csi"
	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"

	"github.com/Huawei/eSDK_K8S_Plugin/v4/csi/app"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/csi/backend/cache"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/csi/backend/model"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/csi/backend/plugin"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/pkg/constants"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/storage/fusionstorage/client"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/test/mocks/mock_client"
)

func Test_MST_ControllerExpandVolume_FusionStorageSan_Success(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeFusionStorageSanExpandData()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock
	p := gomonkey.NewPatches().ApplyMethodReturn(
		app.GetGlobalConfig().K8sUtils, "GetVolumeAttrsByVolumeId",
		data.fakeVolumeAttributes(), nil)
	defer p.Reset()
	cli.EXPECT().GetVolumeByName(ctx, data.VolumeName).Return(data.Volume(), nil)
	cli.EXPECT().GetPoolById(ctx, data.PoolId).Return(map[string]any{"poolName": "test-pool"}, nil)
	cli.EXPECT().ExtendVolume(ctx, data.VolumeName, data.NewSize).Return(nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.ControllerExpandVolume(ctx, data.request())

	// assert
	assert.NoError(t, gotErr)
	assert.Equal(t, data.RequiredBytes, resp.GetCapacityBytes())
	assert.True(t, resp.GetNodeExpansionRequired())
}

func Test_MST_ControllerExpandVolume_FusionStorageSan_FailedWithVolumeNotExist(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeFusionStorageSanExpandData()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock
	p := gomonkey.NewPatches().ApplyMethodReturn(
		app.GetGlobalConfig().K8sUtils, "GetVolumeAttrsByVolumeId",
		data.fakeVolumeAttributes(), nil)
	defer p.Reset()
	cli.EXPECT().GetVolumeByName(ctx, data.VolumeName).Return(nil, nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.ControllerExpandVolume(ctx, data.request())

	// assert
	assert.Error(t, gotErr)
	assert.Nil(t, resp)
	assert.Contains(t, gotErr.Error(), "does not exist")
}

func Test_MST_ControllerExpandVolume_FusionStorageSan_SuccessWithEqualCapacity(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeFusionStorageSanExpandData()
	data.RequiredBytes = constants.MB
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock
	p := gomonkey.NewPatches().ApplyMethodReturn(
		app.GetGlobalConfig().K8sUtils, "GetVolumeAttrsByVolumeId",
		data.fakeVolumeAttributes(), nil)
	defer p.Reset()
	cli.EXPECT().GetVolumeByName(ctx, data.VolumeName).Return(data.Volume(), nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.ControllerExpandVolume(ctx, data.request())

	// assert
	assert.NoError(t, gotErr)
	assert.Equal(t, data.RequiredBytes, resp.GetCapacityBytes())
	assert.True(t, resp.GetNodeExpansionRequired())
}

func Test_MST_ControllerExpandVolume_FusionStorageSan_FailedWithShrinkCapacity(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeFusionStorageSanExpandData()
	data.CurSize = 2
	data.RequiredBytes = constants.MB
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock
	p := gomonkey.NewPatches().ApplyMethodReturn(
		app.GetGlobalConfig().K8sUtils, "GetVolumeAttrsByVolumeId",
		data.fakeVolumeAttributes(), nil)
	defer p.Reset()
	cli.EXPECT().GetVolumeByName(ctx, data.VolumeName).Return(data.Volume(), nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.ControllerExpandVolume(ctx, data.request())

	// assert
	assert.Error(t, gotErr)
	assert.Nil(t, resp)
	assert.Contains(t, gotErr.Error(), "must be greater than or equal to curSize")
}

type fusionStorageSanExpand struct {
	BackendName   string
	VolumeName    string
	PoolId        int64
	CurSize       int64
	RequiredBytes int64
	NewSize       int64
}

func fakeFusionStorageSanExpandData() *fusionStorageSanExpand {
	return &fusionStorageSanExpand{
		BackendName: "test-fusionstorage-san",
		VolumeName:  "test-san-volume",
		PoolId:      1,
		// FusionStorage SAN capacity unit is 1MB; the LUN is currently 1MB
		CurSize:       1,
		RequiredBytes: 2 * constants.MB,
		NewSize:       2,
	}
}

func (d *fusionStorageSanExpand) Volume() map[string]any {
	return map[string]any{
		"volName": d.VolumeName,
		"volId":   float64(1),
		"volSize": float64(d.CurSize), // current size in MB
		"volType": float64(0),         // SCSI type, attached
		"poolId":  float64(d.PoolId),
	}
}

func (d *fusionStorageSanExpand) fakeVolumeAttributes() []map[string]string {
	return []map[string]string{{
		"backend":                          d.BackendName,
		constants.DTreeParentKey:           "",
		constants.DisableVerifyCapacityKey: "",
		"name":                             d.VolumeName,
	}}
}

func (d *fusionStorageSanExpand) backend(cli client.IRestClient) model.Backend {
	p := &plugin.FusionStorageSanPlugin{}
	p.SetCli(cli)
	return model.Backend{
		Name:        d.BackendName,
		ContentName: "test-content-name",
		Storage:     constants.FusionSan,
		Available:   true,
		Plugin:      p,
	}
}

func (d *fusionStorageSanExpand) request() *csi.ControllerExpandVolumeRequest {
	return &csi.ControllerExpandVolumeRequest{
		VolumeId: d.BackendName + "." + d.VolumeName,
		CapacityRange: &csi.CapacityRange{
			RequiredBytes: d.RequiredBytes,
		},
		VolumeCapability: &csi.VolumeCapability{
			AccessType: &csi.VolumeCapability_Block{
				Block: &csi.VolumeCapability_BlockVolume{},
			},
			AccessMode: &csi.VolumeCapability_AccessMode{
				Mode: csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER,
			},
		},
	}
}
