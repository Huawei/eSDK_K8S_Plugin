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
	"github.com/Huawei/eSDK_K8S_Plugin/v4/storage/fusionstorage/client"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/test/mocks/mock_client"
)

// Test_MST_DeleteSnapshot_FusionStorageSan_Success covers the FusionStorage
// SAN snapshot delete path.
func Test_MST_DeleteSnapshot_FusionStorageSan_Success(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeFusionStorageSanDeleteSnapshotData()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock
	cli.EXPECT().GetSnapshotByName(ctx, data.SnapshotName).Return(data.Snapshot(), nil)
	cli.EXPECT().DeleteSnapshot(ctx, data.SnapshotName).Return(nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.DeleteSnapshot(ctx, data.request())

	// assert
	assert.NoError(t, gotErr)
	assert.Equal(t, &csi.DeleteSnapshotResponse{}, resp)
}

// Test_MST_DeleteSnapshot_FusionStorageSan_SnapshotNotExist covers the
// idempotent path: snapshot does not exist, return success.
func Test_MST_DeleteSnapshot_FusionStorageSan_SnapshotNotExist(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeFusionStorageSanDeleteSnapshotData()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock — snapshot does not exist, delete is idempotent
	cli.EXPECT().GetSnapshotByName(ctx, data.SnapshotName).Return(nil, nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.DeleteSnapshot(ctx, data.request())

	// assert
	assert.NoError(t, gotErr)
	assert.Equal(t, &csi.DeleteSnapshotResponse{}, resp)
}

type fusionStorageSanDeleteSnapshotData struct {
	BackendName  string
	LunID        string
	SnapshotName string
}

func fakeFusionStorageSanDeleteSnapshotData() *fusionStorageSanDeleteSnapshotData {
	return &fusionStorageSanDeleteSnapshotData{
		BackendName:  "test-fusionstorage-san",
		LunID:        "1",
		SnapshotName: "snap-1",
	}
}

func (d *fusionStorageSanDeleteSnapshotData) Snapshot() map[string]any {
	return map[string]any{
		"snapshotName": d.SnapshotName,
		"fatherName":   "test-san-volume",
		"volId":        float64(1),
	}
}

func (d *fusionStorageSanDeleteSnapshotData) backend(cli client.IRestClient) model.Backend {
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

func (d *fusionStorageSanDeleteSnapshotData) request() *csi.DeleteSnapshotRequest {
	return &csi.DeleteSnapshotRequest{
		SnapshotId: d.BackendName + "." + d.LunID + "." + d.SnapshotName,
	}
}
