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

package backend

import (
	"context"
	"testing"

	"github.com/agiledragon/gomonkey/v2"
	"github.com/stretchr/testify/assert"

	"github.com/Huawei/eSDK_K8S_Plugin/v4/csi/backend"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/pkg/constants"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/storage/fusionstorage/client"
	oceanstorClient "github.com/Huawei/eSDK_K8S_Plugin/v4/storage/oceanstorage/oceanstor/client"
)

// Test_MST_BuildBackend_FusionStorageSan_Success covers the FusionStorage SAN
// backend build with the scsi protocol (host manage IP portals).
func Test_MST_BuildBackend_FusionStorageSan_Success(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := &BuildBackendData{
		BackendName: "test-fusionstorage-san",
		ContentName: "test-content-name",
		Namespace:   "huawei-csi",
		StorageType: constants.FusionSan,
		Urls:        []any{"test-urls"},
		Protocol:    constants.ProtocolScsi,
		Portals:     []any{map[string]any{"host1": "192.168.0.1"}},
		User:        "test-user",
		Pools:       []any{"p0"},
	}

	// mock — the real NewClient builds a RestClient without I/O; stub its
	// Login/SetAccountId methods (client.NewIRestClient itself is inlined
	// into the plugin package and cannot be patched reliably).
	p := gomonkey.NewPatches().
		ApplyFuncReturn(backend.GetStorageBackendInfo, data.fakeBackendConfig(), nil).
		ApplyMethodReturn(&client.RestClient{}, "Login", nil).
		ApplyMethodReturn(&client.RestClient{}, "SetAccountId", nil)
	defer p.Reset()

	// action
	got, err := backend.BuildBackend(ctx, data.getStorageBackendContent())

	// assert
	assert.NoError(t, err)
	assert.NotNil(t, got)
	assert.Equal(t, data.BackendName, got.Name)
	assert.Equal(t, data.ContentName, got.ContentName)
	assert.Equal(t, data.StorageType, got.Storage)
	assert.Equal(t, map[string]any{
		"protocol": constants.ProtocolScsi,
		"portals":  data.Portals,
	}, got.Parameters)
	assert.Len(t, got.Pools, 1)
	assert.Equal(t, "p0", got.Pools[0].Name)
}

// Test_MST_BuildBackend_FusionStorageNas_Success covers the FusionStorage NAS
// backend build with the nfs protocol (single portal).
func Test_MST_BuildBackend_FusionStorageNas_Success(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := &BuildBackendData{
		BackendName: "test-fusionstorage-nas",
		ContentName: "test-content-name",
		Namespace:   "huawei-csi",
		StorageType: constants.FusionNas,
		Urls:        []any{"test-urls"},
		Protocol:    constants.ProtocolNfs,
		Portals:     []any{"192.168.0.1"},
		User:        "test-user",
		Pools:       []any{"p0"},
	}

	// mock — the real NewClient builds a RestClient without I/O; stub its
	// Login/SetAccountId methods (client.NewIRestClient itself is inlined
	// into the plugin package and cannot be patched reliably).
	p := gomonkey.NewPatches().
		ApplyFuncReturn(backend.GetStorageBackendInfo, data.fakeBackendConfig(), nil).
		ApplyMethodReturn(&client.RestClient{}, "Login", nil).
		ApplyMethodReturn(&client.RestClient{}, "SetAccountId", nil)
	defer p.Reset()

	// action
	got, err := backend.BuildBackend(ctx, data.getStorageBackendContent())

	// assert
	assert.NoError(t, err)
	assert.NotNil(t, got)
	assert.Equal(t, data.BackendName, got.Name)
	assert.Equal(t, data.ContentName, got.ContentName)
	assert.Equal(t, data.StorageType, got.Storage)
	assert.Equal(t, map[string]any{
		"protocol": constants.ProtocolNfs,
		"portals":  data.Portals,
	}, got.Parameters)
	assert.Len(t, got.Pools, 1)
	assert.Equal(t, "p0", got.Pools[0].Name)
}

