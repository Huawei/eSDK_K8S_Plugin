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

// Package controller_publish_volume includes the integration tests of ControllerPublishVolume interface
package controller_publish_volume

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"unsafe"

	"github.com/agiledragon/gomonkey/v2"
	"github.com/container-storage-interface/spec/lib/go/csi"
	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"

	"github.com/Huawei/eSDK_K8S_Plugin/v4/csi/backend/cache"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/csi/backend/model"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/csi/backend/plugin"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/pkg/constants"
	baseAttacher "github.com/Huawei/eSDK_K8S_Plugin/v4/storage/oceanstorage/base/attacher"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/storage/oceanstorage/oceanstor/client"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/test/mocks/mock_client"
)

// setPrivateField sets a non-exported field on a struct pointer using unsafe.
func setPrivateField(obj interface{}, fieldName string, value interface{}) {
	v := reflect.ValueOf(obj).Elem()
	f := v.FieldByName(fieldName)
	ptrToField := unsafe.Pointer(f.UnsafeAddr())
	reflect.NewAt(f.Type(), ptrToField).Elem().Set(reflect.ValueOf(value))
}

// Test_MST_ControllerPublishVolume_OceanstorSan_NVMeMetro_Success verifies the
// end-to-end HyperMetro NVMe (RoCE-NVMe) ControllerPublishVolume flow:
//   - Both local and remote attacher return mapping info with protocol field injected
//   - MetroAttacher merges tgtPortals from both sites
//   - ensureSubsystemSN converges both sites' host subSystemSn to localSN
//   - PublishContext contains merged tgtPortals and protocol=roce-nvme
func Test_MST_ControllerPublishVolume_OceanstorSan_NVMeMetro_Success(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeOceanstorSanNVMeMetroData()
	mockCtrl := gomock.NewController(t)
	defer mockCtrl.Finish()

	localCli := mock_client.NewMockOceanstorClientInterface(mockCtrl)
	remoteCli := mock_client.NewMockOceanstorClientInterface(mockCtrl)

	localBackend, _ := data.backendPair(localCli, remoteCli)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, localBackend)
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// Patch package-level functions used by the NVMe attacher chain
	// GetTargetNVMePortals is called once per site (remote first, then local).
	// Use a call counter to return site-specific portals.
	portalCallCount := 0
	patches := gomonkey.NewPatches()
	defer patches.Reset()
	patches.ApplyFuncReturn(baseAttacher.GetSingleInitiator, "nqn.test-initiator", nil)
	patches.ApplyMethodFunc(&baseAttacher.AttachmentManager{}, "GetTargetNVMePortals",
		func(_ context.Context) ([]string, error) {
			portalCallCount++
			if portalCallCount == 1 {
				return []string{data.RemotePortal}, nil // remote called first
			}
			return []string{data.LocalPortal}, nil // local called second
		})

	// mock — AttachVolume / getLunInfo layer (local plugin uses p.cli for MakeLunName)
	localCli.EXPECT().MakeLunName(data.VolumeName).Return(data.VolumeName)
	localCli.EXPECT().GetLunByName(ctx, data.VolumeName).Return(data.Lun(), nil)

	// mock — metroHandler: GetHyperMetroPair on local
	localCli.EXPECT().GetHyperMetroPairByLocalObjID(ctx, data.LunID).Return(data.MetroPair, nil)

	// mock — remote ControllerAttach (called first by MetroAttacher)
	mockNVMeAttacherChain(t, remoteCli, ctx, data, data.RemotePortal, data.RemoteHostID, data.RemoteLunID, "REMOTE_SN", false)
	// mock — local ControllerAttach (called second)
	mockNVMeAttacherChain(t, localCli, ctx, data, data.LocalPortal, data.LocalHostID, data.LocalLunID, "", false)

	// mock — ensureSubsystemSN: local GetDeviceSN for localSN
	localCli.EXPECT().GetDeviceSN().Return(data.LocalSN)

	// mock — ensureSubsystemSN pre-check: GetHostSubsystemSN on both sites.
	// GetHostByName already mocked with AnyTimes in attacher chains above.
	// Remote host has subSystemSn="REMOTE_SN", local host has empty subSystemSn
	// → pre-check detects inconsistency → converge to localSN via EnsureSubsystemSN.

	// mock — ensureSubsystemSN converge: UpdateHost on both sites
	remoteCli.EXPECT().UpdateHost(ctx, data.RemoteHostID,
		map[string]any{"subSystemSn": data.LocalSN}).Return(nil)
	localCli.EXPECT().UpdateHost(ctx, data.LocalHostID,
		map[string]any{"subSystemSn": data.LocalSN}).Return(nil)

	// mock — BackendCacheProvider.Delete triggers Plugin.Logout on local backend.
	// Logout is a void method; do not chain .Return().
	localCli.EXPECT().Logout(gomock.Any()).AnyTimes()
	remoteCli.EXPECT().Logout(gomock.Any()).AnyTimes()

	// action
	resp, err := csiServer.ControllerPublishVolume(ctx, data.request())

	// assert
	assert.NoError(t, err)
	assert.NotNil(t, resp)

	var publishInfo map[string]interface{}
	err = json.Unmarshal([]byte(resp.PublishContext["publishInfo"]), &publishInfo)
	assert.NoError(t, err)

	// MR#1435 core assertions:
	// 1. protocol field is injected into mapping info
	assert.Equal(t, constants.ProtocolRoceNVMe, publishInfo["protocol"])

	// 2. tgtPortals are merged from both local and remote sites
	portals, ok := publishInfo["tgtPortals"].([]interface{})
	assert.True(t, ok, "tgtPortals should be a slice")
	assert.Equal(t, 2, len(portals), "tgtPortals should contain both local and remote portals")
}

