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

// Package controller_unpublish_volume includes the integration tests of ControllerUnpublishVolume interface
package controller_unpublish_volume

import (
	"context"
	"fmt"
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"

	"github.com/Huawei/eSDK_K8S_Plugin/v4/csi/backend/cache"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/csi/backend/model"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/csi/backend/plugin"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/pkg/constants"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/storage/fusionstorage/client"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/test/mocks/mock_client"
)

func Test_MST_ControllerUnpublishVolume_FusionStorageSan_SuccessVolumeNotExist(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeFusionStorageSanUnpublishData()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock: the LUN doesn't exist on the array, detach is idempotent and returns success
	cli.EXPECT().GetVolumeByName(ctx, data.VolumeName).Return(nil, nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.ControllerUnpublishVolume(ctx, data.request())

	// assert
	assert.NoError(t, gotErr)
	assert.NotNil(t, resp)
}

func Test_MST_ControllerUnpublishVolume_FusionStorageSan_FailedWithGetVolumeError(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeFusionStorageSanUnpublishData()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock
	cli.EXPECT().GetVolumeByName(ctx, data.VolumeName).Return(nil, fmt.Errorf("backend down"))
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.ControllerUnpublishVolume(ctx, data.request())

	// assert
	assert.Error(t, gotErr)
	assert.Nil(t, resp)
	assert.Contains(t, gotErr.Error(), "backend down")
}

func Test_MST_ControllerUnpublishVolume_FusionStorageSan_FailedWithNoManageIP(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeFusionStorageSanUnpublishData()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock: scsi protocol path, no manage IP configured for the host
	cli.EXPECT().GetVolumeByName(ctx, data.VolumeName).Return(data.Volume, nil)
	cli.EXPECT().GetPoolById(ctx, data.PoolId).Return(data.Pool, nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.ControllerUnpublishVolume(ctx, data.request())

	// assert
	assert.Error(t, gotErr)
	assert.Nil(t, resp)
	assert.Contains(t, gotErr.Error(), "no manage IP configured")
}

type fusionStorageSanUnpublishData struct {
	BackendName string
	VolumeName  string
	NodeId      string
	Volume      map[string]any
	PoolId      int64
	Pool        map[string]any
}

func fakeFusionStorageSanUnpublishData() *fusionStorageSanUnpublishData {
	return &fusionStorageSanUnpublishData{
		BackendName: "test-fusionstorage-san",
		VolumeName:  "test-san-volume",
		NodeId:      `{"HostName": "test-node"}`,
		Volume:      map[string]any{"wwn": "fake-wwn", "poolId": float64(1)},
		PoolId:      1,
		Pool:        map[string]any{"poolName": "test-pool"},
	}
}

func (d *fusionStorageSanUnpublishData) backend(cli client.IRestClient) model.Backend {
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

func (d *fusionStorageSanUnpublishData) request() *csi.ControllerUnpublishVolumeRequest {
	return &csi.ControllerUnpublishVolumeRequest{
		VolumeId: d.BackendName + "." + d.VolumeName,
		NodeId:   d.NodeId,
	}
}
