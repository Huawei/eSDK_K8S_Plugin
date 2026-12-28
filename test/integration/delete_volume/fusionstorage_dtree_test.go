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

// Package delete_volume includes the integration tests of deleting volume
package delete_volume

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

func Test_MST_DeleteVolume_FusionStorageDTree_Success(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeFusionStorageDTreeDeleteData()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock
	p := gomonkey.NewPatches().ApplyMethodReturn(
		app.GetGlobalConfig().K8sUtils, "GetVolumeAttrsByVolumeId",
		[]map[string]string{{constants.DTreeParentKey: data.ParentName}}, nil)
	defer p.Reset()
	cli.EXPECT().GetDTreeNfsShareByPath(ctx, data.sharePath()).Return(
		&client.GetDTreeNfsShareResponse{Id: data.ShareID}, nil)
	cli.EXPECT().DeleteDTreeNfsShare(ctx, data.ShareID).Return(nil)
	cli.EXPECT().GetFileSystemByName(ctx, data.ParentName).Return(map[string]any{"ID": "1"}, nil)
	cli.EXPECT().GetDTreeByName(ctx, data.ParentName, data.DTreeName).Return(
		&client.DTreeResponse{Id: data.DTreeID, Name: data.DTreeName}, nil)
	cli.EXPECT().DeleteDTree(ctx, data.DTreeID).Return(nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.DeleteVolume(ctx, data.request())

	// assert
	assert.NoError(t, gotErr)
	assert.Equal(t, &csi.DeleteVolumeResponse{}, resp)
}

func Test_MST_DeleteVolume_FusionStorageDTree_FailedWithGetShareError(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeFusionStorageDTreeDeleteData()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock
	p := gomonkey.NewPatches().ApplyMethodReturn(
		app.GetGlobalConfig().K8sUtils, "GetVolumeAttrsByVolumeId",
		[]map[string]string{{constants.DTreeParentKey: data.ParentName}}, nil)
	defer p.Reset()
	cli.EXPECT().GetDTreeNfsShareByPath(ctx, data.sharePath()).Return(nil, context.DeadlineExceeded)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.DeleteVolume(ctx, data.request())

	// assert
	assert.Error(t, gotErr)
	assert.Nil(t, resp)
}

type fusionStorageDTreeDeleteData struct {
	BackendName string
	DTreeName   string
	ParentName  string
	DTreeID     string
	ShareID     string
}

func fakeFusionStorageDTreeDeleteData() *fusionStorageDTreeDeleteData {
	return &fusionStorageDTreeDeleteData{
		BackendName: "test-fusionstorage-dtree",
		DTreeName:   "test-dtree-volume",
		ParentName:  "test-parent",
		DTreeID:     "11",
		ShareID:     "22",
	}
}

func (d *fusionStorageDTreeDeleteData) sharePath() string {
	return "/" + d.ParentName + "/" + d.DTreeName
}

func (d *fusionStorageDTreeDeleteData) backend(cli client.IRestClient) model.Backend {
	p := &plugin.FusionStorageDTreePlugin{}
	p.SetCli(cli)
	p.SetParentName(d.ParentName)
	return model.Backend{
		Name:        d.BackendName,
		ContentName: "test-content-name",
		Storage:     constants.FusionDTree,
		Available:   true,
		Plugin:      p,
	}
}

func (d *fusionStorageDTreeDeleteData) request() *csi.DeleteVolumeRequest {
	return &csi.DeleteVolumeRequest{VolumeId: d.BackendName + "." + d.DTreeName}
}
