/*
 *  Copyright (c) Huawei Technologies Co., Ltd. 2025-2025. All rights reserved.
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
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/agiledragon/gomonkey/v2"
	"github.com/stretchr/testify/assert"

	"github.com/Huawei/eSDK_K8S_Plugin/v4/utils"
)

func TestGetNVMeDevice_Version1(t *testing.T) {
	// arrange
	mockSubsysInfo := "{\"Subsystems\":[{\"Name\":\"nvme-subsys0\"," +
		"\"NQN\":\"nqn-test\",\"Paths\":[{\"Name\":\"nvme0\"," +
		"\"Transport\":\"rdma\",\"Address\":\"traddr=addr-test\",\"State\":\"live\"}]}]}"

	// mock
	p := gomonkey.ApplyFuncReturn(utils.ExecShellCmd, "nvme version 1.9", nil).
		ApplyFuncReturn(utils.ExecShellCmdFilterLog, mockSubsysInfo, nil)
	defer p.Reset()

	// action
	info, err := GetSubSysInfo(context.Background())
	_, ok := info["Subsystems"].([]interface{})

	// assert
	assert.Nil(t, err)
	assert.Equal(t, true, ok)
}

func TestGetNVMeDevice_Version_Success(t *testing.T) {
	// arrange
	mockSubsysInfo := "[{\"Subsystems\":[{\"Name\":\"nvme-subsys0\"," +
		"\"NQN\":\"nqn-test\",\"Paths\":[{\"Name\":\"nvme0\"," +
		"\"Transport\":\"rdma\",\"Address\":\"traddr=addr-test\",\"State\":\"live\"}]}]}]"

	// mock
	p := gomonkey.ApplyFuncReturn(utils.ExecShellCmd, "nvme version 2.0", nil).
		ApplyFuncReturn(utils.ExecShellCmdFilterLog, mockSubsysInfo, nil)
	defer p.Reset()

	// action
	info, err := GetSubSysInfo(context.Background())
	_, ok := info["Subsystems"].([]interface{})

	// assert
	assert.Nil(t, err)
	assert.Equal(t, true, ok)
}

func TestIsNVMeMultipathEnabled_ConfigNotExist(t *testing.T) {
	// arrange
	ctx := context.Background()

	// mock
	patches := gomonkey.NewPatches()
	defer patches.Reset()
	patches.ApplyFuncReturn(os.Stat, os.FileInfo(nil), os.ErrNotExist)

	// action
	gotResult := IsNVMeMultipathEnabled(ctx)

	// assert
	assert.Equal(t, true, gotResult)
}

func TestIsNVMeMultipathEnabled_StatError(t *testing.T) {
	// arrange
	ctx := context.Background()

	// mock
	patches := gomonkey.NewPatches()
	defer patches.Reset()
	patches.ApplyFuncReturn(os.Stat, os.FileInfo(nil), errors.New("permission denied"))

	// action
	gotResult := IsNVMeMultipathEnabled(ctx)

	// assert
	assert.Equal(t, true, gotResult)
}

func TestIsNVMeMultipathEnabled_ReadError(t *testing.T) {
	// arrange
	ctx := context.Background()

	// mock
	patches := gomonkey.NewPatches()
	defer patches.Reset()
	patches.ApplyFuncReturn(os.Stat, os.FileInfo(nil), nil).
		ApplyFuncReturn(os.ReadFile, []byte(""), errors.New("read error"))

	// action
	gotResult := IsNVMeMultipathEnabled(ctx)

	// assert
	assert.Equal(t, false, gotResult)
}

func TestIsNVMeMultipathEnabled_MultipathDisabled(t *testing.T) {
	// arrange
	ctx := context.Background()
	fileData := "N"

	// mock
	patches := gomonkey.NewPatches()
	defer patches.Reset()
	patches.ApplyFuncReturn(os.Stat, os.FileInfo(nil), nil).
		ApplyFuncReturn(os.ReadFile, []byte(fileData), nil)

	// action
	gotResult := IsNVMeMultipathEnabled(ctx)

	// assert
	assert.Equal(t, false, gotResult)
}

func TestIsNVMeMultipathEnabled_MultipathEnabled(t *testing.T) {
	// arrange
	ctx := context.Background()
	fileData := "Y"

	// mock
	patches := gomonkey.NewPatches()
	defer patches.Reset()
	patches.ApplyFuncReturn(os.Stat, os.FileInfo(nil), nil).
		ApplyFuncReturn(os.ReadFile, []byte(fileData), nil)

	// action
	gotResult := IsNVMeMultipathEnabled(ctx)

	// assert
	assert.Equal(t, true, gotResult)
}

func TestIsNVMeMultipathEnabled_MultipathEnabledWithWhitespace(t *testing.T) {
	// arrange
	ctx := context.Background()
	fileData := "  Y  \n"

	// mock
	patches := gomonkey.NewPatches()
	defer patches.Reset()
	patches.ApplyFuncReturn(os.Stat, os.FileInfo(nil), nil).
		ApplyFuncReturn(os.ReadFile, []byte(fileData), nil)

	// action
	gotResult := IsNVMeMultipathEnabled(ctx)

	// assert
	assert.Equal(t, true, gotResult)
}

func TestGetNVMeDiskByGuid_SymlinkNotExist(t *testing.T) {
	// arrange
	ctx := context.Background()
	guid := "test-guid"
	wantResult := ""

	// mock
	patches := gomonkey.NewPatches()
	defer patches.Reset()
	patches.ApplyFuncReturn(os.Lstat, nil, os.ErrNotExist)

	// action
	gotResult, gotErr := GetNVMeDiskByGuid(ctx, guid)

	// assert
	assert.Equal(t, wantResult, gotResult)
	assert.ErrorContains(t, gotErr, "symbolic link does not exist")
}

func TestGetNVMeDiskByGuid_ReadlinkError(t *testing.T) {
	// arrange
	ctx := context.Background()
	guid := "test-guid"
	wantResult := ""

	// mock
	patches := gomonkey.NewPatches()
	defer patches.Reset()
	patches.ApplyFuncReturn(os.Lstat, nil, nil).
		ApplyFuncReturn(os.Readlink, "", errors.New("readlink error"))

	// action
	gotResult, gotErr := GetNVMeDiskByGuid(ctx, guid)

	// assert
	assert.Equal(t, wantResult, gotResult)
	assert.ErrorContains(t, gotErr, "failed to read symbolic link")
}

func TestGetNVMeDiskByGuid_Success(t *testing.T) {
	// arrange
	ctx := context.Background()
	guid := "test-guid"
	devicePath := "/dev/nvme0n1"
	wantResult := "nvme0n1"

	// mock
	patches := gomonkey.NewPatches()
	defer patches.Reset()
	patches.ApplyFuncReturn(os.Lstat, nil, nil).
		ApplyFuncReturn(os.Readlink, devicePath, nil)

	// action
	gotResult, gotErr := GetNVMeDiskByGuid(ctx, guid)

	// assert
	assert.Equal(t, wantResult, gotResult)
	assert.NoError(t, gotErr)
}

func TestIsNVMeSubPathExist_SubpathNotExists(t *testing.T) {
	// arrange
	ctx := context.Background()
	subsystem := "nvme-subsys1"
	nvmePath := "nvme1"
	device := "nvme1n1"

	// mock
	patches := gomonkey.NewPatches()
	defer patches.Reset()
	patches.ApplyFuncReturn(os.Stat, nil, os.ErrNotExist)

	// action
	gotResult := IsNVMeSubPathExist(ctx, subsystem, nvmePath, device)

	// assert
	assert.Equal(t, false, gotResult)
}

func TestIsNVMeSubPathExist_StatError(t *testing.T) {
	// arrange
	ctx := context.Background()
	subsystem := "nvme-subsys1"
	nvmePath := "nvme1"
	device := "nvme1n1"

	// mock
	patches := gomonkey.NewPatches()
	defer patches.Reset()
	patches.ApplyFuncReturn(os.Stat, nil, errors.New("stat error"))

	// action
	gotResult := IsNVMeSubPathExist(ctx, subsystem, nvmePath, device)

	// assert
	assert.Equal(t, true, gotResult)
}

func TestIsNVMeSubPathExist_SubpathExists(t *testing.T) {
	// arrange
	ctx := context.Background()
	subsystem := "nvme-subsys1"
	nvmePath := "nvme1"
	device := "nvme1n1"

	// mock
	patches := gomonkey.NewPatches()
	defer patches.Reset()
	patches.ApplyFuncReturn(os.Stat, nil, nil)

	// action
	gotResult := IsNVMeSubPathExist(ctx, subsystem, nvmePath, device)

	// assert
	assert.Equal(t, true, gotResult)
}

func TestCheckIsTakeOverByNVMeNative_ExecShellCmdError(t *testing.T) {
	// arrange
	ctx := context.Background()
	device := "nvme0n1"
	wantErr := errors.New("exec error")

	// mock
	patches := gomonkey.NewPatches()
	defer patches.Reset()
	patches.ApplyFuncReturn(utils.ExecShellCmd, "", wantErr)

	// action
	gotErr := CheckIsTakeOverByNVMeNative(ctx, device)

	// assert
	assert.Equal(t, wantErr, gotErr)
}

func TestCheckIsTakeOverByNVMeNative_DeviceNotTakeOver(t *testing.T) {
	// arrange
	ctx := context.Background()
	device := "nvme0n1"
	output := ""

	// mock
	patches := gomonkey.NewPatches()
	defer patches.Reset()
	patches.ApplyFuncReturn(utils.ExecShellCmd, output, nil)

	// action
	gotErr := CheckIsTakeOverByNVMeNative(ctx, device)

	// assert
	assert.ErrorContains(t, gotErr, "is not takeover by NVMe-Native multipath")
}

func TestCheckIsTakeOverByNVMeNative_DeviceTakeOver(t *testing.T) {
	// arrange
	ctx := context.Background()
	device := "nvme0n1"
	output := "nvme0n1    /dev/nvme0n1    XXXX"

	// mock
	patches := gomonkey.NewPatches()
	defer patches.Reset()
	patches.ApplyFuncReturn(utils.ExecShellCmd, output, nil)

	// action
	gotErr := CheckIsTakeOverByNVMeNative(ctx, device)

	// assert
	assert.NoError(t, gotErr)
}

func TestCheckIsTakeOverByNVMeNative_EmptyLineInOutput(t *testing.T) {
	// arrange
	ctx := context.Background()
	device := "nvme0n1"
	output := "   \n\nnvme0n1    /dev/nvme0n1   XXXX"

	// mock
	patches := gomonkey.NewPatches()
	defer patches.Reset()
	patches.ApplyFuncReturn(utils.ExecShellCmd, output, nil)

	// action
	gotErr := CheckIsTakeOverByNVMeNative(ctx, device)

	// assert
	assert.NoError(t, gotErr)
}

// fakeNVMeDirEntry implements os.DirEntry for the mocked sysfs directories.
type fakeNVMeDirEntry string

func (e fakeNVMeDirEntry) Name() string               { return string(e) }
func (e fakeNVMeDirEntry) IsDir() bool                { return true }
func (e fakeNVMeDirEntry) Type() fs.FileMode          { return fs.ModeDir }
func (e fakeNVMeDirEntry) Info() (fs.FileInfo, error) { return nil, nil }

// mockNVMeSysfs mocks the os operations used by GetNVMeSnapshot so tests never touch the host
// filesystem: os.ReadDir returns the configured entries per directory and os.ReadFile returns the
// configured content per file. Paths that are not configured are treated as non-existent.
func mockNVMeSysfs(dirs map[string][]string, files map[string]string) *gomonkey.Patches {
	p := gomonkey.NewPatches()
	p.ApplyFunc(os.ReadDir, func(name string) ([]os.DirEntry, error) {
		names, ok := dirs[name]
		if !ok {
			return nil, os.ErrNotExist
		}
		entries := make([]os.DirEntry, 0, len(names))
		for _, n := range names {
			entries = append(entries, fakeNVMeDirEntry(n))
		}
		return entries, nil
	})
	p.ApplyFunc(os.ReadFile, func(name string) ([]byte, error) {
		value, ok := files[name]
		if !ok {
			return nil, os.ErrNotExist
		}
		return []byte(value), nil
	})
	return p
}

// mockNVMeFallback replaces GetSubSysInfo with a fake and returns a func reporting whether it was
// called, so tests can verify that sysfs is preferred over "nvme list-subsys".
func mockNVMeFallback(t *testing.T, snapshot map[string]interface{}) func() bool {
	t.Helper()
	called := false
	orig := GetSubSysInfo
	GetSubSysInfo = func(ctx context.Context) (map[string]interface{}, error) {
		called = true
		return snapshot, nil
	}
	t.Cleanup(func() { GetSubSysInfo = orig })
	return func() bool { return called }
}

// TestGetNVMeSnapshot_FromSysfs verifies that GetNVMeSnapshot builds the snapshot from sysfs,
// groups controllers by subsysnqn, fills the subsystem Name and skips non-controller entries.
func TestGetNVMeSnapshot_FromSysfs(t *testing.T) {
	// arrange
	ctx := context.Background()
	ctl := filepath.Join(nvmeFabricCtlDir, "nvme0")
	p := mockNVMeSysfs(
		map[string][]string{
			nvmeFabricCtlDir: {"nvme0", "power", "subsystem", "uevent"},
			nvmeSubsystemDir: {"nvme-subsys0"},
		},
		map[string]string{
			filepath.Join(ctl, "transport"):                              "rdma\n",
			filepath.Join(ctl, "state"):                                  "live\n",
			filepath.Join(ctl, "address"):                                "traddr=10.0.0.1,trsvcid=4420\n",
			filepath.Join(ctl, "subsysnqn"):                              "nqn-A\n",
			filepath.Join(nvmeSubsystemDir, "nvme-subsys0", "subsysnqn"): "nqn-A\n",
		},
	)
	defer p.Reset()
	fallbackCalled := mockNVMeFallback(t, nil)

	// action
	snapshot, err := GetNVMeSnapshot(ctx)

	// assert
	assert.NoError(t, err)
	assert.False(t, fallbackCalled(), "GetSubSysInfo must not be called when sysfs succeeds")
	subsystems, ok := snapshot["Subsystems"].([]interface{})
	assert.True(t, ok)
	assert.Len(t, subsystems, 1)
	sub, ok := subsystems[0].(map[string]interface{})
	assert.True(t, ok)
	assert.Equal(t, "nvme-subsys0", sub["Name"])
	assert.Equal(t, "nqn-A", sub["NQN"])
	paths, ok := sub["Paths"].([]interface{})
	assert.True(t, ok)
	assert.Len(t, paths, 1)
	pathMap, ok := paths[0].(map[string]interface{})
	assert.True(t, ok)
	assert.Equal(t, "nvme0", pathMap["Name"])
	assert.Equal(t, "rdma", pathMap["Transport"])
	assert.Equal(t, "live", pathMap["State"])
	assert.Equal(t, "traddr=10.0.0.1,trsvcid=4420", pathMap["Address"])
}

// TestGetNVMeSnapshot_EmptyNqnSkipped verifies that a controller with an empty subsysnqn is
// skipped and does not trigger the fallback.
func TestGetNVMeSnapshot_EmptyNqnSkipped(t *testing.T) {
	// arrange
	ctl := filepath.Join(nvmeFabricCtlDir, "nvme0")
	p := mockNVMeSysfs(
		map[string][]string{nvmeFabricCtlDir: {"nvme0"}},
		map[string]string{
			filepath.Join(ctl, "transport"): "rdma\n",
			filepath.Join(ctl, "state"):     "live\n",
			filepath.Join(ctl, "address"):   "traddr=10.0.0.1\n",
			filepath.Join(ctl, "subsysnqn"): "\n",
		},
	)
	defer p.Reset()
	fallbackCalled := mockNVMeFallback(t, nil)

	// action
	snapshot, err := GetNVMeSnapshot(context.Background())

	// assert
	assert.NoError(t, err)
	assert.False(t, fallbackCalled())
	subsystems, ok := snapshot["Subsystems"].([]interface{})
	assert.True(t, ok)
	assert.Empty(t, subsystems)
}

// TestGetNVMeSnapshot_MissingAttrFallsBack verifies that a controller missing a required sysfs
// attribute makes GetNVMeSnapshot fall back to GetSubSysInfo.
func TestGetNVMeSnapshot_MissingAttrFallsBack(t *testing.T) {
	// arrange
	ctl := filepath.Join(nvmeFabricCtlDir, "nvme0")
	p := mockNVMeSysfs(
		map[string][]string{nvmeFabricCtlDir: {"nvme0"}},
		map[string]string{
			filepath.Join(ctl, "transport"): "rdma\n",
			filepath.Join(ctl, "address"):   "traddr=10.0.0.1\n",
			filepath.Join(ctl, "subsysnqn"): "nqn-A\n",
			// "state" is intentionally missing.
		},
	)
	defer p.Reset()
	sentinel := map[string]interface{}{
		"Subsystems": []interface{}{map[string]interface{}{"NQN": "nqn-fallback"}},
	}
	fallbackCalled := mockNVMeFallback(t, sentinel)

	// action
	snapshot, err := GetNVMeSnapshot(context.Background())

	// assert
	assert.NoError(t, err)
	assert.True(t, fallbackCalled())
	assert.Equal(t, sentinel, snapshot)
}

// TestGetNVMeSnapshot_CtlDirNotExistFallsBack verifies that an unreadable ctl directory makes
// GetNVMeSnapshot fall back to GetSubSysInfo.
func TestGetNVMeSnapshot_CtlDirNotExistFallsBack(t *testing.T) {
	// arrange
	p := mockNVMeSysfs(map[string][]string{}, map[string]string{})
	defer p.Reset()
	sentinel := map[string]interface{}{
		"Subsystems": []interface{}{map[string]interface{}{"NQN": "nqn-fallback"}},
	}
	fallbackCalled := mockNVMeFallback(t, sentinel)

	// action
	snapshot, err := GetNVMeSnapshot(context.Background())

	// assert
	assert.NoError(t, err)
	assert.True(t, fallbackCalled())
	assert.Equal(t, sentinel, snapshot)
}

// TestGetNVMeSnapshot_UnreadableSubsystemSkipped verifies that an unreadable nvme-subsystem entry
// is skipped instead of failing the whole snapshot, as long as the needed NQN is still resolvable.
func TestGetNVMeSnapshot_UnreadableSubsystemSkipped(t *testing.T) {
	// arrange
	ctl := filepath.Join(nvmeFabricCtlDir, "nvme0")
	p := mockNVMeSysfs(
		map[string][]string{
			nvmeFabricCtlDir: {"nvme0"},
			nvmeSubsystemDir: {"nvme-subsys0", "nvme-subsys1"},
		},
		map[string]string{
			filepath.Join(ctl, "transport"): "rdma\n",
			filepath.Join(ctl, "state"):     "live\n",
			filepath.Join(ctl, "address"):   "traddr=10.0.0.1\n",
			filepath.Join(ctl, "subsysnqn"): "nqn-A\n",
			// nvme-subsys0/subsysnqn is intentionally missing (concurrently removed).
			filepath.Join(nvmeSubsystemDir, "nvme-subsys1", "subsysnqn"): "nqn-A\n",
		},
	)
	defer p.Reset()
	fallbackCalled := mockNVMeFallback(t, nil)

	// action
	snapshot, err := GetNVMeSnapshot(context.Background())

	// assert
	assert.NoError(t, err)
	assert.False(t, fallbackCalled())
	subsystems, ok := snapshot["Subsystems"].([]interface{})
	assert.True(t, ok)
	assert.Len(t, subsystems, 1)
	sub, ok := subsystems[0].(map[string]interface{})
	assert.True(t, ok)
	assert.Equal(t, "nvme-subsys1", sub["Name"])
}

// TestGetNVMeSnapshot_NeededNQNMissingFallsBack verifies that when the NQN in use has no matching
// subsystem name, GetNVMeSnapshot falls back to GetSubSysInfo instead of returning a snapshot
// without the subsystem Name.
func TestGetNVMeSnapshot_NeededNQNMissingFallsBack(t *testing.T) {
	// arrange
	ctl := filepath.Join(nvmeFabricCtlDir, "nvme0")
	p := mockNVMeSysfs(
		map[string][]string{
			nvmeFabricCtlDir: {"nvme0"},
			nvmeSubsystemDir: {"nvme-subsys0"},
		},
		map[string]string{
			filepath.Join(ctl, "transport"):                              "rdma\n",
			filepath.Join(ctl, "state"):                                  "live\n",
			filepath.Join(ctl, "address"):                                "traddr=10.0.0.1\n",
			filepath.Join(ctl, "subsysnqn"):                              "nqn-A\n",
			filepath.Join(nvmeSubsystemDir, "nvme-subsys0", "subsysnqn"): "nqn-B\n",
		},
	)
	defer p.Reset()
	sentinel := map[string]interface{}{
		"Subsystems": []interface{}{map[string]interface{}{"NQN": "nqn-fallback"}},
	}
	fallbackCalled := mockNVMeFallback(t, sentinel)

	// action
	snapshot, err := GetNVMeSnapshot(context.Background())

	// assert
	assert.NoError(t, err)
	assert.True(t, fallbackCalled())
	assert.Equal(t, sentinel, snapshot)
}

func TestGetNVMeDiskNumber(t *testing.T) {
	// arrange
	tests := []struct {
		name     string
		diskName string
		want1    string
		want2    string
		wantErr  bool
	}{
		{
			name:     "valid_nvme_disk_name",
			diskName: "nvme0n1",
			want1:    "0",
			want2:    "1",
			wantErr:  false,
		},
		{
			name:     "valid_nvme_disk_name_with_multiple_digits",
			diskName: "nvme12n34",
			want1:    "12",
			want2:    "34",
			wantErr:  false,
		},
		{
			name:     "invalid_nvme_disk_name",
			diskName: "sda",
			want1:    "",
			want2:    "",
			wantErr:  true,
		},
		{
			name:     "empty_disk_name",
			diskName: "",
			want1:    "",
			want2:    "",
			wantErr:  true,
		},
		{
			name:     "nvme_disk_missing_n",
			diskName: "nvme01",
			want1:    "",
			want2:    "",
			wantErr:  true,
		},
		{
			name:     "nvme_disk_incomplete_format",
			diskName: "nvme",
			want1:    "",
			want2:    "",
			wantErr:  true,
		},
		{
			name:     "nvme_disk_with_extra_characters",
			diskName: "nvme0n1p1",
			want1:    "",
			want2:    "",
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// action
			got1, got2, err := GetNVMeDiskNumber(tt.diskName)

			// assert
			if tt.wantErr {
				assert.Error(t, err)
				assert.Equal(t, "", got1)
				assert.Equal(t, "", got2)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.want1, got1)
				assert.Equal(t, tt.want2, got2)
			}
		})
	}
}
