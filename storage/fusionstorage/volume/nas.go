/*
 *  Copyright (c) Huawei Technologies Co., Ltd. 2020-2025. All rights reserved.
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

// Package volume defines operations of fusion storage
package volume

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/Huawei/eSDK_K8S_Plugin/v4/pkg/constants"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/storage/fusionstorage/client"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/storage/fusionstorage/smartx"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/storage/fusionstorage/types"
	fsUtils "github.com/Huawei/eSDK_K8S_Plugin/v4/storage/fusionstorage/utils"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/utils"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/utils/flow"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/utils/log"
)

const (
	notSupportSnapShotSpace = 0
	spaceQuotaUnitKB        = 1
	quotaTargetFilesystem   = 1
	quotaParentFileSystem   = "40"
	directoryQuotaType      = "1"
	quotaInvalidValue       = 18446744073709551615
	waitUntilTimeout        = 6 * time.Hour
	waitUntilInterval       = 5 * time.Second
)

const (
	allSquashString    string = "all_squash"
	noAllSquashString  string = "no_all_squash"
	rootSquashString   string = "root_squash"
	noRootSquashString string = "no_root_squash"
	visibleString      string = "visible"
	invisibleString    string = "invisible"
	allSquash                 = 0
	noAllSquash               = 1
	rootSquash                = 0
	noRootSquash              = 1
	defaultAccessValue        = 1
)

// NAS provides nas storage client
type NAS struct {
	cli client.IRestClient
}

// NewNAS inits a new nas client
func NewNAS(cli client.IRestClient) *NAS {
	return &NAS{
		cli: cli,
	}
}

func (p *NAS) checkAuthclient(ctx context.Context, params map[string]interface{}) error {
	if params["protocol"] != constants.ProtocolNfs && params["protocol"] != constants.ProtocolNfsPlus {
		return nil
	}

	authclient, exist := params["authclient"].(string)
	if !exist || authclient == "" {
		return fmt.Errorf("authclient must be provided for filesystem")
	}

	return nil
}

func (p *NAS) checkStoragePool(ctx context.Context, params map[string]interface{}) error {
	if poolName, exist := params["storagepool"].(string); exist {
		pool, err := p.cli.GetPoolByName(ctx, poolName)
		if err != nil {
			return fmt.Errorf("GetPoolByName failed. error: %w", err)
		}
		if pool == nil {
			return fmt.Errorf("Storage pool %s doesn't exist", poolName)
		}

		poolId, ok := utils.GetValue[float64](pool, "poolId")
		if !ok {
			return fmt.Errorf("Storage pool %s doesn't contain valid poolId: [%v]", poolName, pool["poolId"])
		}
		params["poolId"] = int64(poolId)
	}

	return nil
}

func (p *NAS) preProcessName(ctx context.Context, params map[string]interface{}) error {
	name, ok := params["name"].(string)
	if !ok {
		return fmt.Errorf("preCreate failed, param does not contain name: [%v]", params["name"])
	}
	params["name"] = utils.GetFileSystemName(name)

	return nil
}

func (p *NAS) preProcessQuota(ctx context.Context, params map[string]interface{}) error {
	if v, exist := params["storagequota"].(string); exist {
		quotaParams, err := fsUtils.ExtractStorageQuotaParameters(ctx, v)
		if err != nil {
			return fmt.Errorf("extract storageQuota %s failed: %w", v, err)
		}

		params["spaceQuota"] = quotaParams["spaceQuota"]
		if v, exist := quotaParams["gracePeriod"]; exist {
			gracePeriod, err := utils.TransToIntStrict(ctx, v)
			if err != nil {
				return fmt.Errorf("trans %s to int type error: %w", v, err)
			}
			params["gracePeriod"] = gracePeriod
		}
	}

	return nil
}

func (p *NAS) preProcessSquash(ctx context.Context, params map[string]interface{}) error {
	// all_squash  all_squash: 0  no_all_squash: 1
	val, exist := params["allsquash"].(string)
	if !exist || val == "" {
		params["allsquash"] = noAllSquash
	} else {
		if strings.EqualFold(val, noAllSquashString) {
			params["allsquash"] = noAllSquash
		} else if strings.EqualFold(val, allSquashString) {
			params["allsquash"] = allSquash
		} else {
			return fmt.Errorf("parameter allSquash [%v] in sc must be %s or %s.",
				val, allSquashString, noAllSquashString)
		}
	}

	// root_squash
	val, exist = params["rootsquash"].(string)
	if !exist || val == "" {
		params["rootsquash"] = noRootSquash
	} else {
		if strings.EqualFold(val, noRootSquashString) {
			params["rootsquash"] = noRootSquash
		} else if strings.EqualFold(val, rootSquashString) {
			params["rootsquash"] = rootSquash
		} else {
			return fmt.Errorf("parameter rootSquash [%v] in sc must be %s or %s.",
				val, rootSquashString, noRootSquashString)
		}
	}

	return nil
}

func (p *NAS) preProcessSnapDir(ctx context.Context, params map[string]interface{}) error {
	if val, ok := params["snapshotdirectoryvisibility"].(string); ok {
		if strings.EqualFold(val, visibleString) {
			params["isshowsnapdir"] = true
		} else if strings.EqualFold(val, invisibleString) {
			params["isshowsnapdir"] = false
		} else {
			return fmt.Errorf("parameter snapshotDirectoryVisibility [%v] in sc must be %s or %s.",
				params["snapshotdirectoryvisibility"], visibleString, invisibleString)
		}
	}

	return nil
}

var (
	funcSetForQoSValidity = map[string]func(int) bool{
		"maxMBPS": func(value int) bool {
			return value > 0 && value <= types.MaxMbpsOfConvergedQoS
		},
		"maxIOPS": func(value int) bool {
			return value > 0 && value <= types.MaxIopsOfConvergedQoS
		},
	}
)

func (p *NAS) preProcessConvergedQoS(ctx context.Context, params map[string]interface{}) error {
	if params == nil {
		log.AddContext(ctx).Infof("preProcessConvergedQoS params is nil.")
		return nil
	}

	qosStr, ok := params["qos"].(string)
	if !ok || qosStr == "" {
		delete(params, "qos")
		return nil
	}

	var qos map[string]int
	err := json.Unmarshal([]byte(qosStr), &qos)
	if err != nil {
		return fmt.Errorf("Unmarshal qosStr: [%s] failed, error: %w", qosStr, err)
	}

	for qosKey, qosVal := range qos {
		f, exist := funcSetForQoSValidity[qosKey]
		if !exist {
			return fmt.Errorf("QoS key: [%s] is invalid.", qosKey)
		}

		if !f(qosVal) {
			return fmt.Errorf("QoS value: [%d] is invalid, QoS key: [%s].", qosVal, qosKey)
		}
	}

	params["qos"] = qos
	return nil
}

func (p *NAS) preCreate(ctx context.Context, params map[string]interface{}) error {
	if err := p.checkAuthclient(ctx, params); err != nil {
		return err
	}

	if err := p.checkStoragePool(ctx, params); err != nil {
		return err
	}

	if err := p.preProcessName(ctx, params); err != nil {
		return err
	}

	if v, exist := params["clonefrom"].(string); exist {
		params["clonefrom"] = v
	}

	if err := p.preProcessQuota(ctx, params); err != nil {
		return err
	}

	if err := p.preProcessSquash(ctx, params); err != nil {
		return err
	}

	if err := p.preProcessSnapDir(ctx, params); err != nil {
		return err
	}

	if err := p.preProcessConvergedQoS(ctx, params); err != nil {
		return err
	}

	return nil
}

// Create creates fs volume
func (p *NAS) Create(ctx context.Context, params map[string]interface{}) (utils.Volume, error) {
	err := p.preCreate(ctx, params)
	if err != nil {
		return nil, err
	}

	createTask := flow.NewTaskFlow(ctx, "Create-FileSystem-Volume")
	createTask.AddTask("Create-FS", p.createFS, p.revertFS)
	createTask.AddTask("Create-Quota", p.createQuota, p.revertQuota)
	createTask.AddTask("Create-Converged-QoS", p.createConvergedQoS, p.revertConvergedQoS)
	if params["protocol"] != "dpc" {
		createTask.AddTask("Create-Share", p.createShare, p.revertShare)
		createTask.AddTask("Allow-Share-Access", p.allowShareAccess, nil)
	}
	_, err = createTask.Run(params)
	if err != nil {
		createTask.Revert()
		return nil, err
	}

	return p.prepareVolObj(ctx, params)
}

func (p *NAS) prepareVolObj(ctx context.Context, params map[string]interface{}) (utils.Volume, error) {
	volName, ok := params["name"].(string)
	if !ok {
		return nil, fmt.Errorf("expecting string for volume name, received type %T", params["name"])
	}

	vol := utils.NewVolume(volName)
	capacity := utils.GetValueOrFallback(params, "capacity", int64(0))
	vol.SetSize(utils.TransK8SCapacity(capacity, constants.FusionFileCapacityUnit))
	return vol, nil
}

func (p *NAS) createFS(ctx context.Context,
	params, taskResult map[string]interface{}) (map[string]interface{}, error) {
	fsName, ok := params["name"].(string)
	if !ok {
		return nil, fmt.Errorf("Parameter %v does not contain name field.", params)
	}

	fs, err := p.cli.GetFileSystemByName(ctx, fsName)
	if err != nil {
		return nil, fmt.Errorf("get filesystem %s error: %w", fsName, err)
	}

	if fs == nil {
		_, exist := params["clonefrom"]
		if exist {
			fs, err = p.clone(params)
		} else {
			fs, err = p.cli.CreateFileSystem(ctx, params)
		}
	}

	if err != nil {
		return nil, fmt.Errorf("create filesystem %s error: %w", fsName, err)
	}

	err = p.waitFilesystemCreated(ctx, fsName)
	if err != nil {
		return nil, err
	}

	return map[string]interface{}{
		"fsID":   strconv.FormatInt(int64(fs["id"].(float64)), 10),
		"fsName": fsName,
	}, nil
}

func (p *NAS) clone(params map[string]interface{}) (map[string]interface{}, error) {
	return nil, fmt.Errorf("unimplemented")
}

func (p *NAS) revertFS(ctx context.Context, taskResult map[string]interface{}) error {
	fsID, exist := taskResult["fsID"].(string)
	if !exist {
		return nil
	}
	return p.deleteFS(ctx, fsID)
}

func (p *NAS) deleteFS(ctx context.Context, fsID string) error {
	err := p.cli.DeleteFileSystem(ctx, fsID)
	if err != nil {
		return fmt.Errorf("delete filesystem %s error: %w", fsID, err)
	}

	return nil
}

func (p *NAS) createConvergedQoS(ctx context.Context, params, taskResult map[string]interface{}) (
	map[string]interface{}, error) {

	qos, exist := params["qos"].(map[string]int)
	if !exist {
		return nil, nil
	}

	fsName, ok := taskResult["fsName"].(string)
	if !ok {
		return nil, fmt.Errorf("convert fsName: [%v] to string failed", taskResult["fsName"])
	}
	existQosPolicyId, err := p.cli.GetQoSPolicyIdByFsName(ctx, fsName)
	if err != nil {
		return nil, err
	}

	if existQosPolicyId != types.NoQoSPolicyId {
		return map[string]interface{}{"QosPolicyId": existQosPolicyId}, nil
	}

	qosName := smartx.ConstructQosNameByCurrentTime("fs")
	req := &types.CreateConvergedQoSReq{
		QosScale: types.QosScaleNamespace,
		Name:     qosName,
		QosMode:  types.QosModeManual,
		MaxMbps:  qos["maxMBPS"],
		MaxIops:  qos["maxIOPS"],
	}
	qosID, err := p.cli.CreateConvergedQoS(ctx, req)
	if err != nil {
		return nil, err
	}

	associateReq := &types.AssociateConvergedQoSWithVolumeReq{
		QosScale:    types.QosScaleNamespace,
		ObjectName:  fsName,
		QoSPolicyID: qosID,
	}
	err = p.cli.AssociateConvergedQoSWithVolume(ctx, associateReq)
	if err != nil {
		return nil, err
	}

	return map[string]interface{}{"QosName": qosName}, nil
}

func (p *NAS) createQuota(ctx context.Context,
	params, taskResult map[string]interface{}) (map[string]interface{}, error) {
	fsID, ok := taskResult["fsID"].(string)
	if !ok {
		return nil, fmt.Errorf("Task %v does not contain fsID field.", taskResult)
	}

	quota, err := p.cli.GetQuotaByFileSystemById(ctx, fsID)
	if err != nil {
		return nil, fmt.Errorf("get filesystem %s quota error: %w", fsID, err)
	}

	if quota == nil {
		quotaParams := map[string]interface{}{
			"parent_id":              fsID,
			"parent_type":            quotaParentFileSystem,
			"quota_type":             directoryQuotaType,
			"snap_space_switch":      notSupportSnapShotSpace,
			"space_unit_type":        spaceQuotaUnitKB,
			"directory_quota_target": quotaTargetFilesystem,
		}

		capacity, ok := params["capacity"].(int64)
		if !ok {
			return nil, fmt.Errorf("The params %v does not contain capacity.", params)
		}

		if v, exist := params["spaceQuota"].(string); exist && v == "softQuota" {
			quotaParams["space_soft_quota"] = capacity
		} else {
			quotaParams["space_hard_quota"] = capacity
		}

		if v, exist := params["gracePeriod"].(int); exist {
			quotaParams["soft_grace_time"] = v
		}

		err := p.cli.CreateQuota(ctx, quotaParams)
		if err != nil {
			return nil, fmt.Errorf("create filesystem quota %v error: %w", quotaParams, err)
		}
	}

	return nil, nil
}

func (p *NAS) revertConvergedQoS(ctx context.Context, taskResult map[string]interface{}) error {
	fsName, exist := taskResult["fsName"].(string)
	if !exist {
		return nil
	}
	return p.deleteConvergedQoSByFsName(ctx, fsName)
}

func (p *NAS) deleteConvergedQoSByFsName(ctx context.Context, fsName string) error {
	// 1. Obtains the QoS associated with the file system.
	// 2. Disassociate
	// 3. Check the number of QoS associations.
	// 4. Delete target QoS
	qosId, err := p.cli.GetQoSPolicyIdByFsName(ctx, fsName)
	if err != nil {
		return fmt.Errorf("GetQoSPolicyIdByFsName failed, error: %w", err)
	}

	if qosId == types.NoQoSPolicyId {
		log.AddContext(ctx).Infof("No qos associated with fs: %v", fsName)
		return nil
	}

	err = p.cli.DisassociateConvergedQoSWithVolume(ctx, fsName)
	if err != nil {
		return fmt.Errorf("DisassociateConvergedQoSWithVolume failed, error: %w", err)
	}

	count, err := p.cli.GetQoSPolicyAssociationCount(ctx, qosId)
	if err != nil {
		return fmt.Errorf("GetQoSPolicyAssociationCount failed, error: %w", err)
	}
	if count != 0 {
		log.AddContext(ctx).Warningf("The Converged Qos %d associate objs count: %d. Please delete QoS manually",
			qosId, count)
		return nil
	}

	qosName, err := p.cli.GetConvergedQoSNameByID(ctx, qosId)
	if err != nil {
		return fmt.Errorf("GetConvergedQoSNameByID failed, error: %w", err)
	}
	err = p.cli.DeleteConvergedQoS(ctx, qosName)
	if err != nil {
		return fmt.Errorf("DeleteConvergedQoS failed, error: %w", err)
	}

	return nil
}

func (p *NAS) revertQuota(ctx context.Context, taskResult map[string]interface{}) error {
	fsID, exist := taskResult["fsID"].(string)
	if !exist {
		return nil
	}
	return p.deleteQuota(ctx, fsID)
}

func (p *NAS) deleteQuota(ctx context.Context, fsID string) error {
	quota, err := p.cli.GetQuotaByFileSystemById(ctx, fsID)
	if err != nil {
		return fmt.Errorf("get filesystem %s quota error: %w", fsID, err)
	}

	if quota != nil {
		quotaId, ok := quota["id"].(string)
		if !ok {
			return fmt.Errorf("Quota %v does not contain id field.", quota)
		}

		err := p.cli.DeleteQuota(ctx, quotaId)
		if err != nil {
			return fmt.Errorf("delete filesystem quota %s error: %w", quotaId, err)
		}
	}

	return nil
}

func (p *NAS) createShare(ctx context.Context,
	params, taskResult map[string]interface{}) (map[string]interface{}, error) {
	fsName, ok := params["name"].(string)
	if !ok {
		return nil, fmt.Errorf("Parameter %v does not contain name field.", params)
	}

	sharePath := utils.GetFSSharePath(fsName)
	share, err := p.cli.GetNfsShareByPath(ctx, sharePath)

	if err != nil {
		return nil, fmt.Errorf("get nfs share by path %s error: %w", sharePath, err)
	}

	if share == nil {
		shareParams := map[string]interface{}{
			"sharepath":   sharePath,
			"fsid":        taskResult["fsID"].(string),
			"description": "Created from Kubernetes Provisioner",
		}

		share, err = p.cli.CreateNfsShare(ctx, shareParams)
		if err != nil {
			return nil, fmt.Errorf("create nfs share %v error: %w", shareParams, err)
		}
	}
	return map[string]interface{}{
		"shareID": share["id"].(string),
	}, nil
}

func (p *NAS) waitFilesystemCreated(ctx context.Context, fsName string) error {
	err := utils.WaitUntil(func() (bool, error) {
		fs, err := p.cli.GetFileSystemByName(ctx, fsName)
		if err != nil {
			return false, err
		}
		if fs["running_status"].(float64) == 0 { // filesystem is ok
			return true, nil
		} else {
			return false, nil
		}
	}, waitUntilTimeout, waitUntilInterval)
	return err
}

func (p *NAS) revertShare(ctx context.Context, taskResult map[string]interface{}) error {
	shareID, exist := taskResult["shareID"].(string)
	if !exist {
		log.AddContext(ctx).Warningf("convert shareID to string failed, data: %v", taskResult["shareID"])
		return nil
	}
	return p.deleteShare(ctx, shareID)
}

func (p *NAS) deleteShare(ctx context.Context, shareID string) error {
	err := p.cli.DeleteNfsShare(ctx, shareID)
	if err != nil {
		return fmt.Errorf("delete share %s error: %w", shareID, err)
	}

	return nil
}

func (p *NAS) allowShareAccess(ctx context.Context, params, taskResult map[string]interface{}) (
	map[string]interface{}, error) {
	authClients, ok := utils.GetValue[string](params, "authclient")
	if !ok {
		return nil, fmt.Errorf("can not get authclient from params %v", params)
	}

	shareID, ok := utils.GetValue[string](taskResult, "shareID")
	if !ok {
		return nil, fmt.Errorf("can not get shareID from taskResult %v", taskResult)
	}

	allsquash, _ := utils.GetValue[int](params, "allsquash")
	rootsquash, _ := utils.GetValue[int](params, "rootsquash")

	for _, clientName := range strings.Split(authClients, ";") {
		allowNfsShareAccessReq := &client.AllowNfsShareAccessRequest{
			AccessName:  clientName,
			ShareId:     shareID,
			AccessValue: defaultAccessValue,
			AllSquash:   allsquash,
			RootSquash:  rootsquash,
		}

		err := p.cli.AllowNfsShareAccess(ctx, allowNfsShareAccessReq)
		if err != nil {
			return nil, fmt.Errorf("allow nfs share access %v error: %w", allowNfsShareAccessReq, err)
		}
	}

	return nil, nil
}

// Query queries volume by name
func (p *NAS) Query(ctx context.Context, fsName string) (utils.Volume, error) {
	quota, err := p.cli.GetQuotaByFileSystemName(ctx, fsName)
	if err != nil {
		return nil, fmt.Errorf("get filesystem %s error: %w", fsName, err)
	}

	if quota == nil {
		return nil, fmt.Errorf("the quota of filesystem %s does not exist", fsName)
	}

	return p.setSize(ctx, fsName, quota)
}

func (p *NAS) setSize(ctx context.Context, fsName string, quota *client.QueryQuotaResponse) (utils.Volume, error) {
	volObj := utils.NewVolume(fsName)
	var capacity int64

	if quota.SpaceHardQuota != 0 && quota.SpaceHardQuota != quotaInvalidValue {
		capacity = int64(quota.SpaceHardQuota)
	} else if quota.SpaceSoftQuota != 0 && quota.SpaceSoftQuota != quotaInvalidValue {
		capacity = int64(quota.SpaceSoftQuota)
	} else {
		return nil, fmt.Errorf("quota %v does not contain space_hard_quota or space_soft_quota", quota)
	}

	volObj.SetSize(utils.TransK8SCapacity(capacity, int64(math.Pow(1024, quota.SpaceUnitType))))
	return volObj, nil
}

// DeleteNfsShare deletes nfs share
func (p *NAS) DeleteNfsShare(ctx context.Context, fsName string) (string, error) {
	sharePath := utils.GetOriginSharePath(fsName)
	share, err := p.cli.GetNfsShareByPath(ctx, sharePath)
	if err != nil {
		return "", fmt.Errorf("get nfs share by path %s error: %w", sharePath, err)
	}
	if share == nil {
		log.AddContext(ctx).Infof("Share %s to delete does not exist, continue to delete filesystem", sharePath)
		return "", nil
	}

	shareID, ok := share["id"].(string)
	if !ok {
		return "", fmt.Errorf("convert id: [%v] to string failed.", share["id"])
	}
	err = p.cli.DeleteNfsShare(ctx, shareID)
	if err != nil {
		return "", fmt.Errorf("delete nfs share %s error: %w", shareID, err)
	}

	fsIdInShare, ok := share["file_system_id"].(string)
	if !ok {
		return "", fmt.Errorf("convert share[\"file_system_id\"] to string failed, val: %v",
			share["file_system_id"])
	}

	return fsIdInShare, nil
}

// Delete deletes volume by name
func (p *NAS) Delete(ctx context.Context, fsName string) error {
	fs, err := p.cli.GetFileSystemByName(ctx, fsName)
	if err != nil {
		return fmt.Errorf("get filesystem %s error: %w", fsName, err)
	}
	// if filesystem not exist, it means quota, share have been deleted.
	if fs == nil {
		log.AddContext(ctx).Infof("Filesystem %s to delete does not exist", fsName)
		return nil
	}

	fsID := strconv.FormatInt(int64(fs["id"].(float64)), 10)
	fsIdInShare, err := p.DeleteNfsShare(ctx, fsName)
	if err != nil {
		return fmt.Errorf("DeleteNfsShare failed, err: %w", err)
	}
	if fsIdInShare != "" {
		fsID = fsIdInShare
	}

	err = p.deleteQuota(ctx, fsID)
	if err != nil {
		return fmt.Errorf("Delete filesystem %s quota error: %w", fsID, err)
	}

	err = p.deleteConvergedQoSByFsName(ctx, fsName)
	if err != nil {
		return fmt.Errorf("Delete filesystem %s qos error: %w", fsID, err)
	}

	err = p.deleteFS(ctx, fsID)
	if err != nil {
		return fmt.Errorf("Delete filesystem %s error: %w", fsID, err)
	}

	return nil
}

// Expand expands volume size
func (p *NAS) Expand(ctx context.Context, fsName string, newSize int64) error {
	quota, err := p.cli.GetQuotaByFileSystemName(ctx, fsName)
	if err != nil {
		return fmt.Errorf("query quota error: %w", err)
	}
	if quota == nil || quota.Id == "" {
		return fmt.Errorf("quota %v does not contain id field", quota)
	}
	params := map[string]interface{}{"id": quota.Id}

	if quota.SpaceHardQuota != 0 && quota.SpaceHardQuota != quotaInvalidValue {
		params["space_hard_quota"] = newSize
	} else if quota.SpaceSoftQuota != 0 && quota.SpaceSoftQuota != quotaInvalidValue {
		params["space_soft_quota"] = newSize
	} else {
		return fmt.Errorf("quota %v does not contain space_hard_quota or space_soft_quota", quota)
	}

	err = p.cli.UpdateQuota(ctx, params)
	if err != nil {
		return fmt.Errorf("update quota error: %w", err)
	}
	return nil
}
