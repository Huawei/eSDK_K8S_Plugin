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

package nvme

import (
	"context"
	"io/fs"
	"io/ioutil"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/agiledragon/gomonkey/v2"
	"github.com/stretchr/testify/assert"

	"github.com/Huawei/eSDK_K8S_Plugin/v4/connector"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/connector/utils/lock"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/csi/app"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/pkg/constants"
	"github.com/Huawei/eSDK_K8S_Plugin/v4/utils"
)

func TestConnector_ConnectVolume_SuccessWithoutMultipath(t *testing.T) {
	// arrange
	mockConn := &Connector{}
	params := map[string]interface{}{
		"tgtLunGuid":         "guid1",
		"tgtPortals":         []string{"127.0.0.1"},
		"protocol":           constants.ProtocolTCPNVMe,
		"volumeUseMultiPath": false,
		"multiPathType":      "none",
	}

	// mock
	p := gomonkey.NewPatches()
	defer p.Reset()
	p.ApplyFuncReturn(lock.SyncLock, nil).
		ApplyFuncReturn(lock.SyncUnlock, nil).
		ApplyFuncReturn(utils.PathExist, true, nil).
		ApplyFuncReturn(ioutil.ReadFile, []byte("guid1"), nil).
		ApplyFuncReturn(connector.VerifySingleDevice, nil).
		ApplyFuncReturn(time.Sleep).
		ApplyFuncSeq(utils.ExecShellCmd, []gomonkey.OutputCell{
			// 1: mock ping command
			{Values: gomonkey.Params{"", nil}},
			// 2, 6: mock nvme version
			{Values: gomonkey.Params{"nvme version 2.3 (git 2.3)", nil}, Times: 2},
			// 8: mock nvme ns-rescan
			{Values: gomonkey.Params{"", nil}},
			// 9: mock ls <path> | grep nvme
			{Values: gomonkey.Params{"nvme0n1", nil}},
		}).
		ApplyFuncSeq(utils.ExecShellCmdFilterLog, []gomonkey.OutputCell{
			// 3: mock nvme list-subsys
			{Values: gomonkey.Params{"[]", nil}},
			// 4: mock nvme discovery
			{Values: gomonkey.Params{`
=====Discovery Log Entry 0======
trtype:  tcp
adrfam:  ipv4
subtype: nvme subsystem
treq:    not specified
portid:  32
trsvcid: 4420
subnqn:  domain:sign
traddr:  127.0.0.1
eflags:  none
sectype: none`, nil}},
			// 5: mock nvme connect
			{Values: gomonkey.Params{"", nil}},
			// 7: mock nvme list-subsys
			{Values: gomonkey.Params{`[
  {
    "HostNQN":"host-nqn",
    "HostID":"host-id",
    "Subsystems":[
      {
        "Name":"nvme-subsys0",
        "NQN":"domain:sign",
        "Paths":[
          {
            "Name":"nvme0",
            "Transport":"tcp",
            "Address":"traddr=127.0.0.1,trsvcid=4420,src_addr=192.168.0.0",
            "State":"live"
          }
        ]
      }
    ]
  }
]`, nil}},
		})

	// act
	disk, err := mockConn.ConnectVolume(context.Background(), params)

	// assert
	assert.NoError(t, err)
	assert.Equal(t, "/dev/nvme0n1", disk)

}

