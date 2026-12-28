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

// Package identity includes the integration tests of Identity service interfaces
package identity

import (
	"context"
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"github.com/stretchr/testify/assert"

	"github.com/Huawei/eSDK_K8S_Plugin/v4/pkg/constants"
)

func Test_MST_Identity_GetPluginInfo(t *testing.T) {
	// action
	resp, gotErr := csiServer.GetPluginInfo(context.Background(), &csi.GetPluginInfoRequest{})

	// assert
	assert.NoError(t, gotErr)
	assert.Equal(t, constants.DefaultDriverName, resp.GetName())
	assert.Equal(t, constants.ProviderVersion, resp.GetVendorVersion())
}

func Test_MST_Identity_GetPluginCapabilities(t *testing.T) {
	// action
	resp, gotErr := csiServer.GetPluginCapabilities(
		context.Background(), &csi.GetPluginCapabilitiesRequest{})

	// assert
	assert.NoError(t, gotErr)
	assert.Len(t, resp.GetCapabilities(), 2)

	services := make(map[csi.PluginCapability_Service_Type]bool)
	for _, capability := range resp.GetCapabilities() {
		services[capability.GetService().GetType()] = true
	}
	assert.True(t, services[csi.PluginCapability_Service_CONTROLLER_SERVICE])
	assert.True(t, services[csi.PluginCapability_Service_VOLUME_ACCESSIBILITY_CONSTRAINTS])
}

func Test_MST_Identity_Probe(t *testing.T) {
	// action
	resp, gotErr := csiServer.Probe(context.Background(), &csi.ProbeRequest{})

	// assert
	assert.NoError(t, gotErr)
	assert.NotNil(t, resp)
	assert.Nil(t, resp.GetReady())
}