// Test_MST_ControllerPublishVolume_OceanstorSan_FCMetro_Success verifies that FC
// HyperMetro ControllerPublishVolume merges tgtWWNs and does NOT invoke
// ensureSubsystemSN (non-NVMe protocol).
func Test_MST_ControllerPublishVolume_OceanstorSan_FCMetro_Success(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeOceanstorSanFCMetroData()
	mockCtrl := gomock.NewController(t)
	defer mockCtrl.Finish()

	localCli := mock_client.NewMockOceanstorClientInterface(mockCtrl)
	remoteCli := mock_client.NewMockOceanstorClientInterface(mockCtrl)

	localBackend, _ := data.backendPair(localCli, remoteCli)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, localBackend)
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// Patch GetMultipleInitiators for FC initiator lookup (package-level function)
	patches := gomonkey.NewPatches()
	defer patches.Reset()
	patches.ApplyFuncReturn(baseAttacher.GetMultipleInitiators, []string{"20:00:00:00:00:00:00:01"}, nil)

	// mock — AttachVolume / getLunInfo layer
	localCli.EXPECT().MakeLunName(data.VolumeName).Return(data.VolumeName)
	localCli.EXPECT().GetLunByName(ctx, data.VolumeName).Return(data.Lun(), nil)
	localCli.EXPECT().GetHyperMetroPairByLocalObjID(ctx, data.LunID).Return(data.MetroPair, nil)

	// mock — remote ControllerAttach (FC protocol, no ensureSubsystemSN)
	mockFCAttacherChain(t, remoteCli, ctx, data, data.RemoteHostID, data.RemoteLunID, data.RemoteWWN)
	// mock — local ControllerAttach
	mockFCAttacherChain(t, localCli, ctx, data, data.LocalHostID, data.LocalLunID, data.LocalWWN)

	// mock — BackendCacheProvider.Delete triggers Plugin.Logout on local backend.
	localCli.EXPECT().Logout(gomock.Any()).AnyTimes()
	remoteCli.EXPECT().Logout(gomock.Any()).AnyTimes()

	// action
	resp, err := csiServer.ControllerPublishVolume(ctx, data.request())

	// assert
	assert.NoError(t, err)
	assert.NotNil(t, resp)

	var publishInfo map[string]interface{}
	err = json.Unmarshal([]byte(resp.PublishContext["publishInfo"]), &publishInfo)
	assert.NoError(t, err)

	// protocol field is injected
	assert.Equal(t, constants.ProtocolFC, publishInfo["protocol"])

	// tgtWWNs are merged from both sites
	wwns, ok := publishInfo["tgtWWNs"].([]interface{})
	assert.True(t, ok, "tgtWWNs should be a slice")
	assert.Equal(t, 2, len(wwns), "tgtWWNs should contain both local and remote WWNs")
}