func TestConnector_ConnectVolume_SuccessWithNVMeNative(t *testing.T) {
	// arrange
	mockConn := &Connector{}
	params := map[string]interface{}{
		"tgtLunGuid":         "guid1",
		"tgtPortals":         []string{"127.0.0.1"},
		"protocol":           constants.ProtocolTCPNVMe,
		"volumeUseMultiPath": true,
		"multiPathType":      connector.NVMeNative,
	}

	// mock
	defaultWait := app.GetGlobalConfig().AllPathOnline
	app.GetGlobalConfig().AllPathOnline = true
	defer func() {
		app.GetGlobalConfig().AllPathOnline = defaultWait
	}()
	p := gomonkey.NewPatches()
	defer p.Reset()
	p.ApplyFuncReturn(lock.SyncLock, nil).
		ApplyFuncReturn(lock.SyncUnlock, nil).
		ApplyFuncReturn(utils.PathExist, true, nil).
		ApplyFuncReturn(ioutil.ReadFile, []byte("guid1"), nil).
		ApplyFuncReturn(connector.VerifySingleDevice, nil).
		ApplyFuncReturn(os.ReadFile, []byte("Y"), nil).
		ApplyFuncReturn(os.Lstat, nil, nil).
		ApplyFuncReturn(os.Stat, nil, nil).
		ApplyFuncReturn(os.Readlink, "../../nvme0n1", nil).
		ApplyFuncReturn(time.Sleep).
		ApplyFuncSeq(utils.ExecShellCmd, []gomonkey.OutputCell{
			// 1: mock ping command
			{Values: gomonkey.Params{"", nil}},
			// 2, 6: mock nvme version
			{Values: gomonkey.Params{"nvme version 2.3 (git 2.3)", nil}, Times: 2},
			// 8: mock nvme ns-rescan
			{Values: gomonkey.Params{"", nil}},
			// 9: mock ls <path> | grep nvme
			{Values: gomonkey.Params{"nvme0c1n1", nil}},
			// 10: mock nvme version
			{Values: gomonkey.Params{"nvme version 2.3 (git 2.3)", nil}},
			// 12: mock nvme list
			{Values: gomonkey.Params{"nvme0n1    /dev/nvme0n1    XXXX", nil}},
		}).
		ApplyFuncSeq(utils.ExecShellCmdFilterLog, []gomonkey.OutputCell{
			// 3: mock nvme list-subsys
			{Values: gomonkey.Params{"[]", nil}},
			// 4: mock nvme discovery
			{Values: gomonkey.Params{`
=====Discovery Log Entry 0======
trtype:  tcp
adrfam:  ipv4
subtype: nvme subsystem
treq:    not specified
portid:  32
trsvcid: 4420
subnqn:  domain:sign
traddr:  127.0.0.1
eflags:  none
sectype: none`, nil}},
			// 5: mock nvme connect
			{Values: gomonkey.Params{"", nil}},
			// 7, 11: mock nvme list-subsys
			{Values: gomonkey.Params{`
[
  {
    "HostNQN":"host-nqn",
    "HostID":"host-id",
    "Subsystems":[
      {
        "Name":"nvme-subsys0",
        "NQN":"domain:sign",
        "Paths":[
          {
            "Name":"nvme0",
            "Transport":"tcp",
            "Address":"traddr=127.0.0.1,trsvcid=4420,src_addr=192.168.0.0",
            "State":"live"
          }
        ]
      }
    ]
  }
]`, nil}, Times: 2},
		})

	// act
	disk, err := mockConn.ConnectVolume(context.Background(), params)

	// assert
	assert.NoError(t, err)
	assert.Equal(t, "/dev/nvme0n1", disk)
}

func TestConnector_ConnectVolume_NVMeVersionNotSupport(t *testing.T) {
	// arrange
	mockConn := &Connector{}
	params := map[string]interface{}{
		"tgtLunGuid":         "guid1",
		"tgtPortals":         []string{"127.0.0.1"},
		"protocol":           constants.ProtocolTCPNVMe,
		"volumeUseMultiPath": false,
		"multiPathType":      "none",
	}

	// mock
	p := gomonkey.NewPatches()
	defer p.Reset()
	p.ApplyFuncReturn(lock.SyncLock, nil).
		ApplyFuncReturn(lock.SyncUnlock, nil).
		ApplyFuncReturn(utils.ExecShellCmd, "nvme version 1.5", nil)

	// act
	disk, err := mockConn.ConnectVolume(context.Background(), params)

	// assert
	assert.ErrorContains(t, err, "the current NVMe CLI version is not supported")
	assert.Empty(t, disk)

}

