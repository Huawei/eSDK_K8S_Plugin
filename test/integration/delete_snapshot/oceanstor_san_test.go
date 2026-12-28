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

// Test_MST_DeleteSnapshot_OceanstorSan_Success covers the Dorado V6 delete
// path: delete directly, no separate Deactivate-Snapshot task.
func Test_MST_DeleteSnapshot_OceanstorSan_Success(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeOceanstorSanDeleteSnapshotData()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockOceanstorClientInterface(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock
	cli.EXPECT().GetLunSnapshotByName(ctx, data.SnapshotName).Return(data.Snapshot(), nil)
	cli.EXPECT().DeleteLunSnapshot(ctx, data.SnapshotID).Return(nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.DeleteSnapshot(ctx, data.request())

	// assert
	assert.NoError(t, gotErr)
	assert.Equal(t, &csi.DeleteSnapshotResponse{}, resp)
}

// Test_MST_DeleteSnapshot_OceanstorSan_SnapshotNotExist covers the idempotent
// path: snapshot already deleted, return success without touching the array.
func Test_MST_DeleteSnapshot_OceanstorSan_SnapshotNotExist(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeOceanstorSanDeleteSnapshotData()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockOceanstorClientInterface(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock — snapshot does not exist, delete is idempotent
	cli.EXPECT().GetLunSnapshotByName(ctx, data.SnapshotName).Return(nil, nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.DeleteSnapshot(ctx, data.request())

	// assert
	assert.NoError(t, gotErr)
	assert.Equal(t, &csi.DeleteSnapshotResponse{}, resp)
}

type oceanstorSanDeleteSnapshotData struct {
	BackendName  string
	LunID        string
	SnapshotName string
	SnapshotID   string
}

func fakeOceanstorSanDeleteSnapshotData() *oceanstorSanDeleteSnapshotData {
	return &oceanstorSanDeleteSnapshotData{
		BackendName:  "test-oceanstor-san",
		LunID:        "1",
		SnapshotName: "snap-1",
		SnapshotID:   "11",
	}
}

func (d *oceanstorSanDeleteSnapshotData) Snapshot() map[string]any {
	return map[string]any{"ID": d.SnapshotID, "NAME": d.SnapshotName, "PARENTID": d.LunID}
}

func (d *oceanstorSanDeleteSnapshotData) backend(cli client.OceanstorClientInterface) model.Backend {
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

func (d *oceanstorSanDeleteSnapshotData) request() *csi.DeleteSnapshotRequest {
	return &csi.DeleteSnapshotRequest{
		SnapshotId: d.BackendName + "." + d.LunID + "." + d.SnapshotName,
	}
}
