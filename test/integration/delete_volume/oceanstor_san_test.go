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

	"github.com/container-storage-interface/spec/lib/go/csi"
	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"

	"github.com/Huawei/eSDK_K8S_Plugin/v4/csi/backend/cache"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/csi/backend/model"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/csi/backend/plugin"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/pkg/constants"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/storage/oceanstorage/oceanstor/client"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/test/mocks/mock_client"
)

func Test_MST_DeleteVolume_OceanstorSan_Success(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeOceanstorSanDeleteData()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockOceanstorClientInterface(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock — pre-check and deleteLocalLun both query the LUN by name
	cli.EXPECT().MakeLunName(data.VolumeName).Return(data.VolumeName)
	cli.EXPECT().GetLunByName(ctx, data.VolumeName).Return(data.Lun(), nil).Times(2)
	cli.EXPECT().DeleteLun(ctx, data.LunID).Return(nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.DeleteVolume(ctx, data.request())

	// assert
	assert.NoError(t, gotErr)
	assert.Equal(t, &csi.DeleteVolumeResponse{}, resp)
}

func Test_MST_DeleteVolume_OceanstorSan_VolumeNotExist(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeOceanstorSanDeleteData()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockOceanstorClientInterface(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock — LUN doesn't exist, delete is idempotent and returns success
	cli.EXPECT().MakeLunName(data.VolumeName).Return(data.VolumeName)
	cli.EXPECT().GetLunByName(ctx, data.VolumeName).Return(nil, nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.DeleteVolume(ctx, data.request())

	// assert
	assert.NoError(t, gotErr)
	assert.Equal(t, &csi.DeleteVolumeResponse{}, resp)
}

func Test_MST_DeleteVolume_OceanstorSan_FailedWithSnapshotExists(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeOceanstorSanDeleteData()
	data.RssObject = `{"SnapShot":"TRUE"}`
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockOceanstorClientInterface(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock
	cli.EXPECT().MakeLunName(data.VolumeName).Return(data.VolumeName)
	cli.EXPECT().GetLunByName(ctx, data.VolumeName).Return(data.Lun(), nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.DeleteVolume(ctx, data.request())

	// assert
	assert.Error(t, gotErr)
	assert.Nil(t, resp)
	assert.Contains(t, gotErr.Error(), "Please delete the snapshots firstly")
}

type oceanstorSanDeleteData struct {
	BackendName string
	VolumeName  string
	LunID       string
	RssObject   string
}

func fakeOceanstorSanDeleteData() *oceanstorSanDeleteData {
	return &oceanstorSanDeleteData{
		BackendName: "test-oceanstor-san",
		VolumeName:  "test-san-volume",
		LunID:       "1",
		RssObject:   `{"HyperMetro":"FALSE"}`,
	}
}

func (d *oceanstorSanDeleteData) Lun() map[string]any {
	return map[string]any{
		"ID":           d.LunID,
		"NAME":         d.VolumeName,
		"HASRSSOBJECT": d.RssObject,
	}
}

func (d *oceanstorSanDeleteData) backend(cli client.OceanstorClientInterface) model.Backend {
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

func (d *oceanstorSanDeleteData) request() *csi.DeleteVolumeRequest {
	return &csi.DeleteVolumeRequest{VolumeId: d.BackendName + "." + d.VolumeName}
}
