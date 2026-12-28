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

// Package attacher provide base operations for volume attach
package attacher

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"

	"github.com/Huawei/eSDK_K8S_Plugin/v4/connector/fcnvme"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/csi/app"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/pkg/constants"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/storage/oceanstorage/base"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/utils"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/utils/iputils"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/utils/log"
)

const (
	splitIqnLength         = 6
	maxHostNameLengthForV5 = 31
	roceProtocolType       = "64"
	tcpProtocolType        = "16384"
)

// BaseAttacherClientInterface defines client interfaces need to be implemented for base attacher
type BaseAttacherClientInterface interface {
	base.FC
	base.Host
	base.Iscsi
	base.Mapping
	base.NVMe
}

// AttachmentManager provides base operations for attach
type AttachmentManager struct {
	Cli                    BaseAttacherClientInterface
	Protocol               string
	Invoker                string
	Portals                []string
	Alua                   map[string]interface{}
	AllowTruncatedHostname bool
}

// AttachmentManagerConfig defines the configurations of AttachmentManager
type AttachmentManagerConfig struct {
	Cli      BaseAttacherClientInterface
	Protocol string
	Invoker  string
	Portals  []string
	Alua     map[string]interface{}
	// Only Oceanstor V5 is allowed to use truncated hostname
	AllowTruncatedHostname bool
}

// NewAttachmentManager init a new AttachmentManager
func NewAttachmentManager(config AttachmentManagerConfig) *AttachmentManager {
	return &AttachmentManager{
		Cli:                    config.Cli,
		Protocol:               config.Protocol,
		Invoker:                config.Invoker,
		Portals:                config.Portals,
		Alua:                   config.Alua,
		AllowTruncatedHostname: config.AllowTruncatedHostname,
	}
}

func (p *AttachmentManager) getHostName(postfix string) string {
	return p.getHostNamePrefix() + postfix
}

func (p *AttachmentManager) getHostGroupName(postfix string) string {
	return fmt.Sprintf("k8s_%s_hostgroup_%s", p.Invoker, postfix)
}

func (p *AttachmentManager) getMappingName(postfix string) string {
	return fmt.Sprintf("k8s_%s_mapping_%s", p.Invoker, postfix)
}

// getHostNamePrefix returns the configured host name prefix, or "k8s_" as default.
func (p *AttachmentManager) getHostNamePrefix() string {
	prefix := app.GetGlobalConfig().HostNamePrefix
	if !app.GetGlobalConfig().HostNamePrefixSet {
		// In earlier versions, the fixed prefix is "k8s_"
		prefix = "k8s_"
	}
	return prefix
}

// GetHost gets an exist host or create a new host by host name from params.
// Lookup strategy: fullName first, then truncatedName fallback + initiator ownership
// verification → creation with fallback on name-too-long error.
func (p *AttachmentManager) GetHost(ctx context.Context,
	parameters map[string]any, toCreate bool) (map[string]any, error) {
	hostname, exist := parameters["HostName"].(string)
	if !exist {
		return nil, errors.New("hostname not found in parameters")
	}

	fullName, truncatedName := p.getHostName(hostname), ""
	if len(fullName) > maxHostNameLengthForV5 {
		truncatedName = fullName[:maxHostNameLengthForV5]
	}

	// Try fullName lookup
	host, err := p.Cli.GetHostByName(ctx, fullName)
	if err != nil {
		return nil, fmt.Errorf("get host %s by full name failed: %w", fullName, err)
	}
	if host != nil {
		return host, nil
	}

	// Try truncatedName fallback with initiator ownership verification
	if truncatedName != "" {
		host, err = p.lookupTruncatedHost(ctx, truncatedName, parameters, toCreate)
		if err != nil {
			return nil, err
		}
		if host != nil {
			return host, nil
		}
	}

	if !toCreate {
		return nil, nil
	}

	return p.createHostWithFallback(ctx, fullName, truncatedName)
}

