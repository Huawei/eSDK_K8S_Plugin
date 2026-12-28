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

// Package connector provide methods of interacting with the host
package connector

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/ioutil"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/Huawei/eSDK_K8S_Plugin/v4/utils"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/utils/log"
)

var (
	// nvmeDeviceRegex is a regular expression used to match NVMe device names.
	// Example matches: "nvme0n1", "nvme1n2".
	nvmeDeviceRegex = regexp.MustCompile(`^nvme(\d+)n(\d+)$`)

	// nvmeSubDeviceRegex is a regular expression used to match NVMe sub-device names.
	// Example matches: "nvme0n1", "nvme1c2n3".
	nvmeSubDeviceRegex = regexp.MustCompile(`^nvme\d+(c\d+)?n\d+$`)

	// nvmeControllerRegex matches NVMe fabric controller names under the ctl directory.
	// It filters out non-controller entries such as "power", "subsystem" and "uevent".
	// Example matches: "nvme0", "nvme12".
	nvmeControllerRegex = regexp.MustCompile(`^nvme\d+$`)

	// nvmeSubsystemRegex matches NVMe subsystem names under the nvme-subsystem class directory.
	// Example matches: "nvme-subsys0", "nvme-subsys1".
	nvmeSubsystemRegex = regexp.MustCompile(`^nvme-subsys\d+$`)
)

// DoScanNVMeDevice used to scan device by command nvme ns-rescan
var DoScanNVMeDevice = func(ctx context.Context, devicePort string) error {
	output, err := utils.ExecShellCmd(ctx, "nvme ns-rescan /dev/%s", devicePort)
	if err != nil {
		log.AddContext(ctx).Errorf("Scan nvme port failed. output:%s, error:%v", output, err)
		return err
	}
	return nil
}

// GetSubSysInfo used to get subsys info by command nvme list-subsys
var GetSubSysInfo = func(ctx context.Context) (map[string]interface{}, error) {
	err := checkNVMeVersion(ctx)
	if err != nil {
		return nil, utils.Errorf(ctx, "Failed to check the NVMe version. err:%v", err)
	}

	output, err := utils.ExecShellCmdFilterLog(ctx, "nvme list-subsys -o json")
	if err != nil {
		log.AddContext(ctx).Errorf("Get exist nvme connect info failed, output:%s, error:%v", output, err)
		return nil, errors.New("get nvme connect port failed")
	}

	if len(output) == 0 {
		return nil, errors.New("get nvme connect info with empty return")
	}

	if output[0] == '{' {
		output = fmt.Sprintf("[%s]", output)
	}

	var nvmeConnectInfo []map[string]interface{}
	if err = json.Unmarshal([]byte(output), &nvmeConnectInfo); err != nil {
		return nil, errors.New("unmarshal nvme connect info failed")
	}

	if len(nvmeConnectInfo) == 0 {
		log.AddContext(ctx).Warningf("nvme connect info is empty, origin: %s", output)
		return map[string]interface{}{}, nil
	}

	return nvmeConnectInfo[0], nil
}

// nvmeFabricCtlDir is the sysfs directory holding NVMe fabric controllers.
const nvmeFabricCtlDir = "/sys/class/nvme-fabrics/ctl"

// nvmeSubsystemDir is the sysfs class directory holding NVMe subsystems.
const nvmeSubsystemDir = "/sys/class/nvme-subsystem"

// nvmeSysfsAttrs are the per-controller sysfs attributes required to build a snapshot that is
// equivalent to the parsed output of "nvme list-subsys -o json".
var nvmeSysfsAttrs = [...]string{"transport", "state", "address", "subsysnqn"}

