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

package volume

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/Huawei/eSDK_K8S_Plugin/v4/test/mocks/mock_client"
)

func TestSAN_preCreatePoolId(t *testing.T) {
	tests := []struct {
		name    string
		pool    map[string]interface{}
		wantErr bool
	}{
		{
			name:    "valid float64 poolId",
			pool:    map[string]interface{}{"poolId": float64(10)},
			wantErr: false,
		},
		{
			name:    "missing poolId key",
			pool:    map[string]interface{}{"other": "value"},
			wantErr: true,
		},
		{
			name:    "poolId wrong type",
			pool:    map[string]interface{}{"poolId": "10"},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			ctx := context.Background()
			mockCtrl := gomock.NewController(t)
			cli := mock_client.NewMockIRestClient(mockCtrl)
			cli.EXPECT().GetPoolByName(ctx, "pool-name").Return(tt.pool, nil)
			san := NewSAN(cli)
			params := map[string]interface{}{
				"name":        "vol-name",
				"storagepool": "pool-name",
			}

			// act
			err := san.preCreate(ctx, params)

			// assert
			if tt.wantErr {
				require.Error(t, err)
				_, exist := params["poolId"]
				require.False(t, exist)
				return
			}
			require.NoError(t, err)
			require.Equal(t, int64(10), params["poolId"])
		})
	}
}

func TestSAN_getQoS(t *testing.T) {
	t.Run("InvalidQoSConfig", func(t *testing.T) {
		// arrange
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		san := NewSAN(cli)
		params := map[string]interface{}{"qos": "invalid-qos-config"}

		// act
		err := san.getQoS(context.Background(), params)

		// assert
		require.Error(t, err)
	})

	t.Run("EmptyQoSConfig", func(t *testing.T) {
		// arrange
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		san := NewSAN(cli)
		params := map[string]interface{}{"qos": ""}

		// act
		err := san.getQoS(context.Background(), params)

		// assert
		require.NoError(t, err)
	})
}

func TestSAN_preCreateErrors(t *testing.T) {
	t.Run("SanNameNotString", func(t *testing.T) {
		// arrange
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		san := NewSAN(cli)

		// act
		err := san.preCreate(context.Background(), map[string]interface{}{"name": 123})

		// assert
		require.ErrorContains(t, err, "convert sanName to string failed")
	})

	t.Run("GetPoolByNameError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetPoolByName(ctx, "pool").Return(nil, errors.New("mock get pool error"))
		san := NewSAN(cli)

		// act
		err := san.preCreate(ctx, map[string]interface{}{"name": "vol", "storagepool": "pool"})

		// assert
		require.ErrorContains(t, err, "get storage pool pool error")
	})
}

func TestSAN_createLun(t *testing.T) {
	t.Run("SanNameNotString", func(t *testing.T) {
		// arrange
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		san := NewSAN(cli)

		// act
		_, err := san.createLun(context.Background(), map[string]interface{}{"name": 123}, nil)

		// assert
		require.ErrorContains(t, err, "convert sanName to string failed")
	})

	t.Run("GetVolumeByNameError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetVolumeByName(ctx, "vol").Return(nil, errors.New("mock get vol error"))
		san := NewSAN(cli)

		// act
		_, err := san.createLun(ctx, map[string]interface{}{"name": "vol"}, nil)

		// assert
		require.ErrorContains(t, err, "get LUN vol error")
		require.ErrorContains(t, err, "mock get vol error")
	})

	t.Run("CreateVolumeError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetVolumeByName(ctx, "vol").Return(nil, nil)
		cli.EXPECT().CreateVolume(ctx, gomock.Any()).Return(errors.New("mock create error"))
		san := NewSAN(cli)

		// act
		_, err := san.createLun(ctx, map[string]interface{}{"name": "vol"}, nil)

		// assert
		require.ErrorContains(t, err, "create LUN vol error")
		require.ErrorContains(t, err, "mock create error")
	})

	t.Run("CreateVolumeSuccess", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetVolumeByName(ctx, "vol").Return(nil, nil)
		cli.EXPECT().CreateVolume(ctx, gomock.Any()).Return(nil)
		san := NewSAN(cli)

		// act
		res, err := san.createLun(ctx, map[string]interface{}{"name": "vol"}, nil)

		// assert
		require.NoError(t, err)
		require.Equal(t, "vol", res["volumeName"])
	})
}