func TestConnector_DisConnectVolume_NVMeNative(t *testing.T) {
	// arrange
	mockConn := &Connector{}

	// mock
	p := gomonkey.NewPatches()
	defer p.Reset()
	p.ApplyFuncReturn(lock.SyncLock, nil).
		ApplyFuncReturn(lock.SyncUnlock, nil).
		ApplyFuncSeq(utils.ExecShellCmd, []gomonkey.OutputCell{
			// 1: mock ls -l /dev/disk/by-id/
			{Values: gomonkey.Params{"xxxxx nvme-eui.wwn -> ../../nvme0n1", nil}},
			// 2: mock get subpath number
			{Values: gomonkey.Params{"\n0", nil}},
			// 3: mock nvme disconnect
			{Values: gomonkey.Params{"", nil}},
		}).ApplyFuncReturn(filepath.Glob, []string{
		"/sys/class/nvme-fabrics/ctl/nvme0/nvme0c0n1",
		"/sys/class/nvme-fabrics/ctl/nvme1/nvme0c1n1",
	}, nil)

	// act
	err := mockConn.DisConnectVolume(context.Background(), "wwn")

	// assert
	assert.NoError(t, err)

}

func TestConnector_DisConnectVolume_NonMultipath(t *testing.T) {
	// arrange
	mockConn := &Connector{}

	// mock
	p := gomonkey.NewPatches()
	defer p.Reset()
	p.ApplyFuncReturn(lock.SyncLock, nil).
		ApplyFuncReturn(lock.SyncUnlock, nil).
		ApplyFuncSeq(utils.ExecShellCmd, []gomonkey.OutputCell{
			// 1: mock ls -l /dev/disk/by-id/
			{Values: gomonkey.Params{"xxxxx nvme-eui.wwn -> ../../nvme0n1", nil}},
			// 2: mock get subpath number
			{Values: gomonkey.Params{"\n0", nil}},
			// 3: mock nvme disconnect
			{Values: gomonkey.Params{"", nil}},
		}).ApplyFuncReturn(filepath.Glob, []string{
		"/sys/class/nvme-fabrics/ctl/nvme0/nvme0n1",
	}, nil)

	// act
	err := mockConn.DisConnectVolume(context.Background(), "wwn")

	// assert
	assert.NoError(t, err)

}

const (
	testNVMeCtlDir       = "/sys/class/nvme-fabrics/ctl"
	testNVMeSubsystemDir = "/sys/class/nvme-subsystem"
)

// fakeNVMeDirEntry implements os.DirEntry for the mocked sysfs directories.
type fakeNVMeDirEntry string

func (e fakeNVMeDirEntry) Name() string               { return string(e) }
func (e fakeNVMeDirEntry) IsDir() bool                { return true }
func (e fakeNVMeDirEntry) Type() fs.FileMode          { return fs.ModeDir }
func (e fakeNVMeDirEntry) Info() (fs.FileInfo, error) { return nil, nil }

func fakeNVMeDirEntries(names []string) []os.DirEntry {
	entries := make([]os.DirEntry, 0, len(names))
	for _, n := range names {
		entries = append(entries, fakeNVMeDirEntry(n))
	}
	return entries
}

// nvmeSysfsFiles returns the sysfs attribute files of controller nvme0 in subsystem nvme-subsys0.
func nvmeSysfsFiles(transport, state, address, nqn string) map[string]string {
	ctl := filepath.Join(testNVMeCtlDir, "nvme0")
	return map[string]string{
		filepath.Join(ctl, "transport"):                                  transport + "\n",
		filepath.Join(ctl, "state"):                                      state + "\n",
		filepath.Join(ctl, "address"):                                    address + "\n",
		filepath.Join(ctl, "subsysnqn"):                                  nqn + "\n",
		filepath.Join(testNVMeSubsystemDir, "nvme-subsys0", "subsysnqn"): nqn + "\n",
	}
}

func mockSysfsReadFile(files map[string]string) func(string) ([]byte, error) {
	return func(name string) ([]byte, error) {
		if v, ok := files[name]; ok {
			return []byte(v), nil
		}
		return nil, os.ErrNotExist
	}
}