// lookupTruncatedHost tries to find a host by truncated name with ownership verification.
// Returns:
//   - (host, nil): found and usable host
//   - (nil, nil): not found or belongs to another node (caller should proceed to creation)
//   - (nil, error): verification or lookup error
func (p *AttachmentManager) lookupTruncatedHost(ctx context.Context,
	truncatedName string, parameters map[string]any, toCreate bool) (map[string]any, error) {
	host, err := p.Cli.GetHostByName(ctx, truncatedName)
	if err != nil {
		return nil, fmt.Errorf("get host %s by truncated name failed: %w", truncatedName, err)
	}
	if host == nil {
		return nil, nil
	}

	log.AddContext(ctx).Infof("Truncated name of host %s exists, need to verify host ownership.", truncatedName)
	isReuse, verifyErr := p.isReuseHost(ctx, host, parameters)
	if verifyErr != nil {
		if toCreate {
			return nil, fmt.Errorf("cannot verify host ownership for %s: %w", truncatedName, verifyErr)
		}
		log.AddContext(ctx).Warningf("Verify host ownership failed for %s, degrade to use: %v",
			truncatedName, verifyErr)
		return host, nil
	}

	if isReuse {
		return host, nil
	}

	if toCreate {
		log.AddContext(ctx).Infof("Truncated name host %s belongs to another node, skip and create",
			truncatedName)
	}

	return nil, nil
}

// isReuseHost checks whether the given host belongs to the current node
// by verifying initiator ownership. Returns true if the host is owned by the
// current node or is empty (reusable). Returns false if the host belongs to
// another node. Returns error if initiator fetch fails.
func (p *AttachmentManager) isReuseHost(ctx context.Context,
	host map[string]any, parameters map[string]any) (bool, error) {
	hostID, ok := utils.GetValue[string](host, "ID")
	if !ok || hostID == "" {
		return false, fmt.Errorf("host ID is missing or not a string: %v", host["ID"])
	}

	switch p.Protocol {
	case constants.ProtocolIscsi:
		return p.verifyIscsiInitiatorOwnedByHost(ctx, hostID, parameters)
	case constants.ProtocolFC, constants.ProtocolFCNVMe:
		return p.verifyFCInitiatorOwnedByHost(ctx, hostID, parameters)
	case constants.ProtocolRoce, constants.ProtocolRoceNVMe, constants.ProtocolTCPNVMe:
		return p.verifyNVMeInitiatorHost(ctx, hostID, parameters)
	default:
		return true, nil
	}
}

func (p *AttachmentManager) verifyIscsiInitiatorOwnedByHost(ctx context.Context,
	hostID string, parameters map[string]any) (bool, error) {
	initiatorName, err := GetSingleInitiator(ctx, ISCSI, parameters)
	if err != nil {
		return false, err
	}

	initiator, err := p.Cli.GetIscsiInitiatorByID(ctx, initiatorName)
	if err != nil {
		return false, err
	}
	if len(initiator) == 0 {
		return false, nil
	}

	return whetherHostOwnedInitiator(initiator, hostID)
}

func (p *AttachmentManager) verifyFCInitiatorOwnedByHost(ctx context.Context,
	hostID string, parameters map[string]any) (bool, error) {
	fcInitiators, err := GetMultipleInitiators(ctx, FC, parameters)
	if err != nil {
		return false, err
	}

	// Per spec: any initiator matching any WWN = verified as owned.
	// A WWN bound to another host does not disprove ownership if another WWN matches.
	for _, wwn := range fcInitiators {
		initiator, err := p.Cli.GetFCInitiatorByID(ctx, wwn)
		if err != nil {
			return false, err
		}
		if len(initiator) == 0 {
			continue
		}

		owned, err := whetherHostOwnedInitiator(initiator, hostID)
		if err != nil {
			return false, err
		}

		if owned {
			return true, nil
		}
	}

	return false, nil
}

func (p *AttachmentManager) verifyNVMeInitiatorHost(ctx context.Context,
	hostID string, parameters map[string]any) (bool, error) {
	initiatorID, err := GetSingleInitiator(ctx, NVME, parameters)
	if err != nil {
		return false, err
	}

	initiator, err := p.Cli.GetInitiatorByID(ctx, initiatorID)
	if err != nil {
		return false, err
	}
	if len(initiator) == 0 {
		return false, nil
	}

	return whetherHostOwnedInitiator(initiator, hostID)
}