// Test_MST_BuildBackend_OceanstorSan_Success covers the OceanStor SAN backend
// build with the iscsi protocol on a non-V6 product (no V6 client switch).
func Test_MST_BuildBackend_OceanstorSan_Success(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := &BuildBackendData{
		BackendName: "test-oceanstor-san",
		ContentName: "test-content-name",
		Namespace:   "huawei-csi",
		StorageType: constants.OceanStorSan,
		Urls:        []any{"test-urls"},
		Protocol:    constants.ProtocolIscsi,
		Portals:     []any{"192.168.0.1"},
		User:        "test-user",
		Pools:       []any{"p0"},
	}

	// mock
	p := gomonkey.NewPatches().
		ApplyFuncReturn(backend.GetStorageBackendInfo, data.fakeBackendConfig(), nil).
		ApplyFuncReturn(oceanstorClient.NewClient, &oceanstorClient.OceanstorClient{
			RestClient: &oceanstorClient.RestClient{Product: constants.OceanStorV5}}, nil).
		ApplyMethodReturn(&oceanstorClient.RestClient{}, "Login", nil).
		ApplyMethodReturn(&oceanstorClient.RestClient{}, "SetSystemInfo", nil)
	defer p.Reset()

	// action
	got, err := backend.BuildBackend(ctx, data.getStorageBackendContent())

	// assert
	assert.NoError(t, err)
	assert.NotNil(t, got)
	assert.Equal(t, data.BackendName, got.Name)
	assert.Equal(t, data.ContentName, got.ContentName)
	assert.Equal(t, data.StorageType, got.Storage)
	assert.Equal(t, map[string]any{
		"protocol": constants.ProtocolIscsi,
		"portals":  data.Portals,
	}, got.Parameters)
	assert.Len(t, got.Pools, 1)
	assert.Equal(t, "p0", got.Pools[0].Name)
}

// Test_MST_BuildBackend_OceanstorNas_Success covers the OceanStor NAS backend
// build with the nfs protocol.
func Test_MST_BuildBackend_OceanstorNas_Success(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := &BuildBackendData{
		BackendName: "test-oceanstor-nas",
		ContentName: "test-content-name",
		Namespace:   "huawei-csi",
		StorageType: constants.OceanStorNas,
		Urls:        []any{"test-urls"},
		Protocol:    constants.ProtocolNfs,
		Portals:     []any{"192.168.0.1"},
		User:        "test-user",
		Pools:       []any{"p0"},
	}

	// mock
	p := gomonkey.NewPatches().
		ApplyFuncReturn(backend.GetStorageBackendInfo, data.fakeBackendConfig(), nil).
		ApplyFuncReturn(oceanstorClient.NewClient, &oceanstorClient.OceanstorClient{
			RestClient: &oceanstorClient.RestClient{Product: constants.OceanStorV5}}, nil).
		ApplyMethodReturn(&oceanstorClient.RestClient{}, "Login", nil).
		ApplyMethodReturn(&oceanstorClient.RestClient{}, "SetSystemInfo", nil)
	defer p.Reset()

	// action
	got, err := backend.BuildBackend(ctx, data.getStorageBackendContent())

	// assert
	assert.NoError(t, err)
	assert.NotNil(t, got)
	assert.Equal(t, data.BackendName, got.Name)
	assert.Equal(t, data.ContentName, got.ContentName)
	assert.Equal(t, data.StorageType, got.Storage)
	assert.Equal(t, map[string]any{
		"protocol": constants.ProtocolNfs,
		"portals":  data.Portals,
	}, got.Parameters)
	assert.Len(t, got.Pools, 1)
	assert.Equal(t, "p0", got.Pools[0].Name)
}

// Test_MST_BuildBackend_OceanstorDtree_Success covers the OceanStor DTree
// backend build with the nfs protocol and a configured parent filesystem.
func Test_MST_BuildBackend_OceanstorDtree_Success(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := &BuildBackendData{
		BackendName: "test-oceanstor-dtree",
		ContentName: "test-content-name",
		ParentName:  "test-parentname",
		Namespace:   "huawei-csi",
		StorageType: constants.OceanStorDtree,
		Urls:        []any{"test-urls"},
		Protocol:    constants.ProtocolNfs,
		Portals:     []any{"192.168.0.1"},
		User:        "test-user",
	}

	// mock
	p := gomonkey.NewPatches().
		ApplyFuncReturn(backend.GetStorageBackendInfo, data.fakeBackendConfig(), nil).
		ApplyFuncReturn(oceanstorClient.NewClient, &oceanstorClient.OceanstorClient{
			RestClient: &oceanstorClient.RestClient{Product: constants.OceanStorV5}}, nil).
		ApplyMethodReturn(&oceanstorClient.RestClient{}, "Login", nil).
		ApplyMethodReturn(&oceanstorClient.RestClient{}, "SetSystemInfo", nil)
	defer p.Reset()

	// action
	got, err := backend.BuildBackend(ctx, data.getStorageBackendContent())

	// assert
	assert.NoError(t, err)
	assert.NotNil(t, got)
	assert.Equal(t, data.BackendName, got.Name)
	assert.Equal(t, data.ContentName, got.ContentName)
	assert.Equal(t, data.StorageType, got.Storage)
	assert.Equal(t, map[string]any{
		"parentname": data.ParentName,
		"protocol":   constants.ProtocolNfs,
		"portals":    data.Portals,
	}, got.Parameters)
	// dtree storage registers the backend itself as the pool
	assert.Len(t, got.Pools, 1)
	assert.Equal(t, data.BackendName, got.Pools[0].Name)
}