func TestSAN_prepareVolObj_NameNotString(t *testing.T) {
	// arrange
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	san := NewSAN(cli)

	// act
	_, err := san.prepareVolObj(context.Background(), map[string]interface{}{"name": 123}, nil)

	// assert
	require.ErrorContains(t, err, "expecting string for volume name")
}

func TestSAN_createQoS(t *testing.T) {
	t.Run("VolumeNameNotString", func(t *testing.T) {
		// arrange
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		san := NewSAN(cli)
		params := map[string]interface{}{"qos": map[string]int{"maxIOPS": 100}}
		taskResult := map[string]interface{}{}

		// act
		_, err := san.createQoS(context.Background(), params, taskResult)

		// assert
		require.ErrorContains(t, err, "convert volName to string failed")
	})

	t.Run("AddQoSError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetQoSNameByVolume(ctx, "vol").Return("", nil)
		cli.EXPECT().CreateQoS(ctx, gomock.Any(), gomock.Any()).Return(errors.New("mock create qos error"))
		san := NewSAN(cli)
		params := map[string]interface{}{"qos": map[string]int{"maxIOPS": 100}}
		taskResult := map[string]interface{}{"volumeName": "vol"}

		// act
		_, err := san.createQoS(ctx, params, taskResult)

		// assert
		require.ErrorContains(t, err, "create qos")
		require.ErrorContains(t, err, "mock create qos error")
	})
}

func TestSAN_clone(t *testing.T) {
	t.Run("CloneFromNotString", func(t *testing.T) {
		// arrange
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		san := NewSAN(cli)

		// act
		err := san.clone(context.Background(), map[string]interface{}{"clonefrom": 123})

		// assert
		require.ErrorContains(t, err, "convert cloneFrom to string failed")
	})

	t.Run("GetVolumeByNameError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetVolumeByName(ctx, "src").Return(nil, errors.New("mock get src error"))
		san := NewSAN(cli)

		// act
		err := san.clone(ctx, map[string]interface{}{"clonefrom": "src"})

		// assert
		require.ErrorContains(t, err, "get clone src vol src error")
	})

	t.Run("SrcVolumeNotExist", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetVolumeByName(ctx, "src").Return(nil, nil)
		san := NewSAN(cli)

		// act
		err := san.clone(ctx, map[string]interface{}{"clonefrom": "src"})

		// assert
		require.ErrorContains(t, err, "clone src vol src does not exist")
	})

	t.Run("CapacityLessThanSrcVolume", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetVolumeByName(ctx, "src").Return(map[string]interface{}{"volSize": float64(100)}, nil)
		san := NewSAN(cli)

		// act
		err := san.clone(ctx, map[string]interface{}{"clonefrom": "src", "capacity": int64(10)})

		// assert
		require.ErrorContains(t, err, "clone vol capacity must be >= src src")
	})

	t.Run("CreateSnapshotError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetVolumeByName(ctx, "src").Return(map[string]interface{}{"volSize": float64(100)}, nil)
		cli.EXPECT().CreateSnapshot(ctx, gomock.Any(), "src").Return(errors.New("mock create snap error"))
		san := NewSAN(cli)

		// act
		err := san.clone(ctx, map[string]interface{}{"clonefrom": "src", "capacity": int64(200)})

		// assert
		require.ErrorContains(t, err, "create snapshot")
		require.ErrorContains(t, err, "mock create snap error")
	})

	t.Run("VolNameNotString", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetVolumeByName(ctx, "src").Return(map[string]interface{}{"volSize": float64(100)}, nil)
		cli.EXPECT().CreateSnapshot(ctx, gomock.Any(), "src").Return(nil)
		cli.EXPECT().DeleteSnapshot(ctx, gomock.Any()).Return(nil)
		san := NewSAN(cli)

		// act
		err := san.clone(ctx, map[string]interface{}{"clonefrom": "src", "capacity": int64(200)})

		// assert
		require.ErrorContains(t, err, "convert volName to string failed")
	})

	t.Run("CreateVolumeFromSnapshotError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetVolumeByName(ctx, "src").Return(map[string]interface{}{"volSize": float64(100)}, nil)
		cli.EXPECT().CreateSnapshot(ctx, gomock.Any(), "src").Return(nil)
		cli.EXPECT().CreateVolumeFromSnapshot(ctx, "vol", int64(200), gomock.Any()).
			Return(errors.New("mock create from snap error"))
		cli.EXPECT().DeleteSnapshot(ctx, gomock.Any()).Return(nil)
		san := NewSAN(cli)

		// act
		err := san.clone(ctx, map[string]interface{}{
			"clonefrom": "src", "capacity": int64(200), "name": "vol"})

		// assert
		require.ErrorContains(t, err, "create volume vol from")
		require.ErrorContains(t, err, "mock create from snap error")
	})
}

