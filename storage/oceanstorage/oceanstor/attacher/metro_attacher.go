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

package attacher

import (
	"context"
	"errors"
	"fmt"

	"github.com/Huawei/eSDK_K8S_Plugin/v4/pkg/constants"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/utils"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/utils/log"
)

// MetroAttacher implements interface VolumeAttacherPlugin
type MetroAttacher struct {
	localAttacher  VolumeAttacherPlugin
	remoteAttacher VolumeAttacherPlugin
	protocol       string
}

// NewMetroAttacher inits a new metro attacher
func NewMetroAttacher(localAttacher, remoteAttacher VolumeAttacherPlugin, protocol string) *MetroAttacher {
	return &MetroAttacher{
		localAttacher:  localAttacher,
		remoteAttacher: remoteAttacher,
		protocol:       protocol,
	}
}

func (p *MetroAttacher) mergeMappingInfo(ctx context.Context,
	localMapping, remoteMapping map[string]interface{}) (
	map[string]interface{}, error) {
	if localMapping == nil && remoteMapping == nil {
		msg := "both storage site of HyperMetro are failed"
		log.AddContext(ctx).Errorln(msg)
		return nil, errors.New(msg)
	}

	if localMapping == nil {
		localMapping = remoteMapping
	} else if remoteMapping != nil {
		if p.protocol == constants.ProtocolIscsi {
			localPortals, _ := utils.GetValue[[]string](localMapping, "tgtPortals")
			remotePortals, _ := utils.GetValue[[]string](remoteMapping, "tgtPortals")
			localMapping["tgtPortals"] = append(localPortals, remotePortals...)

			localIQNs, _ := utils.GetValue[[]string](localMapping, "tgtIQNs")
			remoteIQNs, _ := utils.GetValue[[]string](remoteMapping, "tgtIQNs")
			localMapping["tgtIQNs"] = append(localIQNs, remoteIQNs...)

			localHostLUNs, _ := utils.GetValue[[]string](localMapping, "tgtHostLUNs")
			remoteHostLUNs, _ := utils.GetValue[[]string](remoteMapping, "tgtHostLUNs")
			localMapping["tgtHostLUNs"] = append(localHostLUNs, remoteHostLUNs...)
		} else if p.protocol == constants.ProtocolFC {
			localWWNs, _ := utils.GetValue[[]string](localMapping, "tgtWWNs")
			remoteWWNs, _ := utils.GetValue[[]string](remoteMapping, "tgtWWNs")
			localMapping["tgtWWNs"] = append(localWWNs, remoteWWNs...)

			localHostLUNs, _ := utils.GetValue[[]string](localMapping, "tgtHostLUNs")
			remoteHostLUNs, _ := utils.GetValue[[]string](remoteMapping, "tgtHostLUNs")
			localMapping["tgtHostLUNs"] = append(localHostLUNs, remoteHostLUNs...)
		} else if p.protocol == constants.ProtocolRoce ||
			p.protocol == constants.ProtocolRoceNVMe || p.protocol == constants.ProtocolTCPNVMe {
			localPortals, _ := utils.GetValue[[]string](localMapping, "tgtPortals")
			remotePortals, _ := utils.GetValue[[]string](remoteMapping, "tgtPortals")
			localMapping["tgtPortals"] = append(localPortals, remotePortals...)
		}
	}

	return localMapping, nil
}

// ControllerAttach attaches local and remote volume
func (p *MetroAttacher) ControllerAttach(ctx context.Context,
	lunName string,
	parameters map[string]interface{}) (map[string]interface{}, error) {
	remoteMapping, err := p.remoteAttacher.ControllerAttach(ctx, lunName, parameters)
	if err != nil {
		log.AddContext(ctx).Errorf("Attach hypermetro remote volume %s error: %v", lunName, err)
		return nil, err
	}

	localMapping, err := p.localAttacher.ControllerAttach(ctx, lunName, parameters)
	if err != nil {
		log.AddContext(ctx).Errorf("Attach hypermetro local volume %s error: %v", lunName, err)
		return nil, err
	}

	if p.isNVMeProtocol() {
		if err := p.ensureSubsystemSN(ctx, parameters); err != nil {
			log.AddContext(ctx).Errorf("Ensure subsystemSN consistency error: %v", err)
			return nil, err
		}
	}

	return p.mergeMappingInfo(ctx, localMapping, remoteMapping)
}

func (p *MetroAttacher) isNVMeProtocol() bool {
	return p.protocol == constants.ProtocolRoce ||
		p.protocol == constants.ProtocolRoceNVMe || p.protocol == constants.ProtocolTCPNVMe
}