// whetherHostOwnedInitiator determines the ownership relationship of an initiator
// relative to the given hostID by checking ISFREE and PARENTID fields.
func whetherHostOwnedInitiator(initiator map[string]any, hostID string) (bool, error) {
	isFree, ok := utils.GetValue[string](initiator, "ISFREE")
	if !ok {
		return false, fmt.Errorf("initiator ISFREE field is not a string: %v", initiator["ISFREE"])
	}
	if isFree == "true" {
		return false, nil
	}

	parentID, ok := utils.GetValue[string](initiator, "PARENTID")
	if !ok {
		return false, fmt.Errorf("initiator PARENTID field is not a string: %v", initiator["PARENTID"])
	}
	if parentID == "" {
		return false, nil
	}

	if parentID == hostID {
		return true, nil
	}

	return false, nil
}

// createHostWithFallback tries to create a host with fullName first.
// If the storage returns HostNameTooLong error, falls back to truncatedName.
// Note: CreateHost in the client layer handles objectNameAlreadyExist by
// calling GetHostByName internally. For fullName this is correct (concurrent creation).
// For truncatedName, the returned host may belong to another node (collision).
func (p *AttachmentManager) createHostWithFallback(ctx context.Context,
	fullName, truncatedName string) (map[string]any, error) {
	if p.AllowTruncatedHostname && truncatedName != "" {
		log.AddContext(ctx).Infof("Create host %s failed with name too long, fallback to %s",
			fullName, truncatedName)
		host, err := p.Cli.CreateHost(ctx, truncatedName)
		if err != nil {
			return nil, fmt.Errorf("create host %s failed: %w", truncatedName, err)
		}
		return host, nil
	}

	host, err := p.Cli.CreateHost(ctx, fullName)
	if err == nil {
		return host, nil
	}

	return nil, fmt.Errorf("create host %s failed: %v", fullName, err)
}

// CreateMapping creates mapping by hostID
func (p *AttachmentManager) CreateMapping(ctx context.Context, hostID string) (string, error) {
	mappingName := p.getMappingName(hostID)
	mapping, err := p.Cli.GetMappingByName(ctx, mappingName)
	if err != nil {
		log.AddContext(ctx).Errorf("Get mapping by name %s error: %v", mappingName, err)
		return "", err
	}
	if mapping == nil {
		mapping, err = p.Cli.CreateMapping(ctx, mappingName)
		if err != nil {
			log.AddContext(ctx).Errorf("Create mapping %s error: %v", mappingName, err)
			return "", err
		}
	}

	return mapping["ID"].(string), nil
}

// CreateHostGroup creates or gets a host group, add host to the group and add the group to mapping
func (p *AttachmentManager) CreateHostGroup(ctx context.Context, hostID, mappingID string) error {
	var err error
	var hostGroup map[string]interface{}
	var hostGroupID string

	hostGroupsByHostID, err := p.Cli.QueryAssociateHostGroup(ctx, base.AssociateObjTypeHost, hostID)
	if err != nil {
		log.AddContext(ctx).Errorf("Query associated hostgroups of host %s error: %v",
			hostID, err)
		return err
	}

	hostGroupName := p.getHostGroupName(hostID)

	for _, i := range hostGroupsByHostID {
		group, ok := i.(map[string]interface{})
		if !ok {
			log.AddContext(ctx).Warningf("convert group to map failed, data: %v", i)
			continue
		}
		if group["NAME"].(string) == hostGroupName {
			hostGroupID, ok = group["ID"].(string)
			if !ok {
				log.AddContext(ctx).Warningf("convert hostGroupID to string failed, data: %v", group["ID"])
				continue
			}
			return p.addToHostGroupMapping(ctx, hostGroupName, hostGroupID, mappingID)
		}
	}

	hostGroup, err = p.Cli.GetHostGroupByName(ctx, hostGroupName)
	if err != nil {
		log.AddContext(ctx).Errorf("Get hostgroup by name %s error: %v", hostGroupName, err)
		return err
	}
	if hostGroup == nil {
		hostGroup, err = p.Cli.CreateHostGroup(ctx, hostGroupName)
		if err != nil {
			log.AddContext(ctx).Errorf("Create hostgroup %s error: %v", hostGroupName, err)
			return err
		}
	}

	hostGroupID, ok := hostGroup["ID"].(string)
	if !ok {
		return errors.New("createHostGroup failed, caused by not found hostGroup id")
	}

	err = p.Cli.AddHostToGroup(ctx, hostID, hostGroupID)
	if err != nil {
		log.AddContext(ctx).Errorf("Add host %s to hostgroup %s error: %v",
			hostID, hostGroupID, err)
		return err
	}

	return p.addToHostGroupMapping(ctx, hostGroupName, hostGroupID, mappingID)
}