// Test_MST_ControllerPublishVolume_OceanstorSan_FCNonMetro_Success verifies the
// non-HyperMetro (single-site) FC ControllerPublishVolume flow:
//   - The LUN has no HASRSSOBJECT so the plugin takes the commonHandler path
//   - Only the local attacher chain is invoked (no MetroAttacher, no remote cli)
//   - PublishContext contains tgtWWNs from local site and protocol=fc
func Test_MST_ControllerPublishVolume_OceanstorSan_FCNonMetro_Success(t *testing.T) {
	// arrange
	ctx := context.Background()
	data := fakeOceanstorSanFCMetroData()
	data.VolumeName = "test-nonmetro-fc-volume"
	data.HostName = "k8s_test-node"
	data.BackendName = "test-nonmetro-fc-backend"
	mockCtrl := gomock.NewController(t)
	defer mockCtrl.Finish()

	localCli := mock_client.NewMockOceanstorClientInterface(mockCtrl)

	localBackend := data.nonMetroBackend(localCli)
	cache.BackendCacheProvider.Store(ctx, data.BackendName, localBackend)
	defer cache.BackendCacheProvider.Delete(ctx, data.BackendName)

	// Patch GetMultipleInitiators for FC initiator lookup (package-level function)
	patches := gomonkey.NewPatches()
	defer patches.Reset()
	patches.ApplyFuncReturn(baseAttacher.GetMultipleInitiators, []string{"20:00:00:00:00:00:00:01"}, nil)

	// mock — AttachVolume / getLunInfo layer; the LUN has no HASRSSOBJECT
	localCli.EXPECT().MakeLunName(data.VolumeName).Return(data.VolumeName)
	localCli.EXPECT().GetLunByName(ctx, data.VolumeName).Return(map[string]any{
		"ID": data.LunID, "NAME": data.VolumeName, "WWN": data.LunWWN}, nil)

	// mock — local-only ControllerAttach (commonHandler path)
	mockFCAttacherChain(t, localCli, ctx, data, data.LocalHostID, data.LunID, data.LocalWWN)

	// mock — BackendCacheProvider.Delete triggers Plugin.Logout on local backend.
	localCli.EXPECT().Logout(gomock.Any()).AnyTimes()

	// action
	resp, err := csiServer.ControllerPublishVolume(ctx, data.request())

	// assert
	assert.NoError(t, err)
	assert.NotNil(t, resp)

	var publishInfo map[string]interface{}
	err = json.Unmarshal([]byte(resp.PublishContext["publishInfo"]), &publishInfo)
	assert.NoError(t, err)

	// protocol field is injected for non-metro attach as well
	assert.Equal(t, constants.ProtocolFC, publishInfo["protocol"])

	// tgtWWNs only from the local site
	wwns, ok := publishInfo["tgtWWNs"].([]interface{})
	assert.True(t, ok, "tgtWWNs should be a slice")
	assert.Equal(t, 1, len(wwns), "tgtWWNs should only contain the local WWN")
	assert.Equal(t, data.LocalWWN, wwns[0])
}

// nonMetroBackend builds a single-site local backend without a metro remote plugin
func (d *oceanstorSanMetro) nonMetroBackend(localCli client.OceanstorClientInterface) model.Backend {
	localPlugin := &plugin.OceanstorSanPlugin{}
	localPlugin.SetCli(localCli)
	localPlugin.SetProduct(constants.OceanStorDoradoV6)
	localPlugin.SetStorageOnline(true)
	setPrivateField(localPlugin, "protocol", d.Protocol)

	return model.Backend{
		Name:        d.BackendName,
		ContentName: "test-content-name",
		Storage:     constants.OceanStorSan,
		Available:   true,
		Plugin:      localPlugin,
		Parameters:  map[string]any{"protocol": d.Protocol},
	}
}