func (p *MetroAttacher) ensureSubsystemSN(ctx context.Context, parameters map[string]interface{}) error {
	localSN := p.localAttacher.GetDeviceSN()
	log.AddContext(ctx).Infof("Ensuring subsystemSN consistency, localSN=%s", localSN)

	// Pre-check: query both sites' host subSystemSn first. If they are already
	// consistent (non-empty and equal), skip all UpdateHost calls to avoid
	// unnecessary REST PUTs and reduce the chance of races on the host record.
	remoteHostSN, remoteErr := p.remoteAttacher.GetHostSubsystemSN(ctx, parameters)
	if remoteErr != nil {
		return fmt.Errorf("get remote host subSystemSN failed, err: %w", remoteErr)
	}
	localHostSN, localErr := p.localAttacher.GetHostSubsystemSN(ctx, parameters)
	if localErr != nil {
		return fmt.Errorf("get local host subSystemSN failed, err: %w", localErr)
	}

	if remoteHostSN != "" && remoteHostSN == localHostSN {
		log.AddContext(ctx).Infof("Both hosts subSystemSn already consistent: %s, skip update",
			remoteHostSN)
		return nil
	}

	log.AddContext(ctx).Infof("SubsystemSN pre-check: remote=%s, local=%s, "+
		"will converge to localSN=%s", remoteHostSN, localHostSN, localSN)

	return p.EnsureSubsystemSN(ctx, parameters, localSN)
}

// ControllerDetach detaches local and remote volume
func (p *MetroAttacher) ControllerDetach(ctx context.Context,
	lunName string,
	parameters map[string]interface{}) (string, error) {
	rmtLunWWN, err := p.remoteAttacher.ControllerDetach(ctx, lunName, parameters)
	if err != nil {
		log.AddContext(ctx).Errorf("Detach hypermetro remote volume %s error: %v", lunName, err)
		return "", err
	}

	locLunWWN, err := p.localAttacher.ControllerDetach(ctx, lunName, parameters)
	if err != nil {
		log.AddContext(ctx).Errorf("Detach hypermetro local volume %s error: %v", lunName, err)
		return "", err
	}

	return p.mergeLunWWN(ctx, locLunWWN, rmtLunWWN)
}

func (p *MetroAttacher) mergeLunWWN(ctx context.Context, locLunWWN, rmtLunWWN string) (string, error) {
	if rmtLunWWN == "" && locLunWWN == "" {
		log.AddContext(ctx).Infoln("both storage site of HyperMetro are failed to get lun WWN")
		return "", nil
	}

	if locLunWWN == "" {
		locLunWWN = rmtLunWWN
	}
	return locLunWWN, nil
}

// GetTargetNVMePortals gets target nvme portals
func (p *MetroAttacher) GetTargetNVMePortals(ctx context.Context) ([]string, error) {
	var availablePortals []string
	localPortals, err := p.localAttacher.GetTargetNVMePortals(ctx)
	if err != nil {
		log.AddContext(ctx).Warningf("Get local roce portals error: %v", err)
	}
	availablePortals = append(availablePortals, localPortals...)

	remotePortals, err := p.remoteAttacher.GetTargetNVMePortals(ctx)
	if err != nil {
		log.AddContext(ctx).Warningf("Get remote roce portals error: %v", err)
	}
	availablePortals = append(availablePortals, remotePortals...)

	return availablePortals, nil
}

// GetDeviceSN returns the local attacher's device SN. MetroAttacher represents
// the local storage array's view, so the local attacher's SN is used.
func (p *MetroAttacher) GetDeviceSN() string {
	return p.localAttacher.GetDeviceSN()
}

// EnsureSubsystemSN ensures the host's subSystemSn on both the remote and local
// storage arrays. The remote subsystem SN is recorded on each array's host
// record so that cross-site path management works correctly.
func (p *MetroAttacher) EnsureSubsystemSN(ctx context.Context,
	parameters map[string]interface{}, expectedSN string) error {
	if err := p.remoteAttacher.EnsureSubsystemSN(ctx, parameters, expectedSN); err != nil {
		return fmt.Errorf("ensure remote subsystemSN failed: %w", err)
	}

	if err := p.localAttacher.EnsureSubsystemSN(ctx, parameters, expectedSN); err != nil {
		return fmt.Errorf("ensure local subsystemSN failed: %w", err)
	}

	return nil
}

// GetHostSubsystemSN returns the local host's current subSystemSn. When
// MetroAttacher is used as a single attacher, the local attacher's host view
// is authoritative for the consistency pre-check.
func (p *MetroAttacher) GetHostSubsystemSN(ctx context.Context,
	parameters map[string]interface{}) (string, error) {
	return p.localAttacher.GetHostSubsystemSN(ctx, parameters)
}

func (p *MetroAttacher) getLunInfo(ctx context.Context, lunName string) (map[string]interface{}, error) {
	rmtLun, err := p.remoteAttacher.getLunInfo(ctx, lunName)
	if err != nil {
		log.AddContext(ctx).Warningf("Get hyperMetro remote volume %s error: %v", lunName, err)
	}

	locLun, err := p.localAttacher.getLunInfo(ctx, lunName)
	if err != nil {
		log.AddContext(ctx).Warningf("Get hyperMetro local volume %s error: %v", lunName, err)
	}
	return p.mergeLunInfo(ctx, locLun, rmtLun)
}

func (p *MetroAttacher) mergeLunInfo(ctx context.Context,
	locLun, rmtLun map[string]interface{}) (map[string]interface{}, error) {
	if rmtLun == nil && locLun == nil {
		msg := "both storage site of HyperMetro are failed to get lun info"
		log.AddContext(ctx).Errorln(msg)
		return nil, errors.New(msg)
	}

	if locLun == nil {
		locLun = rmtLun
	}
	return locLun, nil
}
