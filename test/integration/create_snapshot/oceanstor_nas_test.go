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

// Test_MST_CreateSnapshot_OceanstorNas_Success covers the non-metro filesystem
// snapshot path. Storage-side snapshot name replaces "-" with "_".
func Test_MST_CreateSnapshot_OceanstorNas_Success(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeOceanstorNasSnapshotData()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockOceanstorClientInterface(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock — logic port WWN empty means running on own site by default
	cli.EXPECT().GetCurrentLifWwn().Return("").AnyTimes()
	cli.EXPECT().GetCurrentSiteWwn().Return("").AnyTimes()
	cli.EXPECT().GetFileSystemByName(ctx, data.VolumeName).Return(data.Filesystem(), nil)
	cli.EXPECT().GetFSSnapshotByName(ctx, data.FsID, data.StorageSnapshotName).Return(nil, nil)
	cli.EXPECT().CreateFSSnapshot(ctx, data.StorageSnapshotName, data.FsID).Return(data.Snapshot(), nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.CreateSnapshot(ctx, data.request())

	// assert
	assert.NoError(t, gotErr)
	assert.NotNil(t, resp)
	assert.Equal(t, int64(1073741824), resp.Snapshot.SizeBytes) // fs CAPACITY 2097152 sectors * 512B
	assert.Equal(t, data.BackendName+"."+data.FsID+"."+data.SnapshotName, resp.Snapshot.SnapshotId)
	assert.Equal(t, data.BackendName+"."+data.VolumeName, resp.Snapshot.SourceVolumeId)
	assert.Equal(t, int64(1600000000), resp.Snapshot.CreationTime.Seconds)
	assert.True(t, resp.Snapshot.ReadyToUse)
}

// Test_MST_CreateSnapshot_OceanstorNas_FailedWithFilesystemNotExist covers
// the failure path: source filesystem does not exist on the array.
func Test_MST_CreateSnapshot_OceanstorNas_FailedWithFilesystemNotExist(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeOceanstorNasSnapshotData()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockOceanstorClientInterface(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock
	cli.EXPECT().GetCurrentLifWwn().Return("").AnyTimes()
	cli.EXPECT().GetCurrentSiteWwn().Return("").AnyTimes()
	cli.EXPECT().GetFileSystemByName(ctx, data.VolumeName).Return(nil, nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.CreateSnapshot(ctx, data.request())

	// assert
	assert.Error(t, gotErr)
	assert.Nil(t, resp)
	assert.Contains(t, gotErr.Error(), "does not exist")
}

type oceanstorNasSnapshotData struct {
	BackendName         string
	VolumeName          string
	SnapshotName        string
	StorageSnapshotName string
	FsID                string
}

func fakeOceanstorNasSnapshotData() *oceanstorNasSnapshotData {
	return &oceanstorNasSnapshotData{
		BackendName:         "test-oceanstor-nas",
		VolumeName:          "test-nas-volume",
		SnapshotName:        "snap-1",
		StorageSnapshotName: "snap_1",
		FsID:                "2",
	}
}

func (d *oceanstorNasSnapshotData) Filesystem() map[string]any {
	return map[string]any{
		"ID":       d.FsID,
		"NAME":     d.VolumeName,
		"CAPACITY": "2097152",
	}
}

func (d *oceanstorNasSnapshotData) Snapshot() map[string]any {
	return map[string]any{
		"ID":        "11",
		"TIMESTAMP": "1600000000",
		"PARENTID":  d.FsID,
	}
}

func (d *oceanstorNasSnapshotData) backend(cli client.OceanstorClientInterface) model.Backend {
	p := &plugin.OceanstorNasPlugin{}
	p.SetCli(cli)
	p.SetProduct(constants.OceanStorDoradoV6)
	return model.Backend{
		Name:        d.BackendName,
		ContentName: "test-content-name",
		Storage:     constants.OceanStorNas,
		Available:   true,
		Plugin:      p,
	}
}

func (d *oceanstorNasSnapshotData) request() *csi.CreateSnapshotRequest {
	return &csi.CreateSnapshotRequest{
		SourceVolumeId: d.BackendName + "." + d.VolumeName,
		Name:           d.SnapshotName,
	}
}