func (p *AttachmentManager) addToHostGroupMapping(ctx context.Context, groupName, groupID, mappingID string) error {
	hostGroupsByMappingID, err := p.Cli.QueryAssociateHostGroup(ctx, base.AssociateObjTypeMapping, mappingID)
	if err != nil {
		log.AddContext(ctx).Errorf("Query associated host groups of mapping %s error: %v", mappingID, err)
		return err
	}

	for _, i := range hostGroupsByMappingID {
		group, ok := i.(map[string]interface{})
		if !ok {
			return fmt.Errorf("invalid group type. Expected 'map[string]interface{}', found %T", i)
		}
		if group["NAME"].(string) == groupName {
			return nil
		}
	}

	err = p.Cli.AddGroupToMapping(ctx, base.AssociateObjTypeHostGroup, groupID, mappingID)
	if err != nil {
		log.AddContext(ctx).Errorf("Add host group %s to mapping %s error: %v",
			groupID, mappingID, err)
		return err
	}

	return nil
}

func (p *AttachmentManager) getISCSIProperties(ctx context.Context, wwn, hostLunId string, parameters map[string]any) (
	map[string]interface{}, error) {
	validIPs, validIQNs, err := p.getValidISCSIProperties(ctx)
	if err != nil {
		return nil, err
	}

	tgtPortals, tgtIQNs, err := p.getTargetISCSIProperties(ctx, validIPs, validIQNs)
	if err != nil {
		return nil, err
	}

	lenPortals := len(tgtPortals)
	var tgtHostLUNs []string
	for i := 0; i < lenPortals; i++ {
		tgtHostLUNs = append(tgtHostLUNs, hostLunId)
	}

	return map[string]interface{}{
		"tgtPortals":  tgtPortals,
		"tgtIQNs":     tgtIQNs,
		"tgtHostLUNs": tgtHostLUNs,
		"tgtLunWWN":   wwn,
	}, nil
}

func (p *AttachmentManager) getFCProperties(ctx context.Context, wwn, hostLunId string, parameters map[string]any) (
	map[string]interface{}, error) {
	tgtWWNs, err := p.getTargetFCProperties(ctx, parameters)
	if err != nil {
		return nil, err
	}

	lenWWNs := len(tgtWWNs)
	var tgtHostLUNs []string
	for i := 0; i < lenWWNs; i++ {
		tgtHostLUNs = append(tgtHostLUNs, hostLunId)
	}

	return map[string]interface{}{
		"tgtLunWWN":   wwn,
		"tgtWWNs":     tgtWWNs,
		"tgtHostLUNs": tgtHostLUNs,
	}, nil
}

func (p *AttachmentManager) getFCNVMeProperties(ctx context.Context, wwn, hostLunId string, parameters map[string]any) (
	map[string]interface{}, error) {
	portWWNList, err := p.getTargetFCNVMeProperties(ctx, parameters)
	if err != nil {
		return nil, err
	}

	return map[string]interface{}{
		"portWWNList": portWWNList,
		"tgtLunGuid":  wwn,
	}, nil
}

func (p *AttachmentManager) getNVMeProperties(ctx context.Context, wwn, hostLunId string, parameters map[string]any) (
	map[string]interface{}, error) {
	tgtPortals, err := p.GetTargetNVMePortals(ctx)
	if err != nil {
		return nil, err
	}

	return map[string]interface{}{
		"tgtPortals": tgtPortals,
		"tgtLunGuid": wwn,
	}, nil
}

// GetMappingProperties gets the mapping properties
func (p *AttachmentManager) GetMappingProperties(ctx context.Context,
	wwn, hostLunId string, parameters map[string]interface{}) (map[string]interface{}, error) {
	var err error
	result := map[string]interface{}{}

	if p.Protocol == constants.ProtocolIscsi {
		result, err = p.getISCSIProperties(ctx, wwn, hostLunId, parameters)
	} else if p.Protocol == constants.ProtocolFC {
		result, err = p.getFCProperties(ctx, wwn, hostLunId, parameters)
	} else if p.Protocol == constants.ProtocolFCNVMe {
		result, err = p.getFCNVMeProperties(ctx, wwn, hostLunId, parameters)
	} else if p.Protocol == constants.ProtocolRoce || p.Protocol == constants.ProtocolRoceNVMe ||
		p.Protocol == constants.ProtocolTCPNVMe {
		result, err = p.getNVMeProperties(ctx, wwn, hostLunId, parameters)
	} else {
		return nil, utils.Errorf(ctx, "UnSupport protocol %s", p.Protocol)
	}

	if err != nil {
		return nil, err
	}

	result["protocol"] = p.Protocol
	return result, nil
}

