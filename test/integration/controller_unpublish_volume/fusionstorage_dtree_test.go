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

func Test_MST_ControllerUnpublishVolume_FusionStorageDTree_Success(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeFusionStorageDTreeUnpublishData()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock
	cli.EXPECT().Logout(ctx)
	patches := gomonkey.ApplyMethodReturn(
		app.GetGlobalConfig().K8sUtils, "GetDTreeParentNameByVolumeId", data.DTreeParentName, nil)
	defer patches.Reset()

	// action
	resp, gotErr := csiServer.ControllerUnpublishVolume(ctx, data.request())

	// assert
	assert.NoError(t, gotErr)
	assert.NotNil(t, resp)
}

func Test_MST_ControllerUnpublishVolume_FusionStorageDTree_FailedWithGetParentNameError(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeFusionStorageDTreeUnpublishData()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock
	cli.EXPECT().Logout(ctx)
	patches := gomonkey.ApplyMethodReturn(
		app.GetGlobalConfig().K8sUtils, "GetDTreeParentNameByVolumeId", "", fmt.Errorf("query parent failed"))
	defer patches.Reset()

	// action
	resp, gotErr := csiServer.ControllerUnpublishVolume(ctx, data.request())

	// assert
	assert.Error(t, gotErr)
	assert.Nil(t, resp)
	assert.Contains(t, gotErr.Error(), "query parent failed")
}

type fusionStorageDTreeUnpublishData struct {
	BackendName     string
	VolumeName      string
	NodeId          string
	DTreeParentName string
}

func fakeFusionStorageDTreeUnpublishData() *fusionStorageDTreeUnpublishData {
	return &fusionStorageDTreeUnpublishData{
		BackendName:     "test-fusionstorage-dtree",
		VolumeName:      "test-dtree-volume",
		NodeId:          `{"HostName": "test-node"}`,
		DTreeParentName: "test-parent-name",
	}
}

func (d *fusionStorageDTreeUnpublishData) backend(cli client.IRestClient) model.Backend {
	p := &plugin.FusionStorageDTreePlugin{}
	p.SetCli(cli)
	p.SetParentName(d.DTreeParentName)
	return model.Backend{
		Name:        d.BackendName,
		ContentName: "test-content-name",
		Storage:     constants.FusionDTree,
		Available:   true,
		Plugin:      p,
	}
}

func (d *fusionStorageDTreeUnpublishData) request() *csi.ControllerUnpublishVolumeRequest {
	return &csi.ControllerUnpublishVolumeRequest{
		VolumeId: d.BackendName + "." + d.VolumeName,
		NodeId:   d.NodeId,
	}
}
