/*
 *  Copyright (c) Huawei Technologies Co., 2026-2026. All rights reserved.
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

package create_snapshot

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

// Test_MST_CreateSnapshot_FusionStorageSan_Success covers the FusionStorage SAN
// snapshot path: create then re-query for size/createTime/volId.
func Test_MST_CreateSnapshot_FusionStorageSan_Success(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeFusionStorageSanSnapshotData()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock — existence check first, then create, then re-query for return info
	cli.EXPECT().GetVolumeByName(ctx, data.VolumeName).Return(data.Volume(), nil)
	cli.EXPECT().GetSnapshotByName(ctx, data.SnapshotName).Return(nil, nil)
	cli.EXPECT().CreateSnapshot(ctx, data.SnapshotName, data.VolumeName).Return(nil)
	cli.EXPECT().GetSnapshotByName(ctx, data.SnapshotName).Return(data.Snapshot(), nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.CreateSnapshot(ctx, data.request())

	// assert
	assert.NoError(t, gotErr)
	assert.NotNil(t, resp)
	assert.Equal(t, int64(2*1024*1024), resp.Snapshot.SizeBytes) // snapshotSize 2 MB
	assert.Equal(t, data.BackendName+".1."+data.SnapshotName, resp.Snapshot.SnapshotId)
	assert.Equal(t, data.BackendName+"."+data.VolumeName, resp.Snapshot.SourceVolumeId)
	assert.Equal(t, int64(1600000000), resp.Snapshot.CreationTime.Seconds)
	assert.True(t, resp.Snapshot.ReadyToUse)
}

// Test_MST_CreateSnapshot_FusionStorageSan_FailedWithLunNotExist covers the
// failure path: source volume does not exist on FusionStorage.
func Test_MST_CreateSnapshot_FusionStorageSan_FailedWithLunNotExist(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeFusionStorageSanSnapshotData()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock
	cli.EXPECT().GetVolumeByName(ctx, data.VolumeName).Return(nil, nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.CreateSnapshot(ctx, data.request())

	// assert
	assert.Error(t, gotErr)
	assert.Nil(t, resp)
	assert.Contains(t, gotErr.Error(), "does not exist")
}

// Test_MST_CreateSnapshot_FusionStorageSan_FailedWithIncompatibleParent covers
// the idempotency conflict: snapshot exists but belongs to another volume.
func Test_MST_CreateSnapshot_FusionStorageSan_FailedWithIncompatibleParent(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeFusionStorageSanSnapshotData()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock — snapshot exists but its fatherName points to another volume
	cli.EXPECT().GetVolumeByName(ctx, data.VolumeName).Return(data.Volume(), nil)
	cli.EXPECT().GetSnapshotByName(ctx, data.SnapshotName).Return(map[string]any{
		"fatherName": "another-volume",
	}, nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.CreateSnapshot(ctx, data.request())

	// assert
	assert.Error(t, gotErr)
	assert.Nil(t, resp)
	assert.Contains(t, gotErr.Error(), "incompatible")
}

type fusionStorageSanSnapshotData struct {
	BackendName  string
	VolumeName   string
	SnapshotName string
}

func fakeFusionStorageSanSnapshotData() *fusionStorageSanSnapshotData {
	return &fusionStorageSanSnapshotData{
		BackendName:  "test-fusionstorage-san",
		VolumeName:   "test-san-volume",
		SnapshotName: "snap-1",
	}
}

func (d *fusionStorageSanSnapshotData) Volume() map[string]any {
	return map[string]any{"volName": d.VolumeName, "volId": float64(1)}
}

func (d *fusionStorageSanSnapshotData) Snapshot() map[string]any {
	return map[string]any{
		"snapshotName": d.SnapshotName,
		"fatherName":   d.VolumeName,
		"volId":        float64(1),
		"createTime":   "1600000000",
		"snapshotSize": float64(2),
	}
}

func (d *fusionStorageSanSnapshotData) backend(cli client.IRestClient) model.Backend {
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

func (d *fusionStorageSanSnapshotData) request() *csi.CreateSnapshotRequest {
	return &csi.CreateSnapshotRequest{
		SourceVolumeId: d.BackendName + "." + d.VolumeName,
		Name:           d.SnapshotName,
	}
}