// getNVMeSubsystemNames builds a subsysnqn → subsystem name (e.g. "nvme-subsys0") map by reading
// the nvme-subsystem class directory, mirroring how "nvme list-subsys" names its subsystems.
func getNVMeSubsystemNames(ctx context.Context) (map[string]string, error) {
	entries, err := os.ReadDir(nvmeSubsystemDir)
	if err != nil {
		return nil, fmt.Errorf("read nvme subsystem dir %s failed: %w", nvmeSubsystemDir, err)
	}

	names := make(map[string]string)
	for _, entry := range entries {
		name := entry.Name()
		if !nvmeSubsystemRegex.MatchString(name) {
			continue
		}
		value, readErr := os.ReadFile(filepath.Join(nvmeSubsystemDir, name, "subsysnqn"))
		if readErr != nil {
			// The subsystem may be removed concurrently; skip it and let the caller decide
			// whether the missing name matters (only the NQNs in use must be resolvable).
			log.AddContext(ctx).Warningf("Read nvme subsystem %s subsysnqn failed, skip it: %v", name, readErr)
			continue
		}
		nqn := strings.TrimSpace(string(value))
		if nqn != "" {
			names[nqn] = name
		}
	}
	return names, nil
}

// readNVMeControllerAttrs reads the required sysfs attributes of one NVMe fabric controller.
func readNVMeControllerAttrs(name string) (map[string]string, error) {
	ctlDir := filepath.Join(nvmeFabricCtlDir, name)
	attrs := make(map[string]string, len(nvmeSysfsAttrs))
	for _, attr := range nvmeSysfsAttrs {
		value, err := os.ReadFile(filepath.Join(ctlDir, attr))
		if err != nil {
			return nil, fmt.Errorf("read nvme ctl %s attr %s failed: %w", name, attr, err)
		}
		attrs[attr] = strings.TrimSpace(string(value))
	}
	return attrs, nil
}

// getNVMeSysfsSnapshot builds a snapshot with the same shape as the parsed output of
// "nvme list-subsys -o json" by reading the NVMe fabric controller sysfs attributes directly.
// This avoids the slow "nvme list-subsys" command on the batch mount and rescan paths.
func getNVMeSysfsSnapshot(ctx context.Context) (map[string]interface{}, error) {
	entries, err := os.ReadDir(nvmeFabricCtlDir)
	if err != nil {
		return nil, fmt.Errorf("read nvme fabric ctl dir %s failed: %w", nvmeFabricCtlDir, err)
	}

	subsystems := make(map[string][]interface{})
	for _, entry := range entries {
		name := entry.Name()
		// The ctl directory also holds non-controller symlinks such as "power", "subsystem"
		// and "uevent"; skip them so they don't fail the whole snapshot.
		if !nvmeControllerRegex.MatchString(name) {
			continue
		}
		attrs, readErr := readNVMeControllerAttrs(name)
		if readErr != nil {
			return nil, readErr
		}

		nqn := attrs["subsysnqn"]
		if nqn == "" {
			continue
		}
		subsystems[nqn] = append(subsystems[nqn], map[string]interface{}{
			"Name":      name,
			"Transport": attrs["transport"],
			"State":     attrs["state"],
			"Address":   attrs["address"],
		})
	}

	subSystemList := make([]interface{}, 0, len(subsystems))
	if len(subsystems) == 0 {
		return map[string]interface{}{"Subsystems": subSystemList}, nil
	}

	subsystemNames, err := getNVMeSubsystemNames(ctx)
	if err != nil {
		return nil, err
	}

	for nqn, paths := range subsystems {
		// The subsystem name (e.g. "nvme-subsys0") is required by getPathInfos, so the snapshot
		// must not be produced without it; fall back to "nvme list-subsys" when it is unknown.
		name, ok := subsystemNames[nqn]
		if !ok || name == "" {
			return nil, fmt.Errorf("find nvme subsystem name for nqn %s failed", nqn)
		}
		subSystemList = append(subSystemList, map[string]interface{}{
			"Name":  name,
			"NQN":   nqn,
			"Paths": paths,
		})
	}

	return map[string]interface{}{"Subsystems": subSystemList}, nil
}

