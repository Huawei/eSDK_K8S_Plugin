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

package scanner

import (
	"context"
	"errors"
	"fmt"

	"github.com/Huawei/eSDK_K8S_Plugin/v4/connector"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/connector/nvme"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/pkg/constants"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/utils/log"
)

// NVMeScanner implements Interface for NVMe devices.
type NVMeScanner struct{}

var nvmeTransportMap = map[string]string{
	constants.ProtocolRoce:     "rdma",
	constants.ProtocolRoceNVMe: "rdma",
	constants.ProtocolTCPNVMe:  "tcp",
}

// Scan discovers, connects, and rescans NVMe namespaces for the given LUN info.
//
// The connect phase is delegated to nvme.EnsureConnected, which performs a
// session pre-check (GetExistSessions) to skip already-connected portals —
// aligning NVMe scanner behavior with the iSCSI scanner (which uses
// getAllISCSISession) and with the NodeStageVolume NVMe path (which uses
// getExistSessions). This avoids redundant nvme connect calls and relies on
// session state rather than connect-command output tolerance as the primary
// already-connected signal.
func (s *NVMeScanner) Scan(ctx context.Context, lunInfo interface{}) error {
	info, ok := lunInfo.(NVMeLunInfo)
	if !ok {
		return fmt.Errorf("invalid lunInfo type for NVMeScanner: %T", lunInfo)
	}

	transport, ok := nvmeTransportMap[info.Protocol]
	if !ok {
		return fmt.Errorf("unsupported NVMe protocol: %s", info.Protocol)
	}

	// Phase 1: session pre-check + connect (if EnableRoCEConnect is true).
	// targetNQNs is filled for all portals (connected or newly connected),
	// fixing the previous Phase 2 empty-NQN bug.
	targetNQNs, err := nvme.EnsureConnected(ctx, info.TgtPortals, transport)
	if err != nil {
		return err
	}

	// Phase 2: ns-rescan via GetNVMeSnapshot (sysfs, falls back to nvme list-subsys) →
	// GetSubSysPaths → GetSubSysPort → DoScanNVMeDevice
	nvmeConnectInfo, err := connector.GetNVMeSnapshot(ctx)
	if err != nil {
		log.AddContext(ctx).Errorf("Get NVMe subsystem info error: %v", err)
		return err
	}

	var scanErrs []error
	for _, portal := range info.TgtPortals {
		nqn := targetNQNs[portal]
		if nqn == "" {
			// EnsureConnected did not connect this portal and no existing
			// session was found. This happens when EnableRoCEConnect=false and
			// the portal is not yet connected. Skip with a warning so the
			// caller is aware the portal was not scanned.
			log.AddContext(ctx).Warningf("Skip portal %s: not connected and NQN is empty "+
				"(EnableRoCEConnect may be false)", portal)
			continue
		}

		subPaths := nvme.GetSubSysPaths(ctx, nvmeConnectInfo, nqn)
		devicePort := nvme.GetSubSysPort(ctx, subPaths, portal)
		if devicePort == "" {
			log.AddContext(ctx).Warningf("No device port found for portal %s", portal)
			continue
		}

		if err := connector.DoScanNVMeDevice(ctx, devicePort); err != nil {
			// Collect error and continue to the next portal. In a dual-active
			// multi-portal scenario, a transient failure (e.g. network jitter)
			// on one portal should not block scanning on the other portal,
			// which may still provide normal device access.
			log.AddContext(ctx).Errorf("Scan NVMe device %s error: %v", devicePort, err)
			scanErrs = append(scanErrs, err)
			continue
		}

		// Phase 3: confirm device exists
		if _, err := connector.GetNVMeDevice(ctx, devicePort, info.TgtLunGuid); err != nil {
			log.AddContext(ctx).Errorf("Get NVMe device for guid %s on port %s error: %v",
				info.TgtLunGuid, devicePort, err)
			scanErrs = append(scanErrs, err)
		}
	}

	return errors.Join(scanErrs...)
}
