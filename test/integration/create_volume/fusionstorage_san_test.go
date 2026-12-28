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

// Package create_volume includes the integration tests of creating volume
package create_volume

import (
	"context"
	"testing"

	"github.com/agiledragon/gomonkey/v2"
	"github.com/container-storage-interface/spec/lib/go/csi"
	"github.com/kubernetes-csi/csi-lib-utils/accessmodes"
	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"
	v1 "k8s.io/api/core/v1"

	"github.com/Huawei/eSDK_K8S_Plugin/v4/csi/app"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/csi/backend/cache"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/csi/backend/model"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/csi/backend/plugin"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/pkg/constants"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/storage/fusionstorage/client"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/test/mocks/mock_client"
)

func Test_MST_CreateVolume_FusionStorageSan_FullFeaturesSuccess(t *testing.T) {
	// arrange
	data := fakeFusionStorageSanCreateData()
	ctx := context.Background()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock
	p := gomonkey.NewPatches().ApplyMethodReturn(
		app.GetGlobalConfig().K8sUtils, "GetVolumeConfiguration", map[string]string{}, nil)
	defer p.Reset()
	cli.EXPECT().GetPoolByName(ctx, data.PoolName).Return(map[string]any{
		"poolId": data.FakePoolID}, nil)
	cli.EXPECT().GetVolumeByName(ctx, data.VolumeName).Return(nil, nil)
	cli.EXPECT().CreateVolume(ctx, gomock.Any()).Return(nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.CreateVolume(ctx, data.request())

	// assert
	assert.NoError(t, gotErr)
	assert.Equal(t, data.response(), resp)
}

func Test_MST_CreateVolume_FusionStorageSan_FailedWithPoolNotExist(t *testing.T) {
	// arrange
	data := fakeFusionStorageSanCreateData()
	ctx := context.Background()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock
	p := gomonkey.NewPatches().ApplyMethodReturn(
		app.GetGlobalConfig().K8sUtils, "GetVolumeConfiguration", map[string]string{}, nil)
	defer p.Reset()
	cli.EXPECT().GetPoolByName(ctx, data.PoolName).Return(nil, nil)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.CreateVolume(ctx, data.request())

	// assert
	assert.Error(t, gotErr)
	assert.Nil(t, resp)
	assert.Contains(t, gotErr.Error(), "storage pool "+data.PoolName+" doesn't exist")
}

func Test_MST_CreateVolume_FusionStorageSan_FailedWithCreateVolumeError(t *testing.T) {
	// arrange
	data := fakeFusionStorageSanCreateData()
	ctx := context.Background()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, data.backend(cli))
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// mock
	p := gomonkey.NewPatches().ApplyMethodReturn(
		app.GetGlobalConfig().K8sUtils, "GetVolumeConfiguration", map[string]string{}, nil)
	defer p.Reset()
	cli.EXPECT().GetPoolByName(ctx, data.PoolName).Return(map[string]any{
		"poolId": data.FakePoolID}, nil)
	cli.EXPECT().GetVolumeByName(ctx, data.VolumeName).Return(nil, nil)
	cli.EXPECT().CreateVolume(ctx, gomock.Any()).Return(context.DeadlineExceeded)
	cli.EXPECT().Logout(ctx)

	// action
	resp, gotErr := csiServer.CreateVolume(ctx, data.request())

	// assert
	assert.Error(t, gotErr)
	assert.Nil(t, resp)
}

type fusionStorageSanCreate struct {
	VolumeName string

	BackendName string
	PoolName    string
	AllocType   string `sc:"allocType"`
	VolumeType  string `sc:"volumeType"`

	Capacity   int64
	FakePoolID float64
}

func fakeFusionStorageSanCreateData() *fusionStorageSanCreate {
	return &fusionStorageSanCreate{
		VolumeName: "pvc-test-name",
		AllocType:  "thin",
		VolumeType: "lun",

		BackendName: "test-fusionstorage-san",
		PoolName:    "test-pool-name",

		Capacity:   1024 * 1024 * 1024, // 1GB
		FakePoolID: 10,
	}
}

func (data *fusionStorageSanCreate) backend(cli client.IRestClient) model.Backend {
	p := &plugin.FusionStorageSanPlugin{}
	p.SetCli(cli)
	return model.Backend{
		Name:        data.BackendName,
		ContentName: "test-content-name",
		Storage:     constants.FusionSan,
		Available:   true,
		Plugin:      p,
		Parameters:  map[string]any{"protocol": "iscsi"},
		Pools: []*model.StoragePool{
			{
				Name:    data.PoolName,
				Storage: constants.FusionSan,
				Parent:  data.BackendName,
				Capabilities: map[string]bool{
					"SupportClone": true,
					"SupportQoS":   true,
					"SupportThick": false,
					"SupportThin":  true,
				},
				Capacities: map[string]string{},
				Plugin:     p,
			},
		},
	}
}

func (data *fusionStorageSanCreate) request() *csi.CreateVolumeRequest {
	accessMode, _ := accessmodes.ToCSIAccessMode([]v1.PersistentVolumeAccessMode{v1.ReadWriteOnce}, false)

	req := &csi.CreateVolumeRequest{
		Name: data.VolumeName,
		Parameters: map[string]string{
			"backend":    data.BackendName,
			"allocType":  data.AllocType,
			"volumeType": data.VolumeType,
		},
		VolumeCapabilities: []*csi.VolumeCapability{
			{
				AccessType: &csi.VolumeCapability_Mount{
					Mount: &csi.VolumeCapability_MountVolume{},
				},
				AccessMode: &csi.VolumeCapability_AccessMode{Mode: accessMode},
			},
		},
		CapacityRange: &csi.CapacityRange{RequiredBytes: data.Capacity},
	}

	return req
}

func (data *fusionStorageSanCreate) response() *csi.CreateVolumeResponse {
	return &csi.CreateVolumeResponse{
		Volume: &csi.Volume{
			// FusionStorage SAN capacity unit is 1MB, so capacity is rounded up to MB
			CapacityBytes: data.Capacity,
			VolumeId:      data.BackendName + "." + data.VolumeName,
			VolumeContext: map[string]string{
				"backend":                          data.BackendName,
				"fsPermission":                     "",
				"name":                             data.VolumeName,
				constants.DTreeParentKey:           "",
				constants.DisableVerifyCapacityKey: "",
			},
			ContentSource:      data.request().GetVolumeContentSource(),
			AccessibleTopology: make([]*csi.Topology, 0),
		},
	}
}