// GetNVMeSnapshot returns the NVMe subsystem snapshot used by the mount and rescan paths.
// It prefers reading sysfs directly to avoid the slow "nvme list-subsys" command, and falls
// back to "nvme list-subsys" (GetSubSysInfo) when sysfs is unavailable.
func GetNVMeSnapshot(ctx context.Context) (map[string]interface{}, error) {
	snapshot, err := getNVMeSysfsSnapshot(ctx)
	if err == nil {
		return snapshot, nil
	}

	log.AddContext(ctx).Warningf("Get nvme snapshot from sysfs failed, fallback to nvme list-subsys: %v", err)
	return GetSubSysInfo(ctx)
}

func checkNVMeVersion(ctx context.Context) error {
	output, err := utils.ExecShellCmd(ctx, "nvme version")
	if err != nil {
		return fmt.Errorf("failed to query the NVMe version. err: %v output: %s", err, output)
	}

	pattern := regexp.MustCompile(`version\s+([\d]).([\d]+)[\d.]*`)
	version := pattern.FindStringSubmatch(output)
	const versionLength = 3
	if len(version) != versionLength {
		return fmt.Errorf("the format of the data returned by the NVME command is incorrect. output:%s", output)
	}

	const majorPosition = 1
	major, err := strconv.Atoi(version[majorPosition])
	if err != nil {
		return fmt.Errorf("failed to parse the NVMe major version number. err: %v version: %v", err, version)
	}

	const minorPosition = 2
	minor, err := strconv.Atoi(version[minorPosition])
	if err != nil {
		return fmt.Errorf("failed to parse the NVMe minor version number. err: %v version: %v", err, version)
	}

	const minimumMajor = 1
	const minimumMinor = 9
	if major <= minimumMajor && minor < minimumMinor {
		return fmt.Errorf("the current NVMe CLI version is not supported. Please upgrade it. %v", version)
	}

	return nil
}

// GetNVMeDevice used to get device name by channel
func GetNVMeDevice(ctx context.Context, devicePort string, tgtLunGUID string) (string, error) {
	nvmePortPath := path.Join("/sys/devices/virtual/nvme-fabrics/ctl/", devicePort)
	exist, err := utils.PathExist(nvmePortPath)
	if !exist {
		return "", utils.Errorf(ctx, "NVMe device path %s is not exist.", nvmePortPath)
	}

	if err != nil {
		log.AddContext(ctx).Errorf("get NVMe device path failed, error:%v", err)
		return "", err
	}

	output, err := utils.ExecShellCmd(ctx, "ls %s | grep nvme", nvmePortPath)
	if err != nil {
		log.AddContext(ctx).Errorf("get nvme device failed, error:%v", err)
		return "", err
	}

	outputLines := strings.Split(output, "\n")
	for _, dev := range outputLines {
		if nvmeSubDeviceRegex.MatchString(dev) {
			uuid, err := getNVMeWWN(ctx, devicePort, dev)
			if err != nil {
				log.AddContext(ctx).Warningf("Get nvme device uuid failed, dev: %s, error: %v", dev, err)
				continue
			}
			if strings.Contains(uuid, tgtLunGUID) {
				return dev, nil
			}
		}
	}

	return "", utils.Errorf(ctx, "Find device of lun:%s failed.", tgtLunGUID)
}

func getNVMeWWN(ctx context.Context, devicePort, device string) (string, error) {
	uuidFile := path.Join("/sys/devices/virtual/nvme-fabrics/ctl/", devicePort, device, "wwid")
	data, err := ioutil.ReadFile(uuidFile)
	if err != nil {
		return "", utils.Errorf(ctx, "Read NVMe uuid file:%s failed. error:%v", uuidFile, err)
	}

	if data != nil {
		return string(data), nil
	}

	return "", errors.New("uuid is not exist")
}

