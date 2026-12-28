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
	"strconv"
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
	"github.com/Huawei/eSDK_K8S_Plugin/v4/storage/oceanstorage/oceanstor/client"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/test/mocks/mock_client"
)

func Test_MST_ControllerExpandVolume_OceanstorSan_Success(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeOceanstorSanExpandData()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockOceanstorClientInterface(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock
	p := gomonkey.NewPatches().ApplyMethodReturn(
		app.GetGlobalConfig().K8sUtils, "GetVolumeAttrsByVolumeId",
		data.fakeVolumeAttributes(), nil)
	defer p.Reset()
	cli.EXPECT().MakeLunName(data.VolumeName).Return(data.VolumeName)
	cli.EXPECT().GetLunByName(ctx, data.VolumeName).Return(data.Lun(), nil)
	cli.EXPECT().GetPoolByName(ctx, data.PoolName).Return(map[string]any{"ID": "0"}, nil)
	cli.EXPECT().ExtendLun(ctx, data.LunID, data.NewSize).Return(nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.ControllerExpandVolume(ctx, data.request())

	// assert
	assert.NoError(t, gotErr)
	assert.Equal(t, data.RequiredBytes, resp.GetCapacityBytes())
	assert.True(t, resp.GetNodeExpansionRequired())
}

func Test_MST_ControllerExpandVolume_OceanstorSan_FailedWithVolumeNotExist(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeOceanstorSanExpandData()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockOceanstorClientInterface(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock
	p := gomonkey.NewPatches().ApplyMethodReturn(
		app.GetGlobalConfig().K8sUtils, "GetVolumeAttrsByVolumeId",
		data.fakeVolumeAttributes(), nil)
	defer p.Reset()
	cli.EXPECT().MakeLunName(data.VolumeName).Return(data.VolumeName)
	cli.EXPECT().GetLunByName(ctx, data.VolumeName).Return(nil, nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.ControllerExpandVolume(ctx, data.request())

	// assert
	assert.Error(t, gotErr)
	assert.Nil(t, resp)
	assert.Contains(t, gotErr.Error(), "does not exist")
}

func Test_MST_ControllerExpandVolume_OceanstorSan_SuccessWithEqualCapacity(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeOceanstorSanExpandData()
	data.RequiredBytes = 512
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockOceanstorClientInterface(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock
	p := gomonkey.NewPatches().ApplyMethodReturn(
		app.GetGlobalConfig().K8sUtils, "GetVolumeAttrsByVolumeId",
		data.fakeVolumeAttributes(), nil)
	defer p.Reset()
	cli.EXPECT().MakeLunName(data.VolumeName).Return(data.VolumeName)
	cli.EXPECT().GetLunByName(ctx, data.VolumeName).Return(data.Lun(), nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.ControllerExpandVolume(ctx, data.request())

	// assert
	assert.NoError(t, gotErr)
	assert.Equal(t, data.RequiredBytes, resp.GetCapacityBytes())
	assert.True(t, resp.GetNodeExpansionRequired())
}

func Test_MST_ControllerExpandVolume_OceanstorSan_FailedWithShrinkCapacity(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeOceanstorSanExpandData()
	data.CurSize = 2
	data.RequiredBytes = 512
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockOceanstorClientInterface(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock
	p := gomonkey.NewPatches().ApplyMethodReturn(
		app.GetGlobalConfig().K8sUtils, "GetVolumeAttrsByVolumeId",
		data.fakeVolumeAttributes(), nil)
	defer p.Reset()
	cli.EXPECT().MakeLunName(data.VolumeName).Return(data.VolumeName)
	cli.EXPECT().GetLunByName(ctx, data.VolumeName).Return(data.Lun(), nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.ControllerExpandVolume(ctx, data.request())

	// assert
	assert.Error(t, gotErr)
	assert.Nil(t, resp)
	assert.Contains(t, gotErr.Error(), "must be greater than or equal to curSize")
}

type oceanstorSanExpand struct {
	BackendName   string
	VolumeName    string
	LunID         string
	PoolName      string
	CurSize       int64
	RequiredBytes int64
	NewSize       int64
}

func fakeOceanstorSanExpandData() *oceanstorSanExpand {
	return &oceanstorSanExpand{
		BackendName:   "test-oceanstor-san",
		VolumeName:    "test-san-volume",
		LunID:         "1",
		PoolName:      "test-pool",
		CurSize:       1,
		RequiredBytes: 512 * 2, // 2 sectors, LUN currently has 1 sector
		NewSize:       2,
	}
}

func (d *oceanstorSanExpand) Lun() map[string]any {
	return map[string]any{
		"ID":                 d.LunID,
		"NAME":               d.VolumeName,
		"CAPACITY":           strconv.FormatInt(d.CurSize, 10),
		"EXPOSEDTOINITIATOR": "true",
		"HASRSSOBJECT":       `{"HyperMetro": "FALSE"}`,
		"PARENTNAME":         d.PoolName,
	}
}

func (d *oceanstorSanExpand) fakeVolumeAttributes() []map[string]string {
	return []map[string]string{{
		"backend":                          d.BackendName,
		constants.DTreeParentKey:           "",
		constants.DisableVerifyCapacityKey: "",
		"name":                             d.VolumeName,
	}}
}

func (d *oceanstorSanExpand) backend(cli client.OceanstorClientInterface) model.Backend {
	p := &plugin.OceanstorSanPlugin{}
	p.SetCli(cli)
	p.SetProduct(constants.OceanStorDoradoV6)
	p.SetStorageOnline(true)
	return model.Backend{
		Name:        d.BackendName,
		ContentName: "test-content-name",
		Storage:     constants.OceanStorSan,
		Available:   true,
		Plugin:      p,
	}
}

func (d *oceanstorSanExpand) request() *csi.ControllerExpandVolumeRequest {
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
