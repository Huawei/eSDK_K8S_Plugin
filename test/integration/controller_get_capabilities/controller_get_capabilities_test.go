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

// Package controller_get_capabilities includes the integration tests of
// ControllerGetCapabilities interface
package controller_get_capabilities

import (
	"context"
	"testing"

	"github.com/agiledragon/gomonkey/v2"
	"github.com/container-storage-interface/spec/lib/go/csi"
	"github.com/stretchr/testify/assert"

	"github.com/Huawei/eSDK_K8S_Plugin/v4/csi/app"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/csi/app/config"
)

func Test_MST_ControllerGetCapabilities_HealthMonitorDisabled(t *testing.T) {
	// action
	resp, gotErr := csiServer.ControllerGetCapabilities(
		context.Background(), &csi.ControllerGetCapabilitiesRequest{})

	// assert
	assert.NoError(t, gotErr)
	// 5 base capabilities only, GET_VOLUME and VOLUME_CONDITION depend on HealthMonitorEnabled
	assert.Len(t, resp.GetCapabilities(), 5)

	rpcTypes := make(map[csi.ControllerServiceCapability_RPC_Type]bool)
	for _, capability := range resp.GetCapabilities() {
		rpcTypes[capability.GetRpc().GetType()] = true
	}
	assert.True(t, rpcTypes[csi.ControllerServiceCapability_RPC_CREATE_DELETE_VOLUME])
	assert.True(t, rpcTypes[csi.ControllerServiceCapability_RPC_PUBLISH_UNPUBLISH_VOLUME])
	assert.True(t, rpcTypes[csi.ControllerServiceCapability_RPC_EXPAND_VOLUME])
	assert.True(t, rpcTypes[csi.ControllerServiceCapability_RPC_CREATE_DELETE_SNAPSHOT])
	assert.True(t, rpcTypes[csi.ControllerServiceCapability_RPC_CLONE_VOLUME])
	assert.False(t, rpcTypes[csi.ControllerServiceCapability_RPC_GET_VOLUME])
	assert.False(t, rpcTypes[csi.ControllerServiceCapability_RPC_VOLUME_CONDITION])
}

func Test_MST_ControllerGetCapabilities_HealthMonitorEnabled(t *testing.T) {
	// arrange
	cfg := config.MockCompletedConfig()
	cfg.HealthMonitorEnabled = true
	p := gomonkey.NewPatches().ApplyFuncReturn(app.GetGlobalConfig, cfg)
	defer p.Reset()

	// action
	resp, gotErr := csiServer.ControllerGetCapabilities(
		context.Background(), &csi.ControllerGetCapabilitiesRequest{})

	// assert
	assert.NoError(t, gotErr)
	// 5 base capabilities + GET_VOLUME + VOLUME_CONDITION
	assert.Len(t, resp.GetCapabilities(), 7)

	rpcTypes := make(map[csi.ControllerServiceCapability_RPC_Type]bool)
	for _, capability := range resp.GetCapabilities() {
		rpcTypes[capability.GetRpc().GetType()] = true
	}
	assert.True(t, rpcTypes[csi.ControllerServiceCapability_RPC_GET_VOLUME])
	assert.True(t, rpcTypes[csi.ControllerServiceCapability_RPC_VOLUME_CONDITION])
}