func (p *AttachmentManager) getValidISCSIProperties(ctx context.Context) (map[string]bool, map[string]string, error) {
	ports, err := p.Cli.GetIscsiTgtPort(ctx)
	if err != nil {
		log.AddContext(ctx).Errorf("Get iSCSI tgt port error: %v", err)
		return nil, nil, err
	}
	if ports == nil {
		msg := "no iSCSI tgt port exist"
		log.AddContext(ctx).Errorln(msg)
		return nil, nil, errors.New(msg)
	}

	validIPs := map[string]bool{}
	validIQNs := map[string]string{}
	for _, i := range ports {
		port, ok := i.(map[string]interface{})
		if !ok {
			log.AddContext(ctx).Warningf("convert port to map failed, data: %v", i)
			continue
		}
		portID, ok := port["ID"].(string)
		if !ok {
			log.AddContext(ctx).Warningf("convert portID to string failed, data: %v", port["ID"])
			continue
		}
		portIqn := strings.Split(strings.Split(portID, ",")[0], "+")[1]
		splitIqn := strings.SplitN(portIqn, ":", splitIqnLength)

		if len(splitIqn) < splitIqnLength {
			continue
		}
		wrapper := iputils.NewIPDomainWrapper(splitIqn[splitIqnLength-1])
		if wrapper == nil {
			continue
		}

		validIPs[wrapper.String()] = true
		validIQNs[wrapper.String()] = portIqn
	}

	return validIPs, validIQNs, nil
}

func (p *AttachmentManager) getTargetISCSIProperties(ctx context.Context, validIPs map[string]bool,
	validIQNs map[string]string) ([]string, []string, error) {
	var tgtPortals []string
	var tgtIQNs []string
	for _, portal := range p.Portals {
		wrapper := iputils.NewIPDomainWrapper(portal)
		if wrapper == nil || !validIPs[wrapper.String()] {
			log.AddContext(ctx).Warningf("ISCSI portal %s is not valid", portal)
			continue
		}

		formatIP := fmt.Sprintf("%s:3260", wrapper.GetFormatPortalIP())
		tgtPortals = append(tgtPortals, formatIP)
		tgtIQNs = append(tgtIQNs, validIQNs[wrapper.String()])
	}

	if len(tgtPortals) == 0 {
		return nil, nil, utils.Errorf(ctx, "All config portal %s is not valid", p.Portals)
	}

	return tgtPortals, tgtIQNs, nil
}

// GetTargetNVMePortals gets target nvme portals
func (p *AttachmentManager) GetTargetNVMePortals(ctx context.Context) ([]string, error) {
	var availablePortals []string
	for _, portal := range p.Portals {
		ip := net.ParseIP(portal).String()
		nvmePortal, err := p.Cli.GetPortalByIP(ctx, ip)
		if err != nil {
			log.AddContext(ctx).Errorf("Get NVMe tgt portal error: %v", err)
			return nil, err
		}

		if nvmePortal == nil {
			log.AddContext(ctx).Warningf("the config portal %s does not exist.", ip)
			continue
		}

		supportProtocol, exist := nvmePortal["SUPPORTPROTOCOL"].(string)
		if !exist {
			msg := "current storage does not support NVMe"
			log.AddContext(ctx).Errorln(msg)
			return nil, errors.New(msg)
		}

		switch p.Protocol {
		case constants.ProtocolRoce, constants.ProtocolRoceNVMe:
			if supportProtocol != roceProtocolType {
				log.AddContext(ctx).Warningf("the config portal %s does not support NVME_over_RoCE.", ip)
				continue
			}
		case constants.ProtocolTCPNVMe:
			if supportProtocol != tcpProtocolType {
				log.AddContext(ctx).Warningf("the config portal %s does not support NVME_over_TCP.", ip)
				continue
			}
		default:
			log.AddContext(ctx).Warningf("protocol %s is not supported for NVMe", p.Protocol)
		}

		availablePortals = append(availablePortals, ip)
	}

	if len(availablePortals) == 0 {
		msg := fmt.Sprintf("All config portal %s is not valid", p.Portals)
		log.AddContext(ctx).Errorln(msg)
		return nil, errors.New(msg)
	}

	return availablePortals, nil
}

