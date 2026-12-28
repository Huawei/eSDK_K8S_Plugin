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

func Test_MST_ControllerUnpublishVolume_FusionStorageNas_Success(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeFusionStorageNasUnpublishData()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.ControllerUnpublishVolume(ctx, data.request())

	// assert
	assert.NoError(t, gotErr)
	assert.NotNil(t, resp)
}

func Test_MST_ControllerUnpublishVolume_FusionStorageNas_FailedWithInvalidNodeId(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeFusionStorageNasUnpublishData()
	data.NodeId = "invalid-node-info"
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.ControllerUnpublishVolume(ctx, data.request())

	// assert
	assert.Error(t, gotErr)
	assert.Nil(t, resp)
}

type fusionStorageNasUnpublishData struct {
	BackendName string
	VolumeName  string
	NodeId      string
}

func fakeFusionStorageNasUnpublishData() *fusionStorageNasUnpublishData {
	return &fusionStorageNasUnpublishData{
		BackendName: "test-fusionstorage-nas",
		VolumeName:  "test-nas-volume",
		NodeId:      `{"HostName": "test-node"}`,
	}
}

func (d *fusionStorageNasUnpublishData) backend(cli client.IRestClient) model.Backend {
	p := &plugin.FusionStorageNasPlugin{}
	p.SetCli(cli)
	return model.Backend{
		Name:        d.BackendName,
		ContentName: "test-content-name",
		Storage:     constants.FusionNas,
		Available:   true,
		Plugin:      p,
	}
}

func (d *fusionStorageNasUnpublishData) request() *csi.ControllerUnpublishVolumeRequest {
	return &csi.ControllerUnpublishVolumeRequest{
		VolumeId: d.BackendName + "." + d.VolumeName,
		NodeId:   d.NodeId,
	}
}
