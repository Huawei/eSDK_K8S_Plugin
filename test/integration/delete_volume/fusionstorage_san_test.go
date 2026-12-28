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

func Test_MST_DeleteVolume_FusionStorageSan_SuccessWithoutQoS(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeFusionStorageSanDeleteData()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock — no QoS associated with the volume
	cli.EXPECT().GetVolumeByName(ctx, data.VolumeName).Return(data.Volume, nil)
	cli.EXPECT().GetQoSNameByVolume(ctx, data.VolumeName).Return("", nil)
	cli.EXPECT().DeleteVolume(ctx, data.VolumeName).Return(nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.DeleteVolume(ctx, data.request())

	// assert
	assert.NoError(t, gotErr)
	assert.Equal(t, &csi.DeleteVolumeResponse{}, resp)
}

func Test_MST_DeleteVolume_FusionStorageSan_SuccessWithQoSRemoval(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeFusionStorageSanDeleteData()
	data.QoSName = "fake-qos"
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock — full QoS removal chain before deleting the volume
	cli.EXPECT().GetVolumeByName(ctx, data.VolumeName).Return(data.Volume, nil)
	cli.EXPECT().GetQoSNameByVolume(ctx, data.VolumeName).Return(data.QoSName, nil)
	cli.EXPECT().DisassociateQoSWithVolume(ctx, data.VolumeName, data.QoSName).Return(nil)
	cli.EXPECT().GetAssociateCountOfQoS(ctx, data.QoSName).Return(0, nil)
	cli.EXPECT().DeleteQoS(ctx, data.QoSName).Return(nil)
	cli.EXPECT().DeleteVolume(ctx, data.VolumeName).Return(nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.DeleteVolume(ctx, data.request())

	// assert
	assert.NoError(t, gotErr)
	assert.Equal(t, &csi.DeleteVolumeResponse{}, resp)
}

func Test_MST_DeleteVolume_FusionStorageSan_FailedWithQueryError(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeFusionStorageSanDeleteData()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock
	cli.EXPECT().GetVolumeByName(ctx, data.VolumeName).Return(nil, fmt.Errorf("backend down"))
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.DeleteVolume(ctx, data.request())

	// assert
	assert.Error(t, gotErr)
	assert.Nil(t, resp)
	assert.Contains(t, gotErr.Error(), "backend down")
}

type fusionStorageSanDeleteData struct {
	BackendName string
	VolumeName  string
	QoSName     string
	Volume      map[string]any
}

func fakeFusionStorageSanDeleteData() *fusionStorageSanDeleteData {
	return &fusionStorageSanDeleteData{
		BackendName: "test-fusionstorage-san",
		VolumeName:  "test-san-volume",
		QoSName:     "",
		Volume:      map[string]any{"volName": "test-san-volume", "volId": "1"},
	}
}

func (d *fusionStorageSanDeleteData) backend(cli client.IRestClient) model.Backend {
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

func (d *fusionStorageSanDeleteData) request() *csi.DeleteVolumeRequest {
	return &csi.DeleteVolumeRequest{VolumeId: d.BackendName + "." + d.VolumeName}
}