func TestSAN_createFromSnapshot(t *testing.T) {
	t.Run("FromSnapshotNotString", func(t *testing.T) {
		// arrange
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		san := NewSAN(cli)

		// act
		err := san.createFromSnapshot(context.Background(), map[string]interface{}{"fromSnapshot": 123})

		// assert
		require.ErrorContains(t, err, "convert srcSnapshotName to string failed")
	})

	t.Run("GetSnapshotByNameError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetSnapshotByName(ctx, "snap").Return(nil, errors.New("mock get snap error"))
		san := NewSAN(cli)

		// act
		err := san.createFromSnapshot(ctx, map[string]interface{}{"fromSnapshot": "snap"})

		// assert
		require.ErrorContains(t, err, "get clone src snapshot snap error")
	})

	t.Run("SrcSnapshotNotExist", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetSnapshotByName(ctx, "snap").Return(nil, nil)
		san := NewSAN(cli)

		// act
		err := san.createFromSnapshot(ctx, map[string]interface{}{"fromSnapshot": "snap"})

		// assert
		require.ErrorContains(t, err, "src snapshot snap does not exist")
	})

	t.Run("CapacityLessThanSrcSnapshot", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetSnapshotByName(ctx, "snap").
			Return(map[string]interface{}{"snapshotSize": float64(100)}, nil)
		san := NewSAN(cli)

		// act
		err := san.createFromSnapshot(ctx,
			map[string]interface{}{"fromSnapshot": "snap", "capacity": int64(10)})

		// assert
		require.ErrorContains(t, err, "clone vol capacity must be >= src snapshot snap")
	})

	t.Run("VolNameNotString", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetSnapshotByName(ctx, "snap").
			Return(map[string]interface{}{"snapshotSize": float64(100)}, nil)
		san := NewSAN(cli)

		// act
		err := san.createFromSnapshot(ctx,
			map[string]interface{}{"fromSnapshot": "snap", "capacity": int64(200)})

		// assert
		require.ErrorContains(t, err, "convert volName to string failed")
	})

	t.Run("CreateVolumeFromSnapshotError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetSnapshotByName(ctx, "snap").
			Return(map[string]interface{}{"snapshotSize": float64(100)}, nil)
		cli.EXPECT().CreateVolumeFromSnapshot(ctx, "vol", int64(200), "snap").
			Return(errors.New("mock clone error"))
		san := NewSAN(cli)

		// act
		err := san.createFromSnapshot(ctx, map[string]interface{}{
			"fromSnapshot": "snap", "capacity": int64(200), "name": "vol"})

		// assert
		require.ErrorContains(t, err, "clone snapshot snap to vol error")
		require.ErrorContains(t, err, "mock clone error")
	})
}