// mockNVMeAttacherChain mocks the full NVMe ControllerAttach call chain for one
// site: GetHost → attachNVMe → doMapping → GetMappingProperties.
// If ensureHostSN is true, the host returned by GetHostByName includes subSystemSn.
func mockNVMeAttacherChain(t *testing.T, cli *mock_client.MockOceanstorClientInterface,
	ctx context.Context, data *oceanstorSanMetro, portal, hostID, lunID, hostSN string, _ bool) {
	t.Helper()

	// GetHost (toCreate=true): return existing host. AnyTimes because
	// ensureSubsystemSN also calls GetHostByName on the same cli.
	host := map[string]any{"ID": hostID, "NAME": data.HostName}
	if hostSN != "" {
		host["subSystemSn"] = hostSN
	}
	cli.EXPECT().GetHostByName(ctx, data.HostName).Return(host, nil).AnyTimes()

	// attachNVMe: GetSingleInitiator is a package-level function, patched separately
	// GetInitiatorByID → return non-free initiator already associated to host
	cli.EXPECT().GetInitiatorByID(ctx, gomock.Any()).Return(
		map[string]any{"ISFREE": "false", "PARENTID": hostID}, nil)

	// doMapping: GetLunByName → lun with NGUID
	cli.EXPECT().GetLunByName(ctx, data.VolumeName).Return(
		map[string]any{"ID": lunID, "NAME": data.VolumeName, "NGUID": data.LunNGUID}, nil)

	// CreateMapping: GetMappingByName → nil → CreateMapping
	cli.EXPECT().GetMappingByName(ctx, gomock.Any()).Return(nil, nil)
	cli.EXPECT().CreateMapping(ctx, gomock.Any()).Return(
		map[string]any{"ID": data.MappingID}, nil)

	// CreateHostGroup: QueryAssociateHostGroup(host) → empty
	cli.EXPECT().QueryAssociateHostGroup(ctx, gomock.Any(), hostID).Return([]interface{}{}, nil)
	// GetHostGroupByName → nil → CreateHostGroup
	cli.EXPECT().GetHostGroupByName(ctx, gomock.Any()).Return(nil, nil)
	cli.EXPECT().CreateHostGroup(ctx, gomock.Any()).Return(
		map[string]any{"ID": data.HostGroupID}, nil)
	cli.EXPECT().AddHostToGroup(ctx, hostID, data.HostGroupID).Return(nil)
	// addToHostGroupMapping: QueryAssociateHostGroup(mapping) → empty
	cli.EXPECT().QueryAssociateHostGroup(ctx, gomock.Any(), data.MappingID).Return([]interface{}{}, nil)
	cli.EXPECT().AddGroupToMapping(ctx, gomock.Any(), data.HostGroupID, data.MappingID).Return(nil)

	// createLunGroup: QueryAssociateLunGroup(lun) → empty
	cli.EXPECT().QueryAssociateLunGroup(ctx, gomock.Any(), lunID).Return([]interface{}{}, nil)
	// GetLunGroupByName → nil → CreateLunGroup
	cli.EXPECT().GetLunGroupByName(ctx, gomock.Any()).Return(nil, nil)
	cli.EXPECT().CreateLunGroup(ctx, gomock.Any()).Return(
		map[string]any{"ID": data.LunGroupID}, nil)
	cli.EXPECT().AddLunToGroup(ctx, lunID, data.LunGroupID).Return(nil)
	// addToLUNGroupMapping: QueryAssociateLunGroup(mapping) → empty
	cli.EXPECT().QueryAssociateLunGroup(ctx, gomock.Any(), data.MappingID).Return([]interface{}{}, nil)
	cli.EXPECT().AddGroupToMapping(ctx, gomock.Any(), data.LunGroupID, data.MappingID).Return(nil)

	// GetHostLunId
	cli.EXPECT().GetHostLunId(ctx, hostID, lunID).Return(data.HostLunID, nil)

	// GetMappingProperties (NVMe): GetTargetNVMePortals is patched at test level.
}

