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

// Package list_snapshots includes the integration tests of ListSnapshots interface
package list_snapshots

import (
	"context"
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Test_MST_ListSnapshots_Unimplemented guards the interface semantics:
// the driver deliberately returns Unimplemented instead of an empty list.
func Test_MST_ListSnapshots_Unimplemented(t *testing.T) {
	// action
	resp, gotErr := csiServer.ListSnapshots(context.Background(), &csi.ListSnapshotsRequest{})

	// assert
	assert.Error(t, gotErr)
	assert.Nil(t, resp)
	assert.Equal(t, codes.Unimplemented, status.Code(gotErr))
}