func TestSAN_Query(t *testing.T) {
	t.Run("GetVolumeByNameError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetVolumeByName(ctx, "vol").Return(nil, errors.New("mock get vol error"))
		san := NewSAN(cli)

		// act
		_, err := san.Query(ctx, "vol")

		// assert
		require.ErrorContains(t, err, "get volume by name vol error")
	})

	t.Run("VolumeNotExist", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetVolumeByName(ctx, "vol").Return(nil, nil)
		san := NewSAN(cli)

		// act
		_, err := san.Query(ctx, "vol")

		// assert
		require.ErrorContains(t, err, "lun vol to query does not exist")
	})

	t.Run("Success", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetVolumeByName(ctx, "vol").Return(map[string]interface{}{
			"wwn": "mock-wwn", "volSize": float64(100)}, nil)
		san := NewSAN(cli)

		// act
		vol, err := san.Query(ctx, "vol")

		// assert
		require.NoError(t, err)
		wwn, err := vol.GetLunWWN()
		require.NoError(t, err)
		require.Equal(t, "mock-wwn", wwn)
	})
}

func TestSAN_Delete(t *testing.T) {
	t.Run("GetVolumeByNameError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetVolumeByName(ctx, "vol").Return(nil, errors.New("mock get vol error"))
		san := NewSAN(cli)

		// act
		err := san.Delete(ctx, "vol")

		// assert
		require.ErrorContains(t, err, "get volume by name vol error")
	})

	t.Run("RemoveQoSError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetVolumeByName(ctx, "vol").Return(map[string]interface{}{"volSize": float64(1)}, nil)
		cli.EXPECT().GetQoSNameByVolume(ctx, "vol").Return("mock-qos", nil)
		cli.EXPECT().DisassociateQoSWithVolume(ctx, "vol", "mock-qos").
			Return(errors.New("mock disassociate error"))
		san := NewSAN(cli)

		// act
		err := san.Delete(ctx, "vol")

		// assert
		require.ErrorContains(t, err, "remove QoS of volume vol error")
		require.ErrorContains(t, err, "mock disassociate error")
	})

	t.Run("Success", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetVolumeByName(ctx, "vol").Return(map[string]interface{}{"volSize": float64(1)}, nil)
		cli.EXPECT().GetQoSNameByVolume(ctx, "vol").Return("", nil)
		cli.EXPECT().DeleteVolume(ctx, "vol").Return(nil)
		san := NewSAN(cli)

		// act
		err := san.Delete(ctx, "vol")

		// assert
		require.NoError(t, err)
	})
}

func TestSAN_Expand(t *testing.T) {
	t.Run("GetVolumeByNameError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetVolumeByName(ctx, "vol").Return(nil, errors.New("mock get lun error"))
		san := NewSAN(cli)

		// act
		_, err := san.Expand(ctx, "vol", 200)

		// assert
		require.ErrorContains(t, err, "get lun by name vol error")
	})

	t.Run("LunNotExist", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetVolumeByName(ctx, "vol").Return(nil, nil)
		san := NewSAN(cli)

		// act
		_, err := san.Expand(ctx, "vol", 200)

		// assert
		require.ErrorContains(t, err, "lun vol to expand does not exist")
	})

	t.Run("NewSizeLessThanCurSize", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetVolumeByName(ctx, "vol").Return(map[string]interface{}{
			"volType": float64(0), "volSize": float64(100),
			"volName": "vol", "poolId": float64(1)}, nil)
		san := NewSAN(cli)

		// act
		_, err := san.Expand(ctx, "vol", 10)

		// assert
		require.ErrorContains(t, err, "newSize 10 must be greater than or equal to curSize 100")
	})

	t.Run("SizeNotChanged", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetVolumeByName(ctx, "vol").Return(map[string]interface{}{
			"volType": float64(1), "volSize": float64(100),
			"volName": "vol", "poolId": float64(1)}, nil)
		san := NewSAN(cli)

		// act
		isAttached, err := san.Expand(ctx, "vol", 100)

		// assert
		require.NoError(t, err)
		require.True(t, isAttached)
	})

	t.Run("GetPoolByIdError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetVolumeByName(ctx, "vol").Return(map[string]interface{}{
			"volType": float64(1), "volSize": float64(100),
			"volName": "vol", "poolId": float64(1)}, nil)
		cli.EXPECT().GetPoolById(ctx, int64(1)).Return(nil, errors.New("mock get pool error"))
		san := NewSAN(cli)

		// act
		_, err := san.Expand(ctx, "vol", 200)

		// assert
		require.ErrorContains(t, err, "get storage pool 1 info error")
	})

	t.Run("PoolNotExist", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetVolumeByName(ctx, "vol").Return(map[string]interface{}{
			"volType": float64(1), "volSize": float64(100),
			"volName": "vol", "poolId": float64(1)}, nil)
		cli.EXPECT().GetPoolById(ctx, int64(1)).Return(nil, nil)
		san := NewSAN(cli)

		// act
		_, err := san.Expand(ctx, "vol", 200)

		// assert
		require.ErrorContains(t, err, "storage pool 1 does not exist")
	})

	t.Run("ExtendVolumeError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetVolumeByName(ctx, "vol").Return(map[string]interface{}{
			"volType": float64(1), "volSize": float64(100),
			"volName": "vol", "poolId": float64(1)}, nil)
		cli.EXPECT().GetPoolById(ctx, int64(1)).Return(map[string]interface{}{"poolId": float64(1)}, nil)
		cli.EXPECT().ExtendVolume(ctx, "vol", int64(200)).Return(errors.New("mock extend error"))
		san := NewSAN(cli)

		// act
		_, err := san.Expand(ctx, "vol", 200)

		// assert
		require.ErrorContains(t, err, "expand volume vol error")
	})

	t.Run("Success", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetVolumeByName(ctx, "vol").Return(map[string]interface{}{
			"volType": float64(1), "volSize": float64(100),
			"volName": "vol", "poolId": float64(1)}, nil)
		cli.EXPECT().GetPoolById(ctx, int64(1)).Return(map[string]interface{}{"poolId": float64(1)}, nil)
		cli.EXPECT().ExtendVolume(ctx, "vol", int64(200)).Return(nil)
		san := NewSAN(cli)

		// act
		isAttached, err := san.Expand(ctx, "vol", 200)

		// assert
		require.NoError(t, err)
		require.True(t, isAttached)
	})
}