// TestConnector_ConnectVolume_AlreadyConnected_SkipsDiscover verifies that when the portal is
// already connected the NQN is reused from the sysfs snapshot, so nvme discover/connect are not
// executed, and the device is still found.
func TestConnector_ConnectVolume_AlreadyConnected_SkipsDiscover(t *testing.T) {
	// arrange
	mockConn := &Connector{}
	params := map[string]interface{}{
		"tgtLunGuid":         "guid1",
		"tgtPortals":         []string{"127.0.0.1"},
		"protocol":           constants.ProtocolTCPNVMe,
		"volumeUseMultiPath": false,
		"multiPathType":      "none",
	}
	files := nvmeSysfsFiles("tcp", "live", "traddr=127.0.0.1,trsvcid=4420", "domain:sign")
	filterLogCalls := 0

	p := gomonkey.NewPatches()
	defer p.Reset()
	p.ApplyFuncReturn(lock.SyncLock, nil).
		ApplyFuncReturn(lock.SyncUnlock, nil).
		ApplyFuncReturn(utils.PathExist, true, nil).
		ApplyFuncReturn(ioutil.ReadFile, []byte("guid1"), nil).
		ApplyFuncReturn(connector.VerifySingleDevice, nil).
		ApplyFuncReturn(time.Sleep).
		ApplyFunc(os.ReadDir, func(name string) ([]os.DirEntry, error) {
			switch name {
			case testNVMeCtlDir:
				return fakeNVMeDirEntries([]string{"nvme0"}), nil
			case testNVMeSubsystemDir:
				return fakeNVMeDirEntries([]string{"nvme-subsys0"}), nil
			}
			return nil, os.ErrNotExist
		}).
		ApplyFunc(os.ReadFile, mockSysfsReadFile(files)).
		ApplyFunc(utils.ExecShellCmdFilterLog, func(ctx context.Context, format string,
			args ...interface{}) (string, error) {
			filterLogCalls++
			return "", nil
		}).
		ApplyFuncSeq(utils.ExecShellCmd, []gomonkey.OutputCell{
			{Values: gomonkey.Params{"", nil}},        // ping
			{Values: gomonkey.Params{"", nil}},        // nvme ns-rescan
			{Values: gomonkey.Params{"nvme0n1", nil}}, // ls <path> | grep nvme
		})

	// act
	disk, err := mockConn.ConnectVolume(context.Background(), params)

	// assert
	assert.NoError(t, err)
	assert.Equal(t, "/dev/nvme0n1", disk)
	assert.Equal(t, 0, filterLogCalls, "already-connected portal must not run nvme discover/connect")
}

