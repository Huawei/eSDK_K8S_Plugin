/*
 *  Copyright (c) Huawei Technologies Co., Ltd. 2024-2024. All rights reserved.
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

package helper

import (
	"strings"
	"testing"
)

func TestBuildBackendName_HashesBeforeTruncation(t *testing.T) {
	prefix := strings.Repeat("a", 57)
	n1 := BuildBackendName(prefix + "-cluster-1")
	n2 := BuildBackendName(prefix + "-cluster-2")
	if n1 == n2 {
		t.Fatalf("expected distinct backend names for inputs sharing 57-char prefix, both produced %q", n1)
	}
	if len(n1) > BackendNameMaxLength || len(n2) > BackendNameMaxLength {
		t.Fatalf("backend names exceed max length %d: len(n1)=%d len(n2)=%d", BackendNameMaxLength, len(n1), len(n2))
	}
}