func TestSAN_preExpandCheckCapacity_LocalParentIdInvalid(t *testing.T) {
	// arrange
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	san := NewSAN(cli)

	// act
	_, err := san.preExpandCheckCapacity(context.Background(), map[string]interface{}{}, nil)

	// assert
	require.ErrorContains(t, err, "convert localParentId to string failed")
}

func TestSAN_expandLocalLun(t *testing.T) {
	t.Run("LunNameNotString", func(t *testing.T) {
		// arrange
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		san := NewSAN(cli)

		// act
		_, err := san.expandLocalLun(context.Background(), map[string]interface{}{}, nil)

		// assert
		require.ErrorContains(t, err, "convert lunName to string failed")
	})

	t.Run("SizeNotInt64", func(t *testing.T) {
		// arrange
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		san := NewSAN(cli)

		// act
		_, err := san.expandLocalLun(context.Background(), map[string]interface{}{
			"lunName": "vol"}, nil)

		// assert
		require.ErrorContains(t, err, "convert newSize to int64 failed")
	})
}

func TestSAN_CreateSnapshot(t *testing.T) {
	t.Run("GetVolumeByNameError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetVolumeByName(ctx, "vol").Return(nil, errors.New("mock get lun error"))
		san := NewSAN(cli)

		// act
		_, err := san.CreateSnapshot(ctx, "vol", "snap")

		// assert
		require.ErrorContains(t, err, "get lun by name vol error")
	})

	t.Run("LunNotExist", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetVolumeByName(ctx, "vol").Return(nil, nil)
		san := NewSAN(cli)

		// act
		_, err := san.CreateSnapshot(ctx, "vol", "snap")

		// assert
		require.ErrorContains(t, err, "create snapshot from Lun vol does not exist")
	})

	t.Run("GetSnapshotByNameError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetVolumeByName(ctx, "vol").
			Return(map[string]interface{}{"volId": float64(1)}, nil)
		cli.EXPECT().GetSnapshotByName(ctx, "snap").Return(nil, errors.New("mock get snap error"))
		san := NewSAN(cli)

		// act
		_, err := san.CreateSnapshot(ctx, "vol", "snap")

		// assert
		require.ErrorContains(t, err, "get lun snapshot by name snap error")
	})

	t.Run("SnapshotFatherIncompatible", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetVolumeByName(ctx, "vol").
			Return(map[string]interface{}{"volId": float64(1)}, nil)
		cli.EXPECT().GetSnapshotByName(ctx, "snap").Return(map[string]interface{}{
			"fatherName": "other-lun", "snapshotSize": float64(1), "createTime": "1"}, nil)
		san := NewSAN(cli)

		// act
		_, err := san.CreateSnapshot(ctx, "vol", "snap")

		// assert
		require.ErrorContains(t, err, "snapshot snap is already exist, but the parent LUN vol is incompatible")
	})

	t.Run("CreateSnapshotErrorInFlow", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetVolumeByName(ctx, "vol").
			Return(map[string]interface{}{"volId": float64(1)}, nil)
		cli.EXPECT().GetSnapshotByName(ctx, "snap").Return(nil, nil)
		cli.EXPECT().CreateSnapshot(ctx, "snap", "vol").Return(errors.New("mock create snap error"))
		san := NewSAN(cli)

		// act
		_, err := san.CreateSnapshot(ctx, "vol", "snap")

		// assert
		require.ErrorContains(t, err, "create snapshot snap for lun vol error")
	})

	t.Run("RegetSnapshotError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetVolumeByName(ctx, "vol").
			Return(map[string]interface{}{"volId": float64(1)}, nil)
		cli.EXPECT().GetSnapshotByName(ctx, "snap").Return(nil, nil)
		cli.EXPECT().CreateSnapshot(ctx, "snap", "vol").Return(nil)
		cli.EXPECT().GetSnapshotByName(ctx, "snap").Return(nil, errors.New("mock reget snap error"))
		san := NewSAN(cli)

		// act
		_, err := san.CreateSnapshot(ctx, "vol", "snap")

		// assert
		require.ErrorContains(t, err, "get lun snapshot by name snap error")
	})

	t.Run("Success", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetVolumeByName(ctx, "vol").
			Return(map[string]interface{}{"volId": float64(1)}, nil)
		cli.EXPECT().GetSnapshotByName(ctx, "snap").Return(nil, nil)
		cli.EXPECT().CreateSnapshot(ctx, "snap", "vol").Return(nil)
		cli.EXPECT().GetSnapshotByName(ctx, "snap").Return(map[string]interface{}{
			"fatherName": "vol", "snapshotSize": float64(2), "createTime": "10"}, nil)
		san := NewSAN(cli)

		// act
		res, err := san.CreateSnapshot(ctx, "vol", "snap")

		// assert
		require.NoError(t, err)
		require.Equal(t, int64(10), res["CreationTime"])
	})
}

