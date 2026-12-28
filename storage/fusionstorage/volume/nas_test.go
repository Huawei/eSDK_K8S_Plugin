/*
 *  Copyright (c) Huawei Technologies Co., Ltd. 2020-2026. All rights reserved.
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
	"reflect"
	"testing"

	"github.com/agiledragon/gomonkey/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/Huawei/eSDK_K8S_Plugin/v4/storage/fusionstorage/client"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/storage/fusionstorage/types"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/test/mocks/mock_client"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/utils/log"
)

const (
	logName = "expandTest.log"
)

var testClient *client.RestClient
var ctx context.Context

func TestMain(m *testing.M) {
	log.MockInitLogging(logName)
	defer log.MockStopLogging(logName)

	ctx = context.TODO()

	m.Run()
}

func TestPreCreate(t *testing.T) {
	t.Run("Normal", func(t *testing.T) {
		m := gomonkey.ApplyMethod(reflect.TypeOf(testClient),
			"GetPoolByName",
			func(_ *client.RestClient, ctx context.Context, poolName string) (map[string]interface{}, error) {
				return map[string]interface{}{"mock": "mock"}, nil
			})
		defer m.Reset()

		nas := NewNAS(testClient)
		err := nas.preCreate(context.TODO(), map[string]interface{}{
			"protocol":   "nfs",
			"authclient": "*",
			"name":       "mock-name",
		})
		require.NoError(t, err)
	})

	t.Run("Auth client empty", func(t *testing.T) {
		nas := NewNAS(testClient)
		err := nas.preCreate(context.TODO(), map[string]interface{}{
			"protocol": "nfs",
			"name":     "mock-name",
		})
		require.Error(t, err)
	})

	t.Run("DPC without auth client", func(t *testing.T) {
		nas := NewNAS(testClient)
		err := nas.preCreate(context.TODO(), map[string]interface{}{
			"name":     "mock-name",
			"protocol": "dpc",
		})
		require.NoError(t, err)
	})

	t.Run("Name is empty", func(t *testing.T) {
		m := gomonkey.ApplyMethod(reflect.TypeOf(testClient),
			"GetPoolByName",
			func(_ *client.RestClient, ctx context.Context, poolName string) (map[string]interface{}, error) {
				return map[string]interface{}{"mock": "mock"}, nil
			})
		defer m.Reset()

		nas := NewNAS(testClient)
		err := nas.preCreate(context.TODO(), map[string]interface{}{
			"protocol":   "nfs",
			"authclient": "*",
		})
		require.Error(t, err)
	})
}

func TestExpandWithNormal(t *testing.T) {
	t.Run("Normal", func(t *testing.T) {
		p := gomonkey.ApplyMethod(reflect.TypeOf(testClient), "GetFileSystemByName",
			func(_ *client.RestClient, _ context.Context, _ string) (map[string]interface{}, error) {
				return map[string]interface{}{
					"id": float64(522),
				}, nil
			}).ApplyMethodReturn(testClient, "QueryQuotaByFsId",
			&client.QueryQuotaResponse{
				Id: "522@2", SpaceHardQuota: 2147483648, SpaceSoftQuota: 18446744073709551615,
			}, nil).ApplyMethod(reflect.TypeOf(testClient), "UpdateQuota",
			func(_ *client.RestClient, _ context.Context, param map[string]interface{}) error {
				_, exitId := param["id"]
				_, exitHardQuota := param["space_hard_quota"]
				_, exitSoftQuota := param["space_soft_quota"]
				if exitId && (exitSoftQuota || exitHardQuota) {
					return nil
				}
				return errors.New("fail")
			})
		defer p.Reset()

		nas := NewNAS(testClient)
		err := nas.Expand(context.TODO(), "123", 3221225472)
		require.NoError(t, err)
	})
}

func TestExpandWithFileSystemNotExit(t *testing.T) {
	t.Run("File System Not Exist", func(t *testing.T) {
		p := gomonkey.ApplyMethod(reflect.TypeOf(testClient), "GetFileSystemByName",
			func(_ *client.RestClient, _ context.Context, _ string) (map[string]interface{}, error) {
				return nil, nil
			}).ApplyMethodReturn(testClient, "QueryQuotaByFsId",
			&client.QueryQuotaResponse{
				Id: "522@2", SpaceHardQuota: 2147483648, SpaceSoftQuota: 18446744073709551615,
			}, nil).ApplyMethod(reflect.TypeOf(testClient), "UpdateQuota",
			func(_ *client.RestClient, _ context.Context, param map[string]interface{}) error {
				_, exitId := param["id"]
				_, exitHardQuota := param["space_hard_quota"]
				_, exitSoftQuota := param["space_soft_quota"]
				if exitId && (exitSoftQuota || exitHardQuota) {
					return nil
				}
				return errors.New("fail")
			})
		defer p.Reset()

		nas := NewNAS(testClient)
		err := nas.Expand(context.TODO(), "123", 3221225472)
		require.Error(t, err)
	})
}

func TestExpandWithQuotaIdNotExist(t *testing.T) {
	t.Run("Quota Id Not Exist", func(t *testing.T) {
		p := gomonkey.ApplyMethod(reflect.TypeOf(testClient), "GetFileSystemByName",
			func(_ *client.RestClient, _ context.Context, _ string) (map[string]interface{}, error) {
				return map[string]interface{}{
					"id": float64(522),
				}, nil
			}).ApplyMethodReturn(testClient, "QueryQuotaByFsId",
			&client.QueryQuotaResponse{
				SpaceHardQuota: 2147483648, SpaceSoftQuota: 18446744073709551615,
			}, nil).ApplyMethod(reflect.TypeOf(testClient), "UpdateQuota",
			func(_ *client.RestClient, _ context.Context, param map[string]interface{}) error {
				_, exitId := param["id"]
				_, exitHardQuota := param["space_hard_quota"]
				_, exitSoftQuota := param["space_soft_quota"]
				if exitId && (exitSoftQuota || exitHardQuota) {
					return nil
				}
				return errors.New("fail")
			})
		defer p.Reset()

		nas := NewNAS(testClient)
		err := nas.Expand(context.TODO(), "123", 3221225472)
		require.Error(t, err)
	})
}

func TestExpandWhenHardQuotaOrSoftQuotaNotExist(t *testing.T) {
	t.Run("space_hard_quota or space_soft_quota Not Exist", func(t *testing.T) {
		p := gomonkey.ApplyMethod(reflect.TypeOf(testClient), "GetFileSystemByName",
			func(_ *client.RestClient, _ context.Context, _ string) (map[string]interface{}, error) {
				return map[string]interface{}{
					"id": float64(522),
				}, nil
			}).ApplyMethodReturn(testClient, "QueryQuotaByFsId", &client.QueryQuotaResponse{Id: "522@2"}, nil).
			ApplyMethod(reflect.TypeOf(testClient), "UpdateQuota",
				func(_ *client.RestClient, _ context.Context, param map[string]interface{}) error {
					_, exitId := param["id"]
					_, exitHardQuota := param["space_hard_quota"]
					_, exitSoftQuota := param["space_soft_quota"]
					if exitId && (exitSoftQuota || exitHardQuota) {
						return nil
					}
					return errors.New("fail")
				})
		defer p.Reset()

		nas := NewNAS(testClient)
		err := nas.Expand(context.TODO(), "123", 3221225472)
		require.Error(t, err)
	})
}

func TestExpandWhenHardQuotaNotExist(t *testing.T) {
	t.Run("Hard Quota Not Exist", func(t *testing.T) {
		p := gomonkey.ApplyMethod(reflect.TypeOf(testClient), "GetFileSystemByName",
			func(_ *client.RestClient, _ context.Context, _ string) (map[string]interface{}, error) {
				return map[string]interface{}{
					"id": float64(522),
				}, nil
			}).ApplyMethodReturn(testClient, "QueryQuotaByFsId", &client.QueryQuotaResponse{
			Id:             "522@2",
			SpaceHardQuota: 18446744073709551615,
		}, nil).
			ApplyMethod(reflect.TypeOf(testClient), "UpdateQuota",
				func(_ *client.RestClient, _ context.Context, param map[string]interface{}) error {
					_, exitId := param["id"]
					_, exitHardQuota := param["space_hard_quota"]
					_, exitSoftQuota := param["space_soft_quota"]
					if exitId && (exitSoftQuota || exitHardQuota) {
						return nil
					}
					return errors.New("fail")
				})
		defer p.Reset()

		nas := NewNAS(testClient)
		err := nas.Expand(context.TODO(), "123", 3221225472)
		require.Error(t, err)
	})
}

func TestExpandWithSoftQuotaNotExist(t *testing.T) {
	t.Run("Soft Quota Not Exist", func(t *testing.T) {
		p := gomonkey.ApplyMethod(reflect.TypeOf(testClient), "GetFileSystemByName",
			func(_ *client.RestClient, _ context.Context, _ string) (map[string]interface{}, error) {
				return map[string]interface{}{
					"id": float64(522),
				}, nil
			}).ApplyMethodReturn(testClient, "QueryQuotaByFsId",
			&client.QueryQuotaResponse{
				Id:             "522@2",
				SpaceHardQuota: 18446744073709551615,
			}, nil).
			ApplyMethod(reflect.TypeOf(testClient), "UpdateQuota",
				func(_ *client.RestClient, _ context.Context, param map[string]interface{}) error {
					_, exitId := param["id"]
					_, exitHardQuota := param["space_hard_quota"]
					_, exitSoftQuota := param["space_soft_quota"]
					if exitId && (exitSoftQuota || exitHardQuota) {
						return nil
					}
					return errors.New("fail")
				})
		defer p.Reset()

		nas := NewNAS(testClient)
		err := nas.Expand(context.TODO(), "123", 3221225472)
		require.Error(t, err)
	})
}

func TestExpandWithUpdateQuotaFail(t *testing.T) {
	t.Run("Update Quota Fail", func(t *testing.T) {
		p := gomonkey.ApplyMethod(reflect.TypeOf(testClient), "GetFileSystemByName",
			func(_ *client.RestClient, _ context.Context, _ string) (map[string]interface{}, error) {
				return map[string]interface{}{
					"id": float64(522),
				}, nil
			}).ApplyMethodReturn(testClient, "QueryQuotaByFsId",
			&client.QueryQuotaResponse{
				Id:             "522@2",
				SpaceHardQuota: 2147483648,
				SpaceSoftQuota: 18446744073709551615,
			}, nil).ApplyMethod(reflect.TypeOf(testClient), "UpdateQuota",
			func(_ *client.RestClient, _ context.Context, _ map[string]interface{}) error {
				return errors.New("fail")
			})
		defer p.Reset()

		nas := NewNAS(testClient)
		err := nas.Expand(context.TODO(), "123", 3221225472)
		require.Error(t, err)
	})
}

func TestCreateConvergedQoS(t *testing.T) {
	t.Run("Empty", func(t *testing.T) {
		nas := NewNAS(testClient)
		param := map[string]interface{}{}
		taskResult := map[string]interface{}{}
		_, err := nas.createConvergedQoS(ctx, param, taskResult)
		require.NoError(t, err)
	})

	t.Run("No fsName", func(t *testing.T) {
		nas := NewNAS(testClient)
		param := map[string]interface{}{
			"qos": map[string]int{"maxIOPS": 999, "maxMBPS": 999},
		}
		taskResult := map[string]interface{}{}
		_, err := nas.createConvergedQoS(ctx, param, taskResult)
		require.Error(t, err)
	})
}

func TestPreProcessConvergedQoS(t *testing.T) {
	t.Run("Empty", func(t *testing.T) {
		nas := NewNAS(testClient)
		param := map[string]interface{}{}
		err := nas.preProcessConvergedQoS(ctx, param)
		require.NoError(t, err)
	})

	t.Run("not json", func(t *testing.T) {
		nas := NewNAS(testClient)
		param := map[string]interface{}{
			"qos": "not json",
		}
		err := nas.preProcessConvergedQoS(ctx, param)
		require.Error(t, err)
	})

	t.Run("normal", func(t *testing.T) {
		nas := NewNAS(testClient)
		param := map[string]interface{}{
			"qos": "{\"maxMBPS\":999,\"maxIOPS\":999}",
		}
		err := nas.preProcessConvergedQoS(ctx, param)
		require.NoError(t, err)
	})
}

func TestDeleteConvergedQoSByFsName(t *testing.T) {
	t.Run("GetQoSPolicyIdByFsName failed", func(t *testing.T) {
		m := gomonkey.ApplyMethod(reflect.TypeOf(&client.RestClient{}),
			"GetQoSPolicyIdByFsName",
			func(_ *client.RestClient, _ context.Context, _ string) (int, error) {
				return 0, errors.New("mock-error")
			},
		)
		defer m.Reset()

		nas := NewNAS(testClient)
		err := nas.deleteConvergedQoSByFsName(ctx, "mock-fs-name")
		require.Error(t, err)
	})

	t.Run("GetQoSPolicyIdByFsName empty", func(t *testing.T) {
		m := gomonkey.ApplyMethod(reflect.TypeOf(&client.RestClient{}),
			"GetQoSPolicyIdByFsName",
			func(_ *client.RestClient, _ context.Context, _ string) (int, error) { return types.NoQoSPolicyId, nil },
		)
		defer m.Reset()

		nas := NewNAS(testClient)
		err := nas.deleteConvergedQoSByFsName(ctx, "mock-fs-name")
		require.NoError(t, err)
	})
}

func TestNAS_setSize(t *testing.T) {
	// arrange
	ctx := context.Background()
	nas := NewNAS(testClient)
	testFsName := "test-fs-name"
	var validQuota uint64 = 1024 * 1024
	var otherQuotaValue uint64 = 1024 * 1024 * 1024
	tests := []struct {
		name     string
		quota    *client.QueryQuotaResponse
		wantSize uint64
	}{
		{
			name:     "only hard quota",
			quota:    &client.QueryQuotaResponse{SpaceHardQuota: validQuota, SpaceSoftQuota: quotaInvalidValue},
			wantSize: validQuota,
		},
		{
			name:     "only soft quota",
			quota:    &client.QueryQuotaResponse{SpaceHardQuota: quotaInvalidValue, SpaceSoftQuota: validQuota},
			wantSize: validQuota,
		},
		{
			name:     "hard quota and soft quota",
			quota:    &client.QueryQuotaResponse{SpaceHardQuota: validQuota, SpaceSoftQuota: otherQuotaValue},
			wantSize: validQuota,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// action
			got, err := nas.setSize(ctx, testFsName, tt.quota)

			// assert
			require.NoError(t, err)
			require.Equal(t, int64(tt.wantSize), got.GetSize())
		})
	}
}

func TestNAS_allowShareAccess_Success(t *testing.T) {
	// arrange
	nas := NewNAS(testClient)
	params := map[string]interface{}{
		"authclient": "client",
	}
	taskResult := map[string]interface{}{
		"shareID": "1",
	}

	// mock
	p := gomonkey.NewPatches()
	defer p.Reset()
	p.ApplyMethodReturn(testClient, "AllowNfsShareAccess", nil)

	// act
	got, err := nas.allowShareAccess(ctx, params, taskResult)

	// assert
	assert.Nil(t, got)
	assert.Nil(t, err)
}

func TestNAS_allowShareAccess_Error(t *testing.T) {
	// arrange
	nas := NewNAS(testClient)
	params := map[string]interface{}{
		"authclient": "client",
	}
	taskResult := map[string]interface{}{
		"shareID": "1",
	}
	wantErr := errors.New("mock error")

	// mock
	p := gomonkey.NewPatches()
	defer p.Reset()
	p.ApplyMethodReturn(testClient, "AllowNfsShareAccess", wantErr)

	// act
	got, err := nas.allowShareAccess(ctx, params, taskResult)

	// assert
	assert.Nil(t, got)
	assert.ErrorIs(t, err, wantErr)
}

func TestNAS_DeleteNfsShare(t *testing.T) {
	ctx := context.Background()
	nas := NewNAS(testClient)

	t.Run("Success", func(t *testing.T) {
		// arrange
		share := map[string]interface{}{
			"id":             "shareID",
			"file_system_id": "fsID",
		}

		// mock
		p := gomonkey.NewPatches()
		defer p.Reset()
		p.ApplyMethodReturn(testClient, "GetNfsShareByPath", share, nil)
		p.ApplyMethodReturn(testClient, "DeleteNfsShare", nil)

		// action
		fsIdInShare, err := nas.DeleteNfsShare(ctx, "sharePath")

		// assert
		assert.NoError(t, err)
		assert.Equal(t, "fsID", fsIdInShare)
	})

	t.Run("ShareNotFound", func(t *testing.T) {
		// mock
		p := gomonkey.NewPatches()
		defer p.Reset()
		p.ApplyMethodReturn(testClient, "GetNfsShareByPath", nil, nil)

		// action
		fsIdInShare, err := nas.DeleteNfsShare(ctx, "sharePath")

		// assert
		assert.NoError(t, err)
		assert.Equal(t, "", fsIdInShare)
	})

	t.Run("GetShareError", func(t *testing.T) {
		// mock
		p := gomonkey.NewPatches()
		defer p.Reset()
		p.ApplyMethodReturn(testClient, "GetNfsShareByPath", nil, errors.New("get error"))

		// action
		_, err := nas.DeleteNfsShare(ctx, "sharePath")

		// assert
		assert.ErrorContains(t, err, "get error")
	})

	t.Run("DeleteShareError", func(t *testing.T) {
		// arrange
		share := map[string]interface{}{
			"id":             "shareID",
			"file_system_id": "fsID",
		}

		// mock
		p := gomonkey.NewPatches()
		defer p.Reset()
		p.ApplyMethodReturn(testClient, "GetNfsShareByPath", share, nil)
		p.ApplyMethodReturn(testClient, "DeleteNfsShare", errors.New("delete error"))

		// action
		_, err := nas.DeleteNfsShare(ctx, "sharePath")

		// assert
		assert.ErrorContains(t, err, "delete error")
	})
}

func TestNAS_RevertShare(t *testing.T) {
	ctx := context.Background()
	nas := NewNAS(testClient)

	t.Run("ShareIDExists", func(t *testing.T) {
		// arrange
		taskResult := map[string]interface{}{"shareID": "test_share_id"}

		// mock
		p := gomonkey.NewPatches()
		defer p.Reset()
		p.ApplyMethodReturn(testClient, "DeleteNfsShare", nil)

		// action
		err := nas.revertShare(ctx, taskResult)

		// assert
		assert.NoError(t, err)
	})

	t.Run("ShareIDDoesNotExist", func(t *testing.T) {
		// arrange
		taskResult := map[string]interface{}{"shareID": 123}

		// action
		err := nas.revertShare(ctx, taskResult)

		// assert
		assert.NoError(t, err)
	})

	t.Run("DeleteShareFails", func(t *testing.T) {
		// arrange
		taskResult := map[string]interface{}{"shareID": "test_share_id"}

		// mock
		p := gomonkey.NewPatches()
		defer p.Reset()
		p.ApplyMethodReturn(testClient, "DeleteNfsShare", errors.New("delete error"))

		// action
		err := nas.revertShare(ctx, taskResult)

		// assert
		assert.ErrorContains(t, err, "delete error")
	})
}

func TestNAS_checkStoragePool(t *testing.T) {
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
			nas := NewNAS(cli)
			params := map[string]interface{}{"storagepool": "pool-name"}

			// act
			err := nas.checkStoragePool(ctx, params)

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

func TestNAS_checkStoragePoolErrors(t *testing.T) {
	t.Run("GetPoolByNameError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetPoolByName(ctx, "pool").Return(nil, errors.New("mock get pool error"))
		nas := NewNAS(cli)
		params := map[string]interface{}{"storagepool": "pool"}

		// act
		err := nas.checkStoragePool(ctx, params)

		// assert
		require.ErrorContains(t, err, "GetPoolByName failed.")
	})

	t.Run("PoolNotExist", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetPoolByName(ctx, "pool").Return(nil, nil)
		nas := NewNAS(cli)
		params := map[string]interface{}{"storagepool": "pool"}

		// act
		err := nas.checkStoragePool(ctx, params)

		// assert
		require.ErrorContains(t, err, "Storage pool pool doesn't exist")
	})
}

func TestNAS_preProcessName_NameNotString(t *testing.T) {
	// arrange
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	nas := NewNAS(cli)

	// act
	err := nas.preProcessName(context.Background(), map[string]interface{}{"name": 123})

	// assert
	require.ErrorContains(t, err, "preCreate failed, param does not contain name")
}

func TestNAS_preProcessQuota(t *testing.T) {
	t.Run("GracePeriodNotInt", func(t *testing.T) {
		// arrange
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		nas := NewNAS(cli)
		params := map[string]interface{}{
			"storagequota": "{\"gracePeriod\":\"abc\",\"spaceQuota\":\"hard\"}",
		}

		// act
		err := nas.preProcessQuota(context.Background(), params)

		// assert
		require.ErrorContains(t, err, "trans abc to int type error")
	})

	t.Run("InvalidStorageQuotaJson", func(t *testing.T) {
		// arrange
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		nas := NewNAS(cli)
		params := map[string]interface{}{
			"storagequota": "not-json",
		}

		// act
		err := nas.preProcessQuota(context.Background(), params)

		// assert
		require.ErrorContains(t, err, "extract storageQuota not-json failed")
	})

	t.Run("ValidQuota", func(t *testing.T) {
		// arrange
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		nas := NewNAS(cli)
		params := map[string]interface{}{
			"storagequota": "{\"spaceQuota\":\"hard\"}",
		}

		// act
		err := nas.preProcessQuota(context.Background(), params)

		// assert
		require.NoError(t, err)
		require.Equal(t, "hard", params["spaceQuota"])
	})
}

func TestNAS_preProcessSquash(t *testing.T) {
	tests := []struct {
		name        string
		allsquash   interface{}
		rootsquash  interface{}
		wantErr     bool
		errContains string
	}{
		{
			name:        "invalid allsquash",
			allsquash:   "bad-value",
			wantErr:     true,
			errContains: "parameter allSquash [bad-value] in sc must be",
		},
		{
			name:        "invalid rootsquash",
			allsquash:   "all_squash",
			rootsquash:  "bad-value",
			wantErr:     true,
			errContains: "parameter rootSquash [bad-value] in sc must be",
		},
		{
			name:       "valid squash",
			allsquash:  "all_squash",
			rootsquash: "root_squash",
			wantErr:    false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			mockCtrl := gomock.NewController(t)
			cli := mock_client.NewMockIRestClient(mockCtrl)
			nas := NewNAS(cli)
			params := map[string]interface{}{}
			if tt.allsquash != nil {
				params["allsquash"] = tt.allsquash
			}
			if tt.rootsquash != nil {
				params["rootsquash"] = tt.rootsquash
			}

			// act
			err := nas.preProcessSquash(context.Background(), params)

			// assert
			if tt.wantErr {
				require.ErrorContains(t, err, tt.errContains)
				return
			}
			require.NoError(t, err)
			require.Equal(t, allSquash, params["allsquash"])
			require.Equal(t, rootSquash, params["rootsquash"])
		})
	}
}

func TestNAS_preProcessSnapDir_InvalidValue(t *testing.T) {
	// arrange
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	nas := NewNAS(cli)
	params := map[string]interface{}{"snapshotdirectoryvisibility": "bad-value"}

	// act
	err := nas.preProcessSnapDir(context.Background(), params)

	// assert
	require.ErrorContains(t, err, "must be visible or invisible")
}

func TestNAS_preProcessConvergedQoS_Invalid(t *testing.T) {
	t.Run("InvalidKey", func(t *testing.T) {
		// arrange
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		nas := NewNAS(cli)

		// act
		err := nas.preProcessConvergedQoS(context.Background(),
			map[string]interface{}{"qos": "{\"unknownKey\":100}"})

		// assert
		require.ErrorContains(t, err, "QoS key: [unknownKey] is invalid")
	})

	t.Run("InvalidValue", func(t *testing.T) {
		// arrange
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		nas := NewNAS(cli)

		// act
		err := nas.preProcessConvergedQoS(context.Background(),
			map[string]interface{}{"qos": "{\"maxIOPS\":0}"})

		// assert
		require.ErrorContains(t, err, "QoS value: [0] is invalid")
	})
}

func TestNAS_prepareVolObj_NameNotString(t *testing.T) {
	// arrange
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	nas := NewNAS(cli)

	// act
	_, err := nas.prepareVolObj(context.Background(), map[string]interface{}{"name": 123})

	// assert
	require.ErrorContains(t, err, "expecting string for volume name")
}

func TestNAS_createFS(t *testing.T) {
	t.Run("FsNameNotString", func(t *testing.T) {
		// arrange
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		nas := NewNAS(cli)

		// act
		_, err := nas.createFS(context.Background(), map[string]interface{}{"name": 123}, nil)

		// assert
		require.ErrorContains(t, err, "does not contain name field")
	})

	t.Run("GetFileSystemByNameError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetFileSystemByName(ctx, "fs").Return(nil, errors.New("mock get fs error"))
		nas := NewNAS(cli)

		// act
		_, err := nas.createFS(ctx, map[string]interface{}{"name": "fs"}, nil)

		// assert
		require.ErrorContains(t, err, "get filesystem fs error")
	})

	t.Run("CreateFileSystemError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetFileSystemByName(ctx, "fs").Return(nil, nil)
		cli.EXPECT().CreateFileSystem(ctx, gomock.Any()).Return(nil, errors.New("mock create fs error"))
		nas := NewNAS(cli)

		// act
		_, err := nas.createFS(ctx, map[string]interface{}{"name": "fs"}, nil)

		// assert
		require.ErrorContains(t, err, "create filesystem fs error")
	})

	t.Run("Success", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetFileSystemByName(ctx, "fs").Return(nil, nil)
		cli.EXPECT().CreateFileSystem(ctx, gomock.Any()).
			Return(map[string]interface{}{"id": float64(3)}, nil)
		cli.EXPECT().GetFileSystemByName(ctx, "fs").
			Return(map[string]interface{}{"id": float64(3), "running_status": float64(0)}, nil)
		nas := NewNAS(cli)

		// act
		res, err := nas.createFS(ctx, map[string]interface{}{"name": "fs"}, nil)

		// assert
		require.NoError(t, err)
		require.Equal(t, "3", res["fsID"])
	})
}

func TestNAS_waitFilesystemCreated_GetFsError(t *testing.T) {
	// arrange
	ctx := context.Background()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	cli.EXPECT().GetFileSystemByName(ctx, "fs").Return(nil, errors.New("mock get fs error"))
	nas := NewNAS(cli)

	// act
	err := nas.waitFilesystemCreated(ctx, "fs")

	// assert
	require.ErrorContains(t, err, "mock get fs error")
}

func TestNAS_deleteFS_Error(t *testing.T) {
	// arrange
	ctx := context.Background()
	mockCtrl := gomock.NewController(t)
	cli := mock_client.NewMockIRestClient(mockCtrl)
	cli.EXPECT().DeleteFileSystem(ctx, "fs-1").Return(errors.New("mock delete fs error"))
	nas := NewNAS(cli)

	// act
	err := nas.deleteFS(ctx, "fs-1")

	// assert
	require.ErrorContains(t, err, "delete filesystem fs-1 error")
}

func TestNAS_createQuota(t *testing.T) {
	t.Run("FsIdNotString", func(t *testing.T) {
		// arrange
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		nas := NewNAS(cli)

		// act
		_, err := nas.createQuota(context.Background(),
			map[string]interface{}{"capacity": int64(100)}, map[string]interface{}{})

		// assert
		require.ErrorContains(t, err, "does not contain fsID field")
	})

	t.Run("GetQuotaError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetQuotaByFileSystemById(ctx, "fs-1").
			Return(nil, errors.New("mock get quota error"))
		nas := NewNAS(cli)

		// act
		_, err := nas.createQuota(ctx,
			map[string]interface{}{"capacity": int64(100)}, map[string]interface{}{"fsID": "fs-1"})

		// assert
		require.ErrorContains(t, err, "get filesystem fs-1 quota error")
	})

	t.Run("CapacityNotInt64", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetQuotaByFileSystemById(ctx, "fs-1").Return(nil, nil)
		nas := NewNAS(cli)

		// act
		_, err := nas.createQuota(ctx,
			map[string]interface{}{"capacity": "not-int"}, map[string]interface{}{"fsID": "fs-1"})

		// assert
		require.ErrorContains(t, err, "does not contain capacity")
	})

	t.Run("CreateQuotaError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetQuotaByFileSystemById(ctx, "fs-1").Return(nil, nil)
		cli.EXPECT().CreateQuota(ctx, gomock.Any()).Return(errors.New("mock create quota error"))
		nas := NewNAS(cli)

		// act
		_, err := nas.createQuota(ctx,
			map[string]interface{}{"capacity": int64(100)}, map[string]interface{}{"fsID": "fs-1"})

		// assert
		require.ErrorContains(t, err, "create filesystem quota")
		require.ErrorContains(t, err, "mock create quota error")
	})

	t.Run("Success", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetQuotaByFileSystemById(ctx, "fs-1").Return(nil, nil)
		cli.EXPECT().CreateQuota(ctx, gomock.Any()).Return(nil)
		nas := NewNAS(cli)

		// act
		_, err := nas.createQuota(ctx,
			map[string]interface{}{"capacity": int64(100)}, map[string]interface{}{"fsID": "fs-1"})

		// assert
		require.NoError(t, err)
	})
}

func TestNAS_deleteConvergedQoSByFsNameChain(t *testing.T) {
	t.Run("DisassociateError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetQoSPolicyIdByFsName(ctx, "fs").Return(5, nil)
		cli.EXPECT().DisassociateConvergedQoSWithVolume(ctx, "fs").
			Return(errors.New("mock disassociate error"))
		nas := NewNAS(cli)

		// act
		err := nas.deleteConvergedQoSByFsName(ctx, "fs")

		// assert
		require.ErrorContains(t, err, "DisassociateConvergedQoSWithVolume failed")
	})

	t.Run("GetAssociationCountError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetQoSPolicyIdByFsName(ctx, "fs").Return(5, nil)
		cli.EXPECT().DisassociateConvergedQoSWithVolume(ctx, "fs").Return(nil)
		cli.EXPECT().GetQoSPolicyAssociationCount(ctx, 5).Return(0, errors.New("mock count error"))
		nas := NewNAS(cli)

		// act
		err := nas.deleteConvergedQoSByFsName(ctx, "fs")

		// assert
		require.ErrorContains(t, err, "GetQoSPolicyAssociationCount failed")
	})

	t.Run("AssociationCountNotZero", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetQoSPolicyIdByFsName(ctx, "fs").Return(5, nil)
		cli.EXPECT().DisassociateConvergedQoSWithVolume(ctx, "fs").Return(nil)
		cli.EXPECT().GetQoSPolicyAssociationCount(ctx, 5).Return(3, nil)
		nas := NewNAS(cli)

		// act
		err := nas.deleteConvergedQoSByFsName(ctx, "fs")

		// assert
		require.NoError(t, err)
	})

	t.Run("GetConvergedQoSNameError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetQoSPolicyIdByFsName(ctx, "fs").Return(5, nil)
		cli.EXPECT().DisassociateConvergedQoSWithVolume(ctx, "fs").Return(nil)
		cli.EXPECT().GetQoSPolicyAssociationCount(ctx, 5).Return(0, nil)
		cli.EXPECT().GetConvergedQoSNameByID(ctx, 5).Return("", errors.New("mock get name error"))
		nas := NewNAS(cli)

		// act
		err := nas.deleteConvergedQoSByFsName(ctx, "fs")

		// assert
		require.ErrorContains(t, err, "GetConvergedQoSNameByID failed")
	})

	t.Run("DeleteConvergedQoSError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetQoSPolicyIdByFsName(ctx, "fs").Return(5, nil)
		cli.EXPECT().DisassociateConvergedQoSWithVolume(ctx, "fs").Return(nil)
		cli.EXPECT().GetQoSPolicyAssociationCount(ctx, 5).Return(0, nil)
		cli.EXPECT().GetConvergedQoSNameByID(ctx, 5).Return("mock-qos", nil)
		cli.EXPECT().DeleteConvergedQoS(ctx, "mock-qos").Return(errors.New("mock delete qos error"))
		nas := NewNAS(cli)

		// act
		err := nas.deleteConvergedQoSByFsName(ctx, "fs")

		// assert
		require.ErrorContains(t, err, "DeleteConvergedQoS failed")
	})

	t.Run("Success", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetQoSPolicyIdByFsName(ctx, "fs").Return(5, nil)
		cli.EXPECT().DisassociateConvergedQoSWithVolume(ctx, "fs").Return(nil)
		cli.EXPECT().GetQoSPolicyAssociationCount(ctx, 5).Return(0, nil)
		cli.EXPECT().GetConvergedQoSNameByID(ctx, 5).Return("mock-qos", nil)
		cli.EXPECT().DeleteConvergedQoS(ctx, "mock-qos").Return(nil)
		nas := NewNAS(cli)

		// act
		err := nas.deleteConvergedQoSByFsName(ctx, "fs")

		// assert
		require.NoError(t, err)
	})
}

func TestNAS_deleteQuota(t *testing.T) {
	t.Run("GetQuotaError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetQuotaByFileSystemById(ctx, "fs-1").
			Return(nil, errors.New("mock get quota error"))
		nas := NewNAS(cli)

		// act
		err := nas.deleteQuota(ctx, "fs-1")

		// assert
		require.ErrorContains(t, err, "get filesystem fs-1 quota error")
	})

	t.Run("QuotaIdNotString", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetQuotaByFileSystemById(ctx, "fs-1").
			Return(map[string]interface{}{"id": 123}, nil)
		nas := NewNAS(cli)

		// act
		err := nas.deleteQuota(ctx, "fs-1")

		// assert
		require.ErrorContains(t, err, "does not contain id field")
	})

	t.Run("DeleteQuotaError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetQuotaByFileSystemById(ctx, "fs-1").
			Return(map[string]interface{}{"id": "quota-1"}, nil)
		cli.EXPECT().DeleteQuota(ctx, "quota-1").Return(errors.New("mock delete quota error"))
		nas := NewNAS(cli)

		// act
		err := nas.deleteQuota(ctx, "fs-1")

		// assert
		require.ErrorContains(t, err, "delete filesystem quota quota-1 error")
	})

	t.Run("Success", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetQuotaByFileSystemById(ctx, "fs-1").Return(nil, nil)
		nas := NewNAS(cli)

		// act
		err := nas.deleteQuota(ctx, "fs-1")

		// assert
		require.NoError(t, err)
	})
}

func TestNAS_createShare(t *testing.T) {
	t.Run("FsNameNotString", func(t *testing.T) {
		// arrange
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		nas := NewNAS(cli)

		// act
		_, err := nas.createShare(context.Background(), map[string]interface{}{"name": 123}, nil)

		// assert
		require.ErrorContains(t, err, "does not contain name field")
	})

	t.Run("GetNfsShareByPathError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetNfsShareByPath(ctx, gomock.Any()).
			Return(nil, errors.New("mock get share error"))
		nas := NewNAS(cli)

		// act
		_, err := nas.createShare(ctx, map[string]interface{}{"name": "fs"}, nil)

		// assert
		require.ErrorContains(t, err, "get nfs share by path")
		require.ErrorContains(t, err, "mock get share error")
	})

	t.Run("CreateNfsShareError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetNfsShareByPath(ctx, gomock.Any()).Return(nil, nil)
		cli.EXPECT().CreateNfsShare(ctx, gomock.Any()).Return(nil, errors.New("mock create share error"))
		nas := NewNAS(cli)

		// act
		_, err := nas.createShare(ctx, map[string]interface{}{"name": "fs"},
			map[string]interface{}{"fsID": "fs-1"})

		// assert
		require.ErrorContains(t, err, "create nfs share")
		require.ErrorContains(t, err, "mock create share error")
	})

	t.Run("CreateShareSuccess", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetNfsShareByPath(ctx, gomock.Any()).Return(nil, nil)
		cli.EXPECT().CreateNfsShare(ctx, gomock.Any()).
			Return(map[string]interface{}{"id": "share-1"}, nil)
		nas := NewNAS(cli)

		// act
		res, err := nas.createShare(ctx, map[string]interface{}{"name": "fs"},
			map[string]interface{}{"fsID": "fs-1"})

		// assert
		require.NoError(t, err)
		require.Equal(t, "share-1", res["shareID"])
	})
}

func TestNAS_DeleteNfsShareConvertErrors(t *testing.T) {
	t.Run("ShareIdNotString", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetNfsShareByPath(ctx, gomock.Any()).
			Return(map[string]interface{}{"id": 123}, nil)
		nas := NewNAS(cli)

		// act
		_, err := nas.DeleteNfsShare(ctx, "fs")

		// assert
		require.ErrorContains(t, err, "convert id: [123] to string failed.")
	})

	t.Run("FileSystemIdNotString", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetNfsShareByPath(ctx, gomock.Any()).
			Return(map[string]interface{}{"id": "share-1", "file_system_id": 123}, nil)
		cli.EXPECT().DeleteNfsShare(ctx, "share-1").Return(nil)
		nas := NewNAS(cli)

		// act
		_, err := nas.DeleteNfsShare(ctx, "fs")

		// assert
		require.ErrorContains(t, err, "to string failed, val: 123")
	})
}

func TestNAS_DeleteErrors(t *testing.T) {
	t.Run("GetFileSystemByNameError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetFileSystemByName(ctx, "fs").Return(nil, errors.New("mock get fs error"))
		nas := NewNAS(cli)

		// act
		err := nas.Delete(ctx, "fs")

		// assert
		require.ErrorContains(t, err, "get filesystem fs error")
	})

	t.Run("DeleteNfsShareError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetFileSystemByName(ctx, "fs").
			Return(map[string]interface{}{"id": float64(1)}, nil)
		cli.EXPECT().GetNfsShareByPath(ctx, gomock.Any()).
			Return(nil, errors.New("mock get share error"))
		nas := NewNAS(cli)

		// act
		err := nas.Delete(ctx, "fs")

		// assert
		require.ErrorContains(t, err, "DeleteNfsShare failed, err:")
	})

	t.Run("DeleteQuotaError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetFileSystemByName(ctx, "fs").
			Return(map[string]interface{}{"id": float64(1)}, nil)
		cli.EXPECT().GetNfsShareByPath(ctx, gomock.Any()).Return(nil, nil)
		cli.EXPECT().GetQuotaByFileSystemById(ctx, "1").
			Return(nil, errors.New("mock get quota error"))
		nas := NewNAS(cli)

		// act
		err := nas.Delete(ctx, "fs")

		// assert
		require.ErrorContains(t, err, "Delete filesystem 1 quota error")
	})

	t.Run("DeleteConvergedQoSError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetFileSystemByName(ctx, "fs").
			Return(map[string]interface{}{"id": float64(1)}, nil)
		cli.EXPECT().GetNfsShareByPath(ctx, gomock.Any()).Return(nil, nil)
		cli.EXPECT().GetQuotaByFileSystemById(ctx, "1").Return(nil, nil)
		cli.EXPECT().GetQoSPolicyIdByFsName(ctx, "fs").Return(5, nil)
		cli.EXPECT().DisassociateConvergedQoSWithVolume(ctx, "fs").
			Return(errors.New("mock disassociate error"))
		nas := NewNAS(cli)

		// act
		err := nas.Delete(ctx, "fs")

		// assert
		require.ErrorContains(t, err, "Delete filesystem 1 qos error")
	})

	t.Run("DeleteFSError", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetFileSystemByName(ctx, "fs").
			Return(map[string]interface{}{"id": float64(1)}, nil)
		cli.EXPECT().GetNfsShareByPath(ctx, gomock.Any()).Return(nil, nil)
		cli.EXPECT().GetQuotaByFileSystemById(ctx, "1").Return(nil, nil)
		cli.EXPECT().GetQoSPolicyIdByFsName(ctx, "fs").Return(types.NoQoSPolicyId, nil)
		cli.EXPECT().DeleteFileSystem(ctx, "1").Return(errors.New("mock delete fs error"))
		nas := NewNAS(cli)

		// act
		err := nas.Delete(ctx, "fs")

		// assert
		require.ErrorContains(t, err, "Delete filesystem 1 error")
	})

	t.Run("Success", func(t *testing.T) {
		// arrange
		ctx := context.Background()
		mockCtrl := gomock.NewController(t)
		cli := mock_client.NewMockIRestClient(mockCtrl)
		cli.EXPECT().GetFileSystemByName(ctx, "fs").
			Return(map[string]interface{}{"id": float64(1)}, nil)
		cli.EXPECT().GetNfsShareByPath(ctx, gomock.Any()).Return(nil, nil)
		cli.EXPECT().GetQuotaByFileSystemById(ctx, "1").Return(nil, nil)
		cli.EXPECT().GetQoSPolicyIdByFsName(ctx, "fs").Return(types.NoQoSPolicyId, nil)
		cli.EXPECT().DeleteFileSystem(ctx, "1").Return(nil)
		nas := NewNAS(cli)

		// act
		err := nas.Delete(ctx, "fs")

		// assert
		require.NoError(t, err)
	})
}
