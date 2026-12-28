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
	"github.com/Huawei/eSDK_K8S_Plugin/v4/storage/oceanstorage/oceanstor/client"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/test/mocks/mock_client"
)

// Test_MST_CreateSnapshot_OceanstorSan_Success covers the Dorado V6 create path:
// create-and-activate in one step, no separate Active-Snapshot task.
func Test_MST_CreateSnapshot_OceanstorSan_Success(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeOceanstorSanSnapshotData()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockOceanstorClientInterface(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock — existence check first, then create, wait-ready and return-info
	cli.EXPECT().GetLunByName(ctx, data.VolumeName).Return(data.Lun(), nil)
	cli.EXPECT().GetLunSnapshotByName(ctx, data.SnapshotName).Return(nil, nil)
	cli.EXPECT().CreateLunSnapshot(ctx, data.SnapshotName, data.LunID).Return(data.Snapshot(), nil)
	cli.EXPECT().GetLunSnapshotByName(ctx, data.SnapshotName).Return(data.readySnapshot(), nil).Times(2)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.CreateSnapshot(ctx, data.request())

	// assert
	assert.NoError(t, gotErr)
	assert.NotNil(t, resp)
	assert.Equal(t, int64(1024), resp.Snapshot.SizeBytes) // USERCAPACITY=2 sectors * 512B
	assert.Equal(t, data.BackendName+"."+data.LunID+"."+data.SnapshotName, resp.Snapshot.SnapshotId)
	assert.Equal(t, data.BackendName+"."+data.VolumeName, resp.Snapshot.SourceVolumeId)
	assert.Equal(t, int64(1600000000), resp.Snapshot.CreationTime.Seconds)
	assert.True(t, resp.Snapshot.ReadyToUse)
}

// Test_MST_CreateSnapshot_OceanstorSan_AlreadyExistsIdempotent covers the
// idempotent path: snapshot with matching PARENTID returns existing info.
func Test_MST_CreateSnapshot_OceanstorSan_AlreadyExistsIdempotent(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeOceanstorSanSnapshotData()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockOceanstorClientInterface(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock — snapshot already exists with the same parent LUN
	cli.EXPECT().GetLunByName(ctx, data.VolumeName).Return(data.Lun(), nil)
	cli.EXPECT().GetLunSnapshotByName(ctx, data.SnapshotName).Return(data.readySnapshot(), nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.CreateSnapshot(ctx, data.request())

	// assert
	assert.NoError(t, gotErr)
	assert.NotNil(t, resp)
	assert.Equal(t, int64(1024), resp.Snapshot.SizeBytes)
	assert.Equal(t, data.BackendName+"."+data.LunID+"."+data.SnapshotName, resp.Snapshot.SnapshotId)
	assert.True(t, resp.Snapshot.ReadyToUse)
}

// Test_MST_CreateSnapshot_OceanstorSan_FailedWithLunNotExist covers the
// failure path: source LUN does not exist on the array.
func Test_MST_CreateSnapshot_OceanstorSan_FailedWithLunNotExist(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeOceanstorSanSnapshotData()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockOceanstorClientInterface(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock
	cli.EXPECT().GetLunByName(ctx, data.VolumeName).Return(nil, nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.CreateSnapshot(ctx, data.request())

	// assert
	assert.Error(t, gotErr)
	assert.Nil(t, resp)
	assert.Contains(t, gotErr.Error(), "does not exist")
}

type oceanstorSanSnapshotData struct {
	BackendName  string
	VolumeName   string
	SnapshotName string
	LunID        string
}

func fakeOceanstorSanSnapshotData() *oceanstorSanSnapshotData {
	return &oceanstorSanSnapshotData{
		BackendName:  "test-oceanstor-san",
		VolumeName:   "test-san-volume",
		SnapshotName: "snap-1",
		LunID:        "1",
	}
}

func (d *oceanstorSanSnapshotData) Lun() map[string]any {
	return map[string]any{"ID": d.LunID, "NAME": d.VolumeName}
}

func (d *oceanstorSanSnapshotData) Snapshot() map[string]any {
	return map[string]any{"ID": "11", "USERCAPACITY": "2"}
}

// readySnapshot is the full snapshot object with running status Active ("43")
func (d *oceanstorSanSnapshotData) readySnapshot() map[string]any {
	return map[string]any{
		"ID":            "11",
		"RUNNINGSTATUS": "43",
		"USERCAPACITY":  "2",
		"TIMESTAMP":     "1600000000",
		"PARENTID":      d.LunID,
	}
}

func (d *oceanstorSanSnapshotData) backend(cli client.OceanstorClientInterface) model.Backend {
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

func (d *oceanstorSanSnapshotData) request() *csi.CreateSnapshotRequest {
	return &csi.CreateSnapshotRequest{
		SourceVolumeId: d.BackendName + "." + d.VolumeName,
		Name:           d.SnapshotName,
	}
}
