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

func Test_MST_ControllerExpandVolume_FusionStorageDTree_SuccessWithQuotaUpdate(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeFusionStorageDTreeExpandData()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock
	p := gomonkey.NewPatches().ApplyMethodReturn(
		app.GetGlobalConfig().K8sUtils, "GetVolumeAttrsByVolumeId",
		data.fakeVolumeAttributes(), nil)
	defer p.Reset()
	cli.EXPECT().GetDTreeByName(ctx, data.ParentName, data.DTreeName).Return(
		&client.DTreeResponse{Id: data.DTreeID, Name: data.DTreeName}, nil)
	cli.EXPECT().GetQuotaByDTreeId(ctx, data.DTreeID).Return(
		&client.DTreeQuotaResponse{Id: data.QuotaID, SpaceHardQuota: data.OldCapacity}, nil)
	cli.EXPECT().UpdateDTreeQuota(ctx, data.QuotaID, data.RequiredBytes).Return(nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.ControllerExpandVolume(ctx, data.request())

	// assert
	assert.NoError(t, gotErr)
	assert.Equal(t, data.RequiredBytes, resp.GetCapacityBytes())
	assert.False(t, resp.GetNodeExpansionRequired())
}

func Test_MST_ControllerExpandVolume_FusionStorageDTree_FailedWithShrinkCapacity(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeFusionStorageDTreeExpandData()
	data.OldCapacity = data.RequiredBytes * 2
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock
	p := gomonkey.NewPatches().ApplyMethodReturn(
		app.GetGlobalConfig().K8sUtils, "GetVolumeAttrsByVolumeId",
		data.fakeVolumeAttributes(), nil)
	defer p.Reset()
	cli.EXPECT().GetDTreeByName(ctx, data.ParentName, data.DTreeName).Return(
		&client.DTreeResponse{Id: data.DTreeID, Name: data.DTreeName}, nil)
	cli.EXPECT().GetQuotaByDTreeId(ctx, data.DTreeID).Return(
		&client.DTreeQuotaResponse{Id: data.QuotaID, SpaceHardQuota: data.OldCapacity}, nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.ControllerExpandVolume(ctx, data.request())

	// assert
	assert.Error(t, gotErr)
	assert.Nil(t, resp)
	assert.Contains(t, gotErr.Error(), fmt.Sprintf("target capacity: %d must be greater than the current capacity: %d",
		data.RequiredBytes, data.OldCapacity))
}

func Test_MST_ControllerExpandVolume_FusionStorageDTree_SuccessWithQuotaCreate(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeFusionStorageDTreeExpandData()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock
	p := gomonkey.NewPatches().ApplyMethodReturn(
		app.GetGlobalConfig().K8sUtils, "GetVolumeAttrsByVolumeId",
		data.fakeVolumeAttributes(), nil)
	defer p.Reset()
	cli.EXPECT().GetDTreeByName(ctx, data.ParentName, data.DTreeName).Return(
		&client.DTreeResponse{Id: data.DTreeID, Name: data.DTreeName}, nil)
	cli.EXPECT().GetQuotaByDTreeId(ctx, data.DTreeID).Return(nil, nil)
	cli.EXPECT().CreateDTreeQuota(ctx, data.DTreeID, data.RequiredBytes).Return(
		&client.DTreeQuotaResponse{Id: "33", SpaceHardQuota: data.RequiredBytes}, nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.ControllerExpandVolume(ctx, data.request())

	// assert
	assert.NoError(t, gotErr)
	assert.Equal(t, data.RequiredBytes, resp.GetCapacityBytes())
	assert.False(t, resp.GetNodeExpansionRequired())
}

func Test_MST_ControllerExpandVolume_FusionStorageDTree_FailedWithDTreeNotExist(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeFusionStorageDTreeExpandData()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock
	p := gomonkey.NewPatches().ApplyMethodReturn(
		app.GetGlobalConfig().K8sUtils, "GetVolumeAttrsByVolumeId",
		data.fakeVolumeAttributes(), nil)
	defer p.Reset()
	cli.EXPECT().GetDTreeByName(ctx, data.ParentName, data.DTreeName).Return(nil, nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.ControllerExpandVolume(ctx, data.request())

	// assert
	assert.Error(t, gotErr)
	assert.Nil(t, resp)
	assert.Contains(t, gotErr.Error(), "does not exist")
}

type fusionStorageDTreeExpand struct {
	BackendName   string
	DTreeName     string
	ParentName    string
	DTreeID       string
	QuotaID       string
	OldCapacity   int64
	RequiredBytes int64
}

func fakeFusionStorageDTreeExpandData() *fusionStorageDTreeExpand {
	return &fusionStorageDTreeExpand{
		BackendName:   "test-fusionstorage-dtree",
		DTreeName:     "test-dtree-volume",
		ParentName:    "test-parent",
		DTreeID:       "11",
		QuotaID:       "22",
		OldCapacity:   1024,
		RequiredBytes: 2048,
	}
}

func (d *fusionStorageDTreeExpand) fakeVolumeAttributes() []map[string]string {
	return []map[string]string{{
		"backend":                          d.BackendName,
		constants.DTreeParentKey:           d.ParentName,
		constants.DisableVerifyCapacityKey: "",
		"name":                             d.DTreeName,
	}}
}

func (d *fusionStorageDTreeExpand) backend(cli client.IRestClient) model.Backend {
	p := &plugin.FusionStorageDTreePlugin{}
	p.SetCli(cli)
	p.SetParentName(d.ParentName)
	p.SetProtocol(constants.ProtocolNfs)
	return model.Backend{
		Name:        d.BackendName,
		ContentName: "test-content-name",
		Storage:     constants.FusionDTree,
		Available:   true,
		Plugin:      p,
	}
}

func (d *fusionStorageDTreeExpand) request() *csi.ControllerExpandVolumeRequest {
	return &csi.ControllerExpandVolumeRequest{
		VolumeId: d.BackendName + "." + d.DTreeName,
		CapacityRange: &csi.CapacityRange{
			RequiredBytes: d.RequiredBytes,
		},
	}
}