func (p *AttachmentManager) getTargetFCNVMeProperties(ctx context.Context,
	parameters map[string]interface{}) ([]fcnvme.PortWWNPair, error) {
	fcInitiators, err := GetMultipleInitiators(ctx, FC, parameters)
	if err != nil {
		log.AddContext(ctx).Errorf("Get fc initiator error:%v", err)
		return nil, err
	}

	var ret []fcnvme.PortWWNPair
	for _, hostInitiator := range fcInitiators {
		tgtWWNs, err := p.Cli.GetFCTargetWWNs(ctx, hostInitiator)
		if err != nil {
			return nil, err
		}

		for _, tgtWWN := range tgtWWNs {
			ret = append(ret, fcnvme.PortWWNPair{InitiatorPortWWN: hostInitiator, TargetPortWWN: tgtWWN})
		}
	}

	log.AddContext(ctx).Infof("Get target fc-nvme properties:%#v", ret)
	return ret, nil
}

func (p *AttachmentManager) getTargetFCProperties(ctx context.Context, parameters map[string]any) ([]string, error) {
	fcInitiators, err := GetMultipleInitiators(ctx, FC, parameters)
	if err != nil {
		log.AddContext(ctx).Errorf("Get fc initiator error: %v", err)
		return nil, err
	}

	validTgtWWNs := make(map[string]bool)
	for _, wwn := range fcInitiators {
		tgtWWNs, err := p.Cli.GetFCTargetWWNs(ctx, wwn)
		if err != nil {
			return nil, err
		}

		if tgtWWNs == nil {
			continue
		}

		for _, tgtWWN := range tgtWWNs {
			validTgtWWNs[tgtWWN] = true
		}
	}

	var tgtWWNs []string
	for tgtWWN := range validTgtWWNs {
		tgtWWNs = append(tgtWWNs, tgtWWN)
	}

	if len(tgtWWNs) == 0 {
		msg := fmt.Sprintf("There is no available target wwn of host initiators %v in storage.", fcInitiators)
		log.AddContext(ctx).Errorln(msg)
		return nil, errors.New(msg)
	}

	return tgtWWNs, nil
}

// AttachISCSI generates the relationship between iscsi initiator and host
func (p *AttachmentManager) AttachISCSI(ctx context.Context,
	hostID string, parameters map[string]interface{}) (map[string]interface{}, error) {
	name, err := GetSingleInitiator(ctx, ISCSI, parameters)
	if err != nil {
		log.AddContext(ctx).Errorf("Get ISCSI initiator name error: %v", err)
		return nil, err
	}

	initiator, err := p.Cli.GetIscsiInitiator(ctx, name)
	if err != nil {
		log.AddContext(ctx).Errorf("Get ISCSI initiator %s error: %v", name, err)
		return nil, err
	}

	if initiator == nil {
		initiator, err = p.Cli.AddIscsiInitiator(ctx, name)
		if err != nil {
			log.AddContext(ctx).Errorf("Add initiator %s error: %v", name, err)
			return nil, err
		}
	}

	isFree, freeExist := initiator["ISFREE"].(string)
	if !freeExist {
		log.AddContext(ctx).Warningf("convert isFree to string failed, data: %v", initiator["ISFREE"])
	}
	parent, parentExist := initiator["PARENTID"].(string)
	if !parentExist {
		log.AddContext(ctx).Warningf("convert parentID to string failed, data: %v", initiator["PARENTID"])
	}
	if freeExist && isFree == "true" {
		err := p.Cli.AddIscsiInitiatorToHost(ctx, name, hostID)
		if err != nil {
			log.AddContext(ctx).Errorf("Add ISCSI initiator %s to host %s error: %v", name, hostID, err)
			return nil, err
		}
	} else if parentExist && parent != hostID {
		msg := fmt.Sprintf("ISCSI initiator %s is already associated to another host %s", name, parent)
		log.AddContext(ctx).Errorln(msg)
		return nil, errors.New(msg)
	}

	return initiator, nil
}