// mockFCAttacherChain mocks the full FC ControllerAttach call chain for one site.
func mockFCAttacherChain(t *testing.T, cli *mock_client.MockOceanstorClientInterface,
	ctx context.Context, data *oceanstorSanMetro, hostID, lunID, tgtWWN string) {
	t.Helper()

	// GetHost (toCreate=true)
	cli.EXPECT().GetHostByName(ctx, data.HostName).Return(
		map[string]any{"ID": hostID, "NAME": data.HostName}, nil).AnyTimes()

	// attachFC: AttachFC calls GetMultipleInitiators (patched) + GetFCInitiator per wwn
	cli.EXPECT().GetFCInitiator(ctx, gomock.Any()).Return(
		map[string]any{"RUNNINGSTATUS": "27", "ISFREE": "false", "PARENTID": hostID}, nil)

	// doMapping: GetLunByName
	cli.EXPECT().GetLunByName(ctx, data.VolumeName).Return(
		map[string]any{"ID": lunID, "NAME": data.VolumeName, "WWN": data.LunWWN}, nil)

	cli.EXPECT().GetMappingByName(ctx, gomock.Any()).Return(nil, nil)
	cli.EXPECT().CreateMapping(ctx, gomock.Any()).Return(
		map[string]any{"ID": data.MappingID}, nil)

	cli.EXPECT().QueryAssociateHostGroup(ctx, gomock.Any(), hostID).Return([]interface{}{}, nil)
	cli.EXPECT().GetHostGroupByName(ctx, gomock.Any()).Return(nil, nil)
	cli.EXPECT().CreateHostGroup(ctx, gomock.Any()).Return(
		map[string]any{"ID": data.HostGroupID}, nil)
	cli.EXPECT().AddHostToGroup(ctx, hostID, data.HostGroupID).Return(nil)
	cli.EXPECT().QueryAssociateHostGroup(ctx, gomock.Any(), data.MappingID).Return([]interface{}{}, nil)
	cli.EXPECT().AddGroupToMapping(ctx, gomock.Any(), data.HostGroupID, data.MappingID).Return(nil)

	cli.EXPECT().QueryAssociateLunGroup(ctx, gomock.Any(), lunID).Return([]interface{}{}, nil)
	cli.EXPECT().GetLunGroupByName(ctx, gomock.Any()).Return(nil, nil)
	cli.EXPECT().CreateLunGroup(ctx, gomock.Any()).Return(
		map[string]any{"ID": data.LunGroupID}, nil)
	cli.EXPECT().AddLunToGroup(ctx, lunID, data.LunGroupID).Return(nil)
	cli.EXPECT().QueryAssociateLunGroup(ctx, gomock.Any(), data.MappingID).Return([]interface{}{}, nil)
	cli.EXPECT().AddGroupToMapping(ctx, gomock.Any(), data.LunGroupID, data.MappingID).Return(nil)

	cli.EXPECT().GetHostLunId(ctx, hostID, lunID).Return(data.HostLunID, nil)

	// GetMappingProperties (FC): getTargetFCProperties calls GetFCTargetWWNs per initiator
	cli.EXPECT().GetFCTargetWWNs(ctx, gomock.Any()).Return([]string{tgtWWN}, nil)
}

// oceanstorSanMetro holds test data for HyperMetro SAN MST cases
type oceanstorSanMetro struct {
	VolumeName   string
	HostName     string
	BackendName  string
	Protocol     string
	IsNVMe       bool
	LocalPortal  string
	RemotePortal string
	LocalWWN     string
	RemoteWWN    string
	LunID        string
	LocalLunID   string
	RemoteLunID  string
	LunNGUID     string
	LunWWN       string
	MetroPair    map[string]any
	LocalHostID  string
	RemoteHostID string
	MappingID    string
	HostGroupID  string
	LunGroupID   string
	HostLunID    string
	LocalSN      string
}

