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

package volume

import (
	"context"
	"fmt"
	"strconv"

	"github.com/Huawei/eSDK_K8S_Plugin/v4/pkg/constants"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/storage/fusionstorage/client"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/storage/fusionstorage/smartx"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/utils"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/utils/flow"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/utils/log"
)

const (
	// SCSITYPE defines scsi type
	SCSITYPE = 0

	// ISCSITYPE defines iscsi type
	ISCSITYPE = 1

	snapshotRandBase = 10000000000
)

// SAN provides san storage client
type SAN struct {
	cli client.IRestClient
}

// NewSAN inits a new san client
func NewSAN(cli client.IRestClient) *SAN {
	return &SAN{
		cli: cli,
	}
}

func (p *SAN) getQoS(ctx context.Context, params map[string]interface{}) error {
	if v, exist := params["qos"].(string); exist && v != "" {
		qos, err := smartx.VerifyQos(ctx, v)
		if err != nil {
			return fmt.Errorf("verify qos %s error: %w", v, err)
		}
		params["qos"] = qos
	}

	return nil
}

func (p *SAN) preCreate(ctx context.Context, params map[string]interface{}) error {
	name, ok := params["name"].(string)
	if !ok {
		return fmt.Errorf("convert sanName to string failed, data: %v", name)
	}
	params["name"] = utils.GetFusionStorageLunName(name)

	if v, exist := params["storagepool"].(string); exist {
		pool, err := p.cli.GetPoolByName(ctx, v)
		if err != nil {
			return fmt.Errorf("get storage pool %s error: %w", v, err)
		}
		if pool == nil {
			return fmt.Errorf("storage pool %s doesn't exist", v)
		}

		poolId, ok := utils.GetValue[float64](pool, "poolId")
		if !ok {
			return fmt.Errorf("storage pool %s doesn't contain valid poolId: [%v]", v, pool["poolId"])
		}
		params["poolId"] = int64(poolId)
	}

	if v, exist := params["sourcevolumename"].(string); exist && v != "" {
		params["clonefrom"] = utils.GetFusionStorageLunName(v)
	} else if v, exist := params["sourcesnapshotname"].(string); exist && v != "" {
		params["fromSnapshot"] = utils.GetFusionStorageSnapshotName(v)
	} else if v, exist := params["clonefrom"].(string); exist && v != "" {
		params["clonefrom"] = utils.GetFusionStorageLunName(v)
	}

	err := p.getQoS(ctx, params)
	if err != nil {
		return err
	}
	log.AddContext(ctx).Infof("params is %v", params)
	return nil
}

// Create creates lun volume
func (p *SAN) Create(ctx context.Context, params map[string]interface{}) (utils.Volume, error) {
	err := p.preCreate(ctx, params)
	if err != nil {
		return nil, err
	}

	taskflow := flow.NewTaskFlow(ctx, "Create-FusionStorage-LUN-Volume")
	taskflow.AddTask("Create-LUN", p.createLun, p.revertLun)
	taskflow.AddTask("Create-QoS", p.createQoS, nil)

	res, err := taskflow.Run(params)
	if err != nil {
		taskflow.Revert()
		return nil, err
	}

	return p.prepareVolObj(ctx, params, res)
}

func (p *SAN) prepareVolObj(ctx context.Context, params, res map[string]interface{}) (utils.Volume, error) {
	volName, ok := params["name"].(string)
	if !ok {
		return nil, fmt.Errorf("expecting string for volume name, received type %T", params["name"])
	}

	volObj := utils.NewVolume(volName)
	if lunWWN, ok := res["lunWWN"].(string); ok {
		volObj.SetLunWWN(lunWWN)
	}

	capacity := utils.GetValueOrFallback(params, "capacity", int64(0))
	volObj.SetSize(utils.TransK8SCapacity(capacity, constants.FusionAllocUnitBytes))

	return volObj, nil
}