// IsNVMeMultipathEnabled checks whether the NVMe-Native multipath is enabled in the system.
// On high-kernel-version OSes, NVMe-Native multipath is enabled by default and cannot be
// disabled, so the config file may not exist. In that case, multipath is considered enabled.
func IsNVMeMultipathEnabled(ctx context.Context) bool {
	// Check whether the config file exists first. If it does not exist, the system is a
	// high-kernel-version OS where NVMe-Native multipath is enabled by default.
	if _, err := os.Stat(nvmeMultipathConfigPath); err != nil {
		if !os.IsNotExist(err) {
			log.AddContext(ctx).Warningf("Stat NVMe multipath config %s failed, err: %v, "+
				"NVMe-Native multipath is considered enabled", nvmeMultipathConfigPath, err)
		}
		return true
	}

	data, err := os.ReadFile(nvmeMultipathConfigPath)
	if err != nil {
		log.AddContext(ctx).Errorf("Read NVMe multipath failed, err: %v", err)
		return false
	}

	return strings.TrimSpace(string(data)) == nvmeMultipathEnabledValue
}

// GetNVMeDiskByGuid gets the disk name of NVMe-Native multipath by guid
func GetNVMeDiskByGuid(ctx context.Context, guid string) (string, error) {
	symlinkPath := fmt.Sprintf("/dev/disk/by-id/nvme-eui.%s", guid)
	if _, err := os.Lstat(symlinkPath); os.IsNotExist(err) {
		return "", fmt.Errorf("symbolic link does not exist: %s", symlinkPath)
	}

	devicePath, err := os.Readlink(symlinkPath)
	if err != nil {
		return "", fmt.Errorf("failed to read symbolic link %s: %w", symlinkPath, err)
	}

	return filepath.Base(devicePath), nil
}

// IsNVMeSubPathExist check whether the nvme sub path is existed
func IsNVMeSubPathExist(ctx context.Context, subsystem, nvmePath, device string) bool {
	// If subsystem is nvme-subsys0, nvmePath is nvme1, and device is nvme0n2,
	// the subpath is /sys/class/nvme-subsystem/nvme-subsys0/nvme1/nvme0c1n2
	subsystemNo := strings.TrimPrefix(subsystem, subsystemPrefix)
	pathNo := strings.TrimPrefix(nvmePath, nvmePathPrefix)
	deviceNo := strings.TrimPrefix(device, fmt.Sprintf("nvme%sn", subsystemNo))
	subpath := fmt.Sprintf("/sys/class/nvme-subsystem/%s/%s/nvme%sc%sn%s",
		subsystem, nvmePath, subsystemNo, pathNo, deviceNo)
	_, err := os.Stat(subpath)
	if os.IsNotExist(err) {
		log.AddContext(ctx).Warningf("NVMe subpath %s is not existed", subpath)
		return false
	}

	if err != nil {
		log.AddContext(ctx).Warningf("Check NVMe subpath %s stat failed, reason: %v", subpath, err)
		return true
	}

	return true
}

// CheckIsTakeOverByNVMeNative check whether the device is takeover by NVMe-Native multipath
func CheckIsTakeOverByNVMeNative(ctx context.Context, device string) error {
	output, err := utils.ExecShellCmd(ctx, "nvme list | grep %s", device)
	if err != nil {
		return err
	}

	scanner := bufio.NewScanner(strings.NewReader(output))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line != "" {
			return nil
		}
	}

	return fmt.Errorf("device %s is not takeover by NVMe-Native multipath", device)
}

// GetNVMeDiskNumber extracts the number of an NVMe device.
// In non-multipath scenarios, it returns the nvme path number and device ID.
// In NVMe-Native multipath scenarios, it returns the nvme subsys number and device ID.
func GetNVMeDiskNumber(diskName string) (string, string, error) {
	matches := nvmeDeviceRegex.FindStringSubmatch(diskName)
	if len(matches) < nvmeDeviceMatchNum {
		return "", "", fmt.Errorf("invalid NVMe disk name format: %s", diskName)
	}

	return matches[1], matches[2], nil
}
