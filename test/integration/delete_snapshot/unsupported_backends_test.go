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
	"github.com/Huawei/eSDK_K8S_Plugin/v4/test/mocks/mock_client"
)

// Test_MST_DeleteSnapshot_OceanstorDtree_NotImplemented guards the interface
// semantics: oceanstor-dtree rejects snapshot deletion explicitly.
func Test_MST_DeleteSnapshot_OceanstorDtree_NotImplemented(t *testing.T) {
	// arrange
	ctx := context.Background()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockOceanstorClientInterface(mockCtrl)
	backendName := "test-oceanstor-dtree"
	p := &plugin.OceanstorDTreePlugin{}
	p.SetCli(cli)
	cache.BackendCacheProvider.Store(ctx, backendName, model.Backend{
		Name:        backendName,
		ContentName: "test-content-name",
		Storage:     constants.OceanStorDtree,
		Available:   true,
		Plugin:      p,
	})
	defer cache.BackendCacheProvider.Delete(ctx, backendName)

	// mock
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.DeleteSnapshot(ctx, &csi.DeleteSnapshotRequest{
		SnapshotId: backendName + ".0.snap-1",
	})

	// assert
	assert.Error(t, gotErr)
	assert.Nil(t, resp)
	assert.Contains(t, gotErr.Error(), "not implement")
}

// Test_MST_DeleteSnapshot_FusionStorageNas_NotImplemented guards the interface
// semantics: fusionstorage-nas rejects snapshot deletion explicitly.
func Test_MST_DeleteSnapshot_FusionStorageNas_NotImplemented(t *testing.T) {
	// arrange
	ctx := context.Background()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	backendName := "test-fusionstorage-nas"
	p := &plugin.FusionStorageNasPlugin{}
	p.SetCli(cli)
	cache.BackendCacheProvider.Store(ctx, backendName, model.Backend{
		Name:        backendName,
		ContentName: "test-content-name",
		Storage:     constants.FusionNas,
		Available:   true,
		Plugin:      p,
	})
	defer cache.BackendCacheProvider.Delete(ctx, backendName)

	// mock
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.DeleteSnapshot(ctx, &csi.DeleteSnapshotRequest{
		SnapshotId: backendName + ".0.snap-1",
	})

	// assert
	assert.Error(t, gotErr)
	assert.Nil(t, resp)
	assert.Contains(t, gotErr.Error(), "unimplemented")
}

// Test_MST_DeleteSnapshot_FusionStorageDtree_NotSupported guards the interface
// semantics: fusionstorage-dtree rejects snapshot deletion explicitly.
func Test_MST_DeleteSnapshot_FusionStorageDtree_NotSupported(t *testing.T) {
	// arrange
	ctx := context.Background()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	backendName := "test-fusionstorage-dtree"
	p := &plugin.FusionStorageDTreePlugin{}
	p.SetCli(cli)
	cache.BackendCacheProvider.Store(ctx, backendName, model.Backend{
		Name:        backendName,
		ContentName: "test-content-name",
		Storage:     constants.FusionDTree,
		Available:   true,
		Plugin:      p,
	})
	defer cache.BackendCacheProvider.Delete(ctx, backendName)

	// mock
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.DeleteSnapshot(ctx, &csi.DeleteSnapshotRequest{
		SnapshotId: backendName + ".0.snap-1",
	})

	// assert
	assert.Error(t, gotErr)
	assert.Nil(t, resp)
	assert.Contains(t, gotErr.Error(), "not support snapshot feature")
}