func (p *SAN) createLun(ctx context.Context,
	params, taskResult map[string]interface{}) (map[string]interface{}, error) {
	name, ok := params["name"].(string)
	if !ok {
		return nil, fmt.Errorf("convert sanName to string failed, data: %v", params["name"])
	}
	vol, err := p.cli.GetVolumeByName(ctx, name)
	if err != nil {
		return nil, fmt.Errorf("get LUN %s error: %w", name, err)
	}

	if vol == nil {
		if _, exist := params["clonefrom"]; exist {
			err = p.clone(ctx, params)
		} else if _, exist := params["fromSnapshot"]; exist {
			err = p.createFromSnapshot(ctx, params)
		} else {
			err = p.cli.CreateVolume(ctx, params)
		}
	}

	if err != nil {
		return nil, fmt.Errorf("create LUN %s error: %w", name, err)
	}

	return map[string]interface{}{
		"volumeName": name,
	}, nil
}

func (p *SAN) clone(ctx context.Context, params map[string]interface{}) error {
	cloneFrom, ok := params["clonefrom"].(string)
	if !ok {
		return fmt.Errorf("convert cloneFrom to string failed, data: %v", params["clonefrom"])
	}
	srcVol, err := p.cli.GetVolumeByName(ctx, cloneFrom)
	if err != nil {
		return fmt.Errorf("get clone src vol %s error: %w", cloneFrom, err)
	}
	if srcVol == nil {
		return fmt.Errorf("clone src vol %s does not exist", cloneFrom)
	}

	volCapacity, ok := params["capacity"].(int64)
	if !ok {
		log.AddContext(ctx).Warningf("convert volCapacity to int64 failed, data: %v", params["capacity"])
	}
	if volCapacity < int64(srcVol["volSize"].(float64)) {
		return fmt.Errorf("clone vol capacity must be >= src %s", cloneFrom)
	}

	snapshotName := fmt.Sprintf("k8s_vol_%s_snap_%d", cloneFrom, utils.RandomInt(snapshotRandBase))

	err = p.cli.CreateSnapshot(ctx, snapshotName, cloneFrom)
	if err != nil {
		return fmt.Errorf("create snapshot %s error: %w", snapshotName, err)
	}

	defer func() {
		p.cli.DeleteSnapshot(ctx, snapshotName)
	}()

	volName, ok := params["name"].(string)
	if !ok {
		return fmt.Errorf("convert volName to string failed, data: %v", params["name"])
	}
	err = p.cli.CreateVolumeFromSnapshot(ctx, volName, volCapacity, snapshotName)
	if err != nil {
		return fmt.Errorf("create volume %s from %s error: %w", volName, snapshotName, err)
	}

	return nil
}

func (p *SAN) createFromSnapshot(ctx context.Context, params map[string]interface{}) error {
	srcSnapshotName, ok := params["fromSnapshot"].(string)
	if !ok {
		return fmt.Errorf("convert srcSnapshotName to string failed, data: %v", params["fromSnapshot"])
	}
	srcSnapshot, err := p.cli.GetSnapshotByName(ctx, srcSnapshotName)
	if err != nil {
		return fmt.Errorf("get clone src snapshot %s error: %w", srcSnapshotName, err)
	}
	if srcSnapshot == nil {
		return fmt.Errorf("src snapshot %s does not exist", srcSnapshotName)
	}

	volCapacity, ok := params["capacity"].(int64)
	if !ok {
		log.AddContext(ctx).Warningf("convert volCapacity to int64 failed, data: %v", params["capacity"])
	}
	if volCapacity < int64(srcSnapshot["snapshotSize"].(float64)) {
		return fmt.Errorf("clone vol capacity must be >= src snapshot %s", srcSnapshotName)
	}

	volName, ok := params["name"].(string)
	if !ok {
		return fmt.Errorf("convert volName to string failed, data: %v", params["name"])
	}
	err = p.cli.CreateVolumeFromSnapshot(ctx, volName, volCapacity, srcSnapshotName)
	if err != nil {
		return fmt.Errorf("clone snapshot %s to %s error: %w", srcSnapshotName, volName, err)
	}

	return nil
}

func (p *SAN) revertLun(ctx context.Context, taskResult map[string]interface{}) error {
	volName, exist := taskResult["volumeName"].(string)
	if !exist || volName == "" {
		return nil
	}
	err := p.cli.DeleteVolume(ctx, volName)
	return err
}