// AttachFC generates the relationship between fc initiator and host
func (p *AttachmentManager) AttachFC(ctx context.Context,
	hostID string, parameters map[string]interface{}) ([]map[string]interface{}, error) {
	fcInitiators, err := GetMultipleInitiators(ctx, FC, parameters)
	if err != nil {
		log.AddContext(ctx).Errorf("Get fc initiator error: %v", err)
		return nil, err
	}

	var addWWNs []string
	var hostInitiators []map[string]interface{}

	for _, wwn := range fcInitiators {
		initiator, err := p.Cli.GetFCInitiator(ctx, wwn)
		if err != nil {
			log.AddContext(ctx).Errorf("Get FC initiator %s error: %v", wwn, err)
			return nil, err
		}
		if initiator == nil {
			log.AddContext(ctx).Warningf("FC initiator %s does not exist", wwn)
			continue
		}

		status, exist := initiator["RUNNINGSTATUS"].(string)
		if !exist || status != "27" {
			log.AddContext(ctx).Warningf("FC initiator %s is not online", wwn)
			continue
		}

		isFree, freeExist := initiator["ISFREE"].(string)
		if !freeExist {
			log.AddContext(ctx).Warningf("convert isFree to string failed, data: %v", initiator["ISFREE"])
		}
		parent, parentExist := initiator["PARENTID"].(string)
		if !parentExist {
			log.AddContext(ctx).Warningf("convert parentID to string failed, data: %v", initiator["PARENTID"])
		}

		if freeExist && isFree == "true" {
			addWWNs = append(addWWNs, wwn)
		} else if parentExist && parent != hostID {
			msg := fmt.Sprintf("FC initiator %s is already associated to another host %s", wwn, parent)
			log.AddContext(ctx).Errorln(msg)
			return nil, errors.New(msg)
		}

		hostInitiators = append(hostInitiators, initiator)
	}

	if len(hostInitiators) == 0 {
		return nil, fmt.Errorf("no valid FC initiator found for host %s", hostID)
	}

	for _, wwn := range addWWNs {
		err := p.Cli.AddFCInitiatorToHost(ctx, wwn, hostID)
		if err != nil {
			log.AddContext(ctx).Errorf("Add initiator %s to host %s error: %v", wwn, hostID, err)
			return nil, err
		}
	}

	return hostInitiators, nil
}

// AttachNVMe generates the relationship between nvme initiator and host
func (p *AttachmentManager) AttachNVMe(ctx context.Context,
	hostID string, parameters map[string]interface{}) (map[string]interface{}, error) {
	initiatorId, err := GetSingleInitiator(ctx, NVME, parameters)
	if err != nil {
		log.AddContext(ctx).Errorf("Get NVMe initiator id error: %v", err)
		return nil, err
	}

	initiator, err := p.Cli.GetInitiatorByID(ctx, initiatorId)
	if err != nil {
		log.AddContext(ctx).Errorf("Get NVMe initiator %s error: %v", initiatorId, err)
		return nil, err
	}

	if len(initiator) == 0 {
		initiator, err = p.Cli.AddInitiator(ctx, initiatorId)
		if err != nil {
			log.AddContext(ctx).Errorf("Add initiator %s error: %v", initiatorId, err)
			return nil, err
		}
	}

	isFree, freeExist := initiator["ISFREE"].(string)
	if !freeExist {
		log.AddContext(ctx).Warningf("convert isFree to string failed, data: %v", initiator["ISFREE"])
	}
	parent, parentExist := initiator["PARENTID"].(string)
	if !parentExist {
		log.AddContext(ctx).Warningf("convert parentID to string failed, data: %v", initiator["PARENTID"])
	}
	if freeExist && isFree == "true" {
		err := p.Cli.AddInitiatorToHost(ctx, initiatorId, hostID)
		if err != nil {
			log.AddContext(ctx).Errorf("Add NVMe initiator %s to host %s error: %v", initiatorId, hostID, err)
			return nil, err
		}
	} else if parentExist && parent != hostID {
		msg := fmt.Sprintf("NVMe initiator %s is already associated to another host %s", initiatorId, parent)
		log.AddContext(ctx).Errorln(msg)
		return nil, errors.New(msg)
	}

	return initiator, nil
}
