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

package delete_snapshot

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

// Test_MST_DeleteSnapshot_OceanstorNas_Success covers the delete path with the
// converted-name fallback: original name "snap-1" is not found, the storage
// name "snap_1" (dashes replaced) is.
func Test_MST_DeleteSnapshot_OceanstorNas_Success(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeOceanstorNasDeleteSnapshotData()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockOceanstorClientInterface(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock — logic port WWN empty means running on own site by default;
	// original name miss then converted-name hit
	cli.EXPECT().GetCurrentLifWwn().Return("").AnyTimes()
	cli.EXPECT().GetCurrentSiteWwn().Return("").AnyTimes()
	cli.EXPECT().GetFSSnapshotByName(ctx, data.FsID, data.SnapshotName).Return(nil, nil)
	cli.EXPECT().GetFSSnapshotByName(ctx, data.FsID, data.StorageSnapshotName).Return(data.Snapshot(), nil)
	cli.EXPECT().DeleteFSSnapshot(ctx, data.SnapshotID).Return(nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.DeleteSnapshot(ctx, data.request())

	// assert
	assert.NoError(t, gotErr)
	assert.Equal(t, &csi.DeleteSnapshotResponse{}, resp)
}

// Test_MST_DeleteSnapshot_OceanstorNas_SnapshotNotExist covers the idempotent
// path: filesystem snapshot already deleted, return success.
func Test_MST_DeleteSnapshot_OceanstorNas_SnapshotNotExist(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeOceanstorNasDeleteSnapshotData()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockOceanstorClientInterface(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock — neither the original nor the converted name exists
	cli.EXPECT().GetCurrentLifWwn().Return("").AnyTimes()
	cli.EXPECT().GetCurrentSiteWwn().Return("").AnyTimes()
	cli.EXPECT().GetFSSnapshotByName(ctx, data.FsID, data.SnapshotName).Return(nil, nil)
	cli.EXPECT().GetFSSnapshotByName(ctx, data.FsID, data.StorageSnapshotName).Return(nil, nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.DeleteSnapshot(ctx, data.request())

	// assert
	assert.NoError(t, gotErr)
	assert.Equal(t, &csi.DeleteSnapshotResponse{}, resp)
}

type oceanstorNasDeleteSnapshotData struct {
	BackendName         string
	FsID                string
	SnapshotName        string
	StorageSnapshotName string
	SnapshotID          string
}

func fakeOceanstorNasDeleteSnapshotData() *oceanstorNasDeleteSnapshotData {
	return &oceanstorNasDeleteSnapshotData{
		BackendName:         "test-oceanstor-nas",
		FsID:                "2",
		SnapshotName:        "snap-1",
		StorageSnapshotName: "snap_1",
		SnapshotID:          "11",
	}
}

func (d *oceanstorNasDeleteSnapshotData) Snapshot() map[string]any {
	return map[string]any{"ID": d.SnapshotID, "NAME": d.StorageSnapshotName, "PARENTID": d.FsID}
}

func (d *oceanstorNasDeleteSnapshotData) backend(cli client.OceanstorClientInterface) model.Backend {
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

func (d *oceanstorNasDeleteSnapshotData) request() *csi.DeleteSnapshotRequest {
	return &csi.DeleteSnapshotRequest{
		SnapshotId: d.BackendName + "." + d.FsID + "." + d.SnapshotName,
	}
}