func (p *SAN) createQoS(ctx context.Context, params, taskResult map[string]interface{}) (
	map[string]interface{}, error) {

	qos, exist := params["qos"].(map[string]int)
	if !exist {
		return nil, nil
	}

	volName, ok := taskResult["volumeName"].(string)
	if !ok {
		return nil, fmt.Errorf("convert volName to string failed, data: %v", taskResult["volumeName"])
	}
	qosName, err := p.cli.GetQoSNameByVolume(ctx, volName)
	if err != nil {
		return nil, err
	}

	if qosName == "" {
		smartQos := smartx.NewQoS(p.cli)
		qosName, err = smartQos.AddQoS(ctx, volName, qos)
		if err != nil {
			return nil, fmt.Errorf("create qos %v for lun %s error: %w", qos, volName, err)
		}
	}

	return map[string]interface{}{
		"QosName": qosName,
	}, nil
}

// Query queries volume by name
func (p *SAN) Query(ctx context.Context, name string) (utils.Volume, error) {
	vol, err := p.cli.GetVolumeByName(ctx, name)
	if err != nil {
		return nil, fmt.Errorf("get volume by name %s error: %w", name, err)
	}

	if vol == nil {
		return nil, fmt.Errorf("lun %s to query does not exist", name)
	}

	volObj := utils.NewVolume(name)
	if lunWWN, ok := vol["wwn"].(string); ok {
		volObj.SetLunWWN(lunWWN)
	}

	// set the size, need to trans MiB to Bytes
	capacity := int64(vol["volSize"].(float64))
	volObj.SetSize(utils.TransK8SCapacity(capacity, constants.FusionAllocUnitBytes))
	return volObj, nil
}

// Delete deletes volume by name
func (p *SAN) Delete(ctx context.Context, name string) error {
	vol, err := p.cli.GetVolumeByName(ctx, name)
	if err != nil {
		return fmt.Errorf("get volume by name %s error: %w", name, err)
	}
	if vol == nil {
		log.AddContext(ctx).Warningf("Volume %s doesn't exist while trying to delete it", name)
		return nil
	}

	smartQos := smartx.NewQoS(p.cli)
	err = smartQos.RemoveQoS(ctx, name)
	if err != nil {
		return fmt.Errorf("remove QoS of volume %s error: %w", name, err)
	}

	return p.cli.DeleteVolume(ctx, name)
}

// Expand expands volume size
func (p *SAN) Expand(ctx context.Context, name string, newSize int64) (bool, error) {
	lun, err := p.cli.GetVolumeByName(ctx, name)
	if err != nil {
		return false, fmt.Errorf("get lun by name %s error: %w", name, err)
	}
	if lun == nil {
		return false, fmt.Errorf("lun %s to expand does not exist", name)
	}

	isAttached := int64(lun["volType"].(float64)) == SCSITYPE || int64(lun["volType"].(float64)) == ISCSITYPE
	curSize := int64(lun["volSize"].(float64))
	if newSize == curSize {
		log.AddContext(ctx).Infof("the size of lun %s has not changed and the current size is %d",
			name, newSize)
		return isAttached, nil
	} else if newSize < curSize {
		return false, fmt.Errorf("lun %s newSize %d must be greater than or equal to curSize %d",
			name, newSize, curSize)
	}

	expandTask := flow.NewTaskFlow(ctx, "Expand-LUN-Volume")
	expandTask.AddTask("Expand-PreCheck-Capacity", p.preExpandCheckCapacity, nil)
	expandTask.AddTask("Expand-Local-Lun", p.expandLocalLun, nil)

	params := map[string]interface{}{
		"lunName":       lun["volName"].(string),
		"size":          newSize,
		"expandSize":    newSize - curSize,
		"localParentId": int64(lun["poolId"].(float64)),
	}
	_, err = expandTask.Run(params)
	return isAttached, err
}

func (p *SAN) preExpandCheckCapacity(ctx context.Context,
	params, taskResult map[string]interface{}) (map[string]interface{}, error) {
	// check the local pool
	localParentId, ok := params["localParentId"].(int64)
	if !ok {
		return nil, fmt.Errorf("convert localParentId to string failed, data: %v", params["localParentId"])
	}
	pool, err := p.cli.GetPoolById(ctx, localParentId)
	if err != nil {
		return nil, fmt.Errorf("get storage pool %v info error: %w", localParentId, err)
	}
	if pool == nil {
		return nil, fmt.Errorf("storage pool %v does not exist", localParentId)
	}

	return nil, nil
}