// TestConnector_ConnectVolume_NotConnected_DiscoversConnectsAndRefreshes verifies that a
// not-connected portal is discovered and connected, then the snapshot is refreshed so the new
// controller is found and scanned.
func TestConnector_ConnectVolume_NotConnected_DiscoversConnectsAndRefreshes(t *testing.T) {
	// arrange
	mockConn := &Connector{}
	params := map[string]interface{}{
		"tgtLunGuid":         "guid1",
		"tgtPortals":         []string{"127.0.0.1"},
		"protocol":           constants.ProtocolTCPNVMe,
		"volumeUseMultiPath": false,
		"multiPathType":      "none",
	}
	files := nvmeSysfsFiles("tcp", "live", "traddr=127.0.0.1,trsvcid=4420", "domain:sign")
	ctlReads := 0

	p := gomonkey.NewPatches()
	defer p.Reset()
	p.ApplyFuncReturn(lock.SyncLock, nil).
		ApplyFuncReturn(lock.SyncUnlock, nil).
		ApplyFuncReturn(utils.PathExist, true, nil).
		ApplyFuncReturn(ioutil.ReadFile, []byte("guid1"), nil).
		ApplyFuncReturn(connector.VerifySingleDevice, nil).
		ApplyFuncReturn(time.Sleep).
		ApplyFunc(os.ReadDir, func(name string) ([]os.DirEntry, error) {
			switch name {
			case testNVMeCtlDir:
				ctlReads++
				if ctlReads == 1 {
					return fakeNVMeDirEntries(nil), nil
				}
				return fakeNVMeDirEntries([]string{"nvme0"}), nil
			case testNVMeSubsystemDir:
				return fakeNVMeDirEntries([]string{"nvme-subsys0"}), nil
			}
			return nil, os.ErrNotExist
		}).
		ApplyFunc(os.ReadFile, mockSysfsReadFile(files)).
		ApplyFuncSeq(utils.ExecShellCmdFilterLog, []gomonkey.OutputCell{
			{Values: gomonkey.Params{`
=====Discovery Log Entry 0======
trtype:  tcp
subnqn:  domain:sign
traddr:  127.0.0.1`, nil}}, // nvme discover
			{Values: gomonkey.Params{"", nil}}, // nvme connect
		}).
		ApplyFuncSeq(utils.ExecShellCmd, []gomonkey.OutputCell{
			{Values: gomonkey.Params{"", nil}},        // ping
			{Values: gomonkey.Params{"", nil}},        // nvme ns-rescan
			{Values: gomonkey.Params{"nvme0n1", nil}}, // ls <path> | grep nvme
		})

	// act
	disk, err := mockConn.ConnectVolume(context.Background(), params)

	// assert
	assert.NoError(t, err)
	assert.Equal(t, "/dev/nvme0n1", disk)
	assert.Equal(t, 2, ctlReads, "initial snapshot + one refresh after connect")
}

// TestConnector_ConnectVolume_EmptyDevicePort_RetriesOnceThenFails verifies that when the
// controller never appears, the scan loop refreshes the snapshot only once and then stops instead
// of holding the connection semaphore for the full retry window.
func TestConnector_ConnectVolume_EmptyDevicePort_RetriesOnceThenFails(t *testing.T) {
	// arrange
	mockConn := &Connector{}
	params := map[string]interface{}{
		"tgtLunGuid":         "guid1",
		"tgtPortals":         []string{"127.0.0.1"},
		"protocol":           constants.ProtocolTCPNVMe,
		"volumeUseMultiPath": false,
		"multiPathType":      "none",
	}
	ctlReads := 0

	p := gomonkey.NewPatches()
	defer p.Reset()
	p.ApplyFuncReturn(lock.SyncLock, nil).
		ApplyFuncReturn(lock.SyncUnlock, nil).
		ApplyFuncReturn(utils.PathExist, true, nil).
		ApplyFuncReturn(ioutil.ReadFile, []byte("guid1"), nil).
		ApplyFuncReturn(connector.VerifySingleDevice, nil).
		ApplyFuncReturn(time.Sleep).
		ApplyFunc(os.ReadDir, func(name string) ([]os.DirEntry, error) {
			switch name {
			case testNVMeCtlDir:
				ctlReads++
				return fakeNVMeDirEntries(nil), nil
			case testNVMeSubsystemDir:
				return fakeNVMeDirEntries(nil), nil
			}
			return nil, os.ErrNotExist
		}).
		ApplyFunc(os.ReadFile, func(name string) ([]byte, error) {
			return nil, os.ErrNotExist
		}).
		ApplyFuncSeq(utils.ExecShellCmdFilterLog, []gomonkey.OutputCell{
			{Values: gomonkey.Params{`
=====Discovery Log Entry 0======
trtype:  tcp
subnqn:  domain:sign
traddr:  127.0.0.1`, nil}}, // nvme discover
			{Values: gomonkey.Params{"", nil}}, // nvme connect
		}).
		ApplyFuncSeq(utils.ExecShellCmd, []gomonkey.OutputCell{
			{Values: gomonkey.Params{"", nil}}, // ping
		})

	// act
	disk, err := mockConn.ConnectVolume(context.Background(), params)

	// assert
	assert.ErrorContains(t, err, connector.VolumeNotFound)
	assert.Empty(t, disk)
	assert.Equal(t, 2, ctlReads, "initial snapshot + exactly one refresh")
}
