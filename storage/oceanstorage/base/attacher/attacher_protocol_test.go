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

package attacher

import (
	"context"
	"testing"

	"github.com/agiledragon/gomonkey/v2"
	"github.com/stretchr/testify/assert"

	"github.com/Huawei/eSDK_K8S_Plugin/v4/pkg/constants"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/storage/oceanstorage/oceanstor/client"
)

// TestGetMappingProperties_FCNVMeIncludesProtocol verifies the FC-NVMe protocol
// branch injects protocol field. The roce-nvme and FC branches are covered by
// MST cases Test_MST_ControllerPublishVolume_OceanstorSan_NVMeMetro_Success and
// Test_MST_ControllerPublishVolume_OceanstorSan_FCMetro_Success respectively.
func TestGetMappingProperties_FCNVMeIncludesProtocol(t *testing.T) {
	// arrange
	mgr := &AttachmentManager{
		Cli:      &client.OceanstorClient{},
		Protocol: constants.ProtocolFCNVMe,
	}
	params := map[string]interface{}{"HostName": "node1"}
	initiator := "20:00:00:00:00:00:00:01"
	tgtWWN := "20:00:00:00:00:00:00:02"

	p := gomonkey.NewPatches()
	defer p.Reset()
	p.ApplyFuncReturn(GetMultipleInitiators, []string{initiator}, nil)
	p.ApplyMethodReturn(&client.OceanstorClient{}, "GetFCTargetWWNs", []string{tgtWWN}, nil)

	// act
	result, err := mgr.GetMappingProperties(context.Background(), "wwn", "1", params)

	// assert
	assert.NoError(t, err)
	assert.Equal(t, constants.ProtocolFCNVMe, result["protocol"])
}

// TestGetMappingProperties_TCPNVMeIncludesProtocol verifies the TCP-NVMe protocol
// branch injects protocol field.
func TestGetMappingProperties_TCPNVMeIncludesProtocol(t *testing.T) {
	// arrange
	mgr := &AttachmentManager{Protocol: constants.ProtocolTCPNVMe}
	params := map[string]interface{}{}

	p := gomonkey.NewPatches()
	defer p.Reset()
	p.ApplyMethodReturn(&AttachmentManager{}, "GetTargetNVMePortals", []string{"10.0.0.2:4420"}, nil)

	// act
	result, err := mgr.GetMappingProperties(context.Background(), "wwn", "1", params)

	// assert
	assert.NoError(t, err)
	assert.Equal(t, constants.ProtocolTCPNVMe, result["protocol"])
}