func (p *SAN) expandLocalLun(ctx context.Context,
	params, taskResult map[string]interface{}) (map[string]interface{}, error) {
	lunName, ok := params["lunName"].(string)
	if !ok {
		return nil, fmt.Errorf("convert lunName to string failed, data: %v", params["lunName"])
	}
	newSize, ok := params["size"].(int64)
	if !ok {
		return nil, fmt.Errorf("convert newSize to int64 failed, data: %v", params["size"])
	}

	err := p.cli.ExtendVolume(ctx, lunName, newSize)
	if err != nil {
		return nil, fmt.Errorf("expand volume %s error: %w", lunName, err)
	}

	return nil, nil
}

// CreateSnapshot creates lun snapshot
func (p *SAN) CreateSnapshot(ctx context.Context,
	lunName, snapshotName string) (map[string]interface{}, error) {
	lun, err := p.cli.GetVolumeByName(ctx, lunName)
	if err != nil {
		return nil, fmt.Errorf("get lun by name %s error: %w", lunName, err)
	} else if lun == nil {
		return nil, fmt.Errorf("create snapshot from Lun %s does not exist", lunName)
	}

	snapshot, err := p.cli.GetSnapshotByName(ctx, snapshotName)
	if err != nil {
		return nil, fmt.Errorf("get lun snapshot by name %s error: %w", snapshotName, err)
	}

	if snapshot != nil {
		if snapshot["fatherName"].(string) != lunName {
			return nil, fmt.Errorf("snapshot %s is already exist, but the parent LUN %s is incompatible",
				snapshotName, lunName)
		} else {
			snapshotSize := int64(snapshot["snapshotSize"].(float64)) * 1024 * 1024
			return map[string]interface{}{
				"CreationTime": utils.ParseIntWithDefault(snapshot["createTime"].(string), 10, 64, 0),
				"SizeBytes":    snapshotSize,
				"ParentID":     strconv.FormatInt(int64(lun["volId"].(float64)), 10),
			}, nil
		}
	}

	taskflow := flow.NewTaskFlow(ctx, "Create-LUN-Snapshot")
	taskflow.AddTask("Create-Snapshot", p.createSnapshot, nil)

	_, err = taskflow.Run(map[string]interface{}{
		"lunName":      lunName,
		"snapshotName": snapshotName,
	})
	if err != nil {
		taskflow.Revert()
		return nil, err
	}

	snapshot, err = p.cli.GetSnapshotByName(ctx, snapshotName)
	if err != nil {
		return nil, fmt.Errorf("get lun snapshot by name %s error: %w", snapshotName, err)
	}

	snapshotCreated := utils.ParseIntWithDefault(snapshot["createTime"].(string), 10, 64, 0)
	snapshotSize := int64(snapshot["snapshotSize"].(float64)) * 1024 * 1024
	return map[string]interface{}{
		"CreationTime": snapshotCreated,
		"SizeBytes":    snapshotSize,
		"ParentID":     strconv.FormatInt(int64(lun["volId"].(float64)), 10),
	}, nil
}

// DeleteSnapshot deletes lun snapshot
func (p *SAN) DeleteSnapshot(ctx context.Context, snapshotName string) error {
	snapshot, err := p.cli.GetSnapshotByName(ctx, snapshotName)
	if err != nil {
		return fmt.Errorf("get lun snapshot by name %s error: %w", snapshotName, err)
	}

	if snapshot == nil {
		log.AddContext(ctx).Infof("Lun snapshot %s to delete does not exist", snapshotName)
		return nil
	}

	err = p.cli.DeleteSnapshot(ctx, snapshotName)
	if err != nil {
		return fmt.Errorf("delete snapshot %s error: %w", snapshotName, err)
	}

	return nil
}

func (p *SAN) createSnapshot(ctx context.Context,
	params, taskResult map[string]interface{}) (map[string]interface{}, error) {
	lunName, ok := params["lunName"].(string)
	if !ok {
		log.AddContext(ctx).Warningf("convert lunName to string failed, data: %v", params["lunName"])
	}
	snapshotName, ok := params["snapshotName"].(string)
	if !ok {
		log.AddContext(ctx).Warningf("convert snapshotName to string failed, data: %v", params["snapshotName"])
	}
	err := p.cli.CreateSnapshot(ctx, snapshotName, lunName)
	if err != nil {
		return nil, fmt.Errorf("create snapshot %s for lun %s error: %w", snapshotName, lunName, err)
	}

	return map[string]interface{}{
		"snapshotName": params["snapshotName"].(string),
	}, nil
}
