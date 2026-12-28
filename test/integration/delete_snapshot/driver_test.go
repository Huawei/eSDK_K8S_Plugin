/*
 *  Copyright (c) Huawei Technologies Co., 2026-2026. All rights reserved.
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

package delete_snapshot

import (
	"context"
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Test_MST_DeleteSnapshot_SnapshotIdMissing guards the argument validation:
// missing snapshot ID returns InvalidArgument.
func Test_MST_DeleteSnapshot_SnapshotIdMissing(t *testing.T) {
	// action
	resp, gotErr := csiServer.DeleteSnapshot(context.Background(), &csi.DeleteSnapshotRequest{})

	// assert
	assert.Error(t, gotErr)
	assert.Nil(t, resp)
	assert.Equal(t, codes.InvalidArgument, status.Code(gotErr))
	assert.Contains(t, gotErr.Error(), "Snapshot ID missing in request")
}