func fakeOceanstorSanNVMeMetroData() *oceanstorSanMetro {
	return &oceanstorSanMetro{
		VolumeName:   "test-metro-nvme-volume",
		HostName:     "k8s_test-node",
		BackendName:  "test-metro-nvme-backend",
		Protocol:     constants.ProtocolRoceNVMe,
		IsNVMe:       true,
		LocalPortal:  "10.0.0.1:4420",
		RemotePortal: "10.0.0.2:4420",
		LunID:        "1",
		LocalLunID:   "1",
		RemoteLunID:  "2",
		LunNGUID:     "nguid-001",
		MetroPair:    map[string]any{"RUNNINGSTATUS": "1"},
		LocalHostID:  "10",
		RemoteHostID: "20",
		MappingID:    "100",
		HostGroupID:  "200",
		LunGroupID:   "300",
		HostLunID:    "1",
		LocalSN:      "2102352XPF10KC000001",
	}
}

func fakeOceanstorSanFCMetroData() *oceanstorSanMetro {
	return &oceanstorSanMetro{
		VolumeName:   "test-metro-fc-volume",
		HostName:     "k8s_test-node",
		BackendName:  "test-metro-fc-backend",
		Protocol:     constants.ProtocolFC,
		IsNVMe:       false,
		LocalWWN:     "20:00:00:00:00:00:00:01",
		RemoteWWN:    "20:00:00:00:00:00:00:02",
		LunID:        "1",
		LocalLunID:   "1",
		RemoteLunID:  "2",
		LunWWN:       "wwn-001",
		MetroPair:    map[string]any{"RUNNINGSTATUS": "1"},
		LocalHostID:  "10",
		RemoteHostID: "20",
		MappingID:    "100",
		HostGroupID:  "200",
		LunGroupID:   "300",
		HostLunID:    "1",
	}
}

// Lun returns the lun map used by getLunInfo; HASRSSOBJECT triggers isHyperMetro
func (d *oceanstorSanMetro) Lun() map[string]any {
	return map[string]any{
		"ID":           d.LunID,
		"NAME":         d.VolumeName,
		"NGUID":        d.LunNGUID,
		"WWN":          d.LunWWN,
		"HASRSSOBJECT": `{"HyperMetro":"TRUE"}`,
	}
}

func (d *oceanstorSanMetro) backendPair(localCli, remoteCli client.OceanstorClientInterface) (model.Backend, model.Backend) {
	localPlugin := &plugin.OceanstorSanPlugin{}
	localPlugin.SetCli(localCli)
	localPlugin.SetProduct(constants.OceanStorDoradoV6)
	localPlugin.SetStorageOnline(true)
	setPrivateField(localPlugin, "protocol", d.Protocol)

	remotePlugin := &plugin.OceanstorSanPlugin{}
	remotePlugin.SetCli(remoteCli)
	remotePlugin.SetProduct(constants.OceanStorDoradoV6)
	remotePlugin.SetStorageOnline(true)
	setPrivateField(remotePlugin, "protocol", d.Protocol)

	// Establish metro association: local.plugin.metroRemotePlugin = remotePlugin
	localPlugin.UpdateMetroRemotePlugin(context.Background(), remotePlugin)

	localBackend := model.Backend{
		Name:        d.BackendName,
		ContentName: "test-content-name",
		Storage:     constants.OceanStorSan,
		Available:   true,
		Plugin:      localPlugin,
		Parameters:  map[string]any{"protocol": d.Protocol},
	}

	remoteBackend := model.Backend{
		Name:        d.BackendName + "-remote",
		ContentName: "test-content-name-remote",
		Storage:     constants.OceanStorSan,
		Available:   true,
		Plugin:      remotePlugin,
		Parameters:  map[string]any{"protocol": d.Protocol},
	}

	return localBackend, remoteBackend
}

func (d *oceanstorSanMetro) request() *csi.ControllerPublishVolumeRequest {
	return &csi.ControllerPublishVolumeRequest{
		VolumeId: d.BackendName + "." + d.VolumeName,
		NodeId:   `{"HostName": "test-node"}`,
		VolumeContext: map[string]string{
			"backend": d.BackendName,
			"name":    d.VolumeName,
		},
	}
}
