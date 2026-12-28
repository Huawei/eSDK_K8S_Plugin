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

// Package controller_publish_volume includes the integration tests of ControllerPublishVolume interface
package controller_publish_volume

import (
	"context"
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

func Test_MST_ControllerPublishVolume_FusionStorageSan_ScsiSuccess(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeFusionStorageSanPublishData()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock
	cli.EXPECT().GetVolumeByName(ctx, data.VolumeName).Return(data.Volume, nil)
	cli.EXPECT().GetPoolById(ctx, data.PoolId).Return(data.Pool, nil)
	cli.EXPECT().AttachVolume(ctx, data.VolumeName, data.ManageIP).Return(nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.ControllerPublishVolume(ctx, data.request())

	// assert
	assert.NoError(t, gotErr)
	assert.NotNil(t, resp)
	assert.Contains(t, resp.PublishContext["publishInfo"], `"tgtLunWWN":"fake-wwn"`)
}

func Test_MST_ControllerPublishVolume_FusionStorageSan_FailedWithVolumeNotExist(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeFusionStorageSanPublishData()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock
	cli.EXPECT().GetVolumeByName(ctx, data.VolumeName).Return(nil, nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.ControllerPublishVolume(ctx, data.request())

	// assert
	assert.Error(t, gotErr)
	assert.Nil(t, resp)
	assert.Contains(t, gotErr.Error(), "lun "+data.VolumeName+" not exist")
}

func Test_MST_ControllerPublishVolume_FusionStorageSan_FailedWithNoManageIP(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeFusionStorageSanPublishData()
	data.HostName = "host-without-manage-ip"
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock
	cli.EXPECT().GetVolumeByName(ctx, data.VolumeName).Return(data.Volume, nil)
	cli.EXPECT().GetPoolById(ctx, data.PoolId).Return(data.Pool, nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.ControllerPublishVolume(ctx, data.request())

	// assert
	assert.Error(t, gotErr)
	assert.Nil(t, resp)
	assert.Contains(t, gotErr.Error(), "no manage IP configured")
}

type fusionStorageSanPublishData struct {
	BackendName string
	VolumeName  string
	NodeId      string
	HostName    string
	ManageIP    string
	Volume      map[string]any
	PoolId      int64
	Pool        map[string]any
}

func fakeFusionStorageSanPublishData() *fusionStorageSanPublishData {
	return &fusionStorageSanPublishData{
		BackendName: "test-fusionstorage-san",
		VolumeName:  "test-san-volume",
		NodeId:      `{"HostName": "test-node"}`,
		HostName:    "test-node",
		ManageIP:    "192.168.0.1",
		Volume:      map[string]any{"wwn": "fake-wwn", "poolId": float64(1)},
		PoolId:      1,
		Pool:        map[string]any{"poolName": "test-pool"},
	}
}

func (d *fusionStorageSanPublishData) backend(cli client.IRestClient) model.Backend {
	p := &plugin.FusionStorageSanPlugin{}
	p.SetCli(cli)
	setPrivateField(p, "hosts", map[string]string{d.HostName: d.ManageIP})
	setPrivateField(p, "protocol", constants.ProtocolScsi)
	return model.Backend{
		Name:        d.BackendName,
		ContentName: "test-content-name",
		Storage:     constants.FusionSan,
		Available:   true,
		Plugin:      p,
	}
}

func (d *fusionStorageSanPublishData) request() *csi.ControllerPublishVolumeRequest {
	return &csi.ControllerPublishVolumeRequest{
		VolumeId: d.BackendName + "." + d.VolumeName,
		NodeId:   d.NodeId,
	}
}