func TestSAN_DeleteSnapshot(t *testing.T) {
	t.Run("GetSnapshotByNameError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetSnapshotByName(ctx, "snap").Return(nil, errors.New("mock get snap error"))
		san := NewSAN(cli)

		// act
		err := san.DeleteSnapshot(ctx, "snap")

		// assert
		require.ErrorContains(t, err, "get lun snapshot by name snap error")
	})

	t.Run("DeleteSnapshotError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetSnapshotByName(ctx, "snap").
			Return(map[string]interface{}{"fatherName": "vol"}, nil)
		cli.EXPECT().DeleteSnapshot(ctx, "snap").Return(errors.New("mock delete snap error"))
		san := NewSAN(cli)

		// act
		err := san.DeleteSnapshot(ctx, "snap")

		// assert
		require.ErrorContains(t, err, "delete snapshot snap error")
	})
}

func TestSAN_createSnapshot(t *testing.T) {
	t.Run("CreateSnapshotError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().CreateSnapshot(ctx, "snap", "vol").Return(errors.New("mock create snap error"))
		san := NewSAN(cli)
		params := map[string]interface{}{"lunName": "vol", "snapshotName": "snap"}

		// act
		_, err := san.createSnapshot(ctx, params, nil)

		// assert
		require.ErrorContains(t, err, "create snapshot snap for lun vol error")
		assert.ErrorContains(t, err, "mock create snap error")
	})
}
