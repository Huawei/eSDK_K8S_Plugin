#!/bin/bash

# Copyright (c) Huawei Technologies Co., Ltd. 2022-2023. All rights reserved.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#      http://www.apache.org/licenses/LICENSE-2.0
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

#set -o errexit
set -o nounset
set -o pipefail

SCRIPT_ROOT=$(unset CDPATH && cd $(dirname "${BASH_SOURCE[0]}")/.. && pwd)

# find or download controller-gen
CONTROLLER_GEN=$(which controller-gen)

if [ "$CONTROLLER_GEN" = "" ]
then
  # restrict permissions on the temporary directory and clean it up on exit
  OLD_UMASK=$(umask)
  umask 077
  TMP_DIR=$(mktemp -d)
  umask "${OLD_UMASK}"
  trap 'rm -rf "${TMP_DIR}"' EXIT
  cd "$TMP_DIR"
  go mod init tmp
  go get sigs.k8s.io/controller-tools/cmd/controller-gen@v0.8.0
  CONTROLLER_GEN=$(which controller-gen)
fi

# generate CRDs into the repository regardless of the temporary working directory
cd "${SCRIPT_ROOT}"

if [ "$CONTROLLER_GEN" = "" ]
then
  echo "ERROR: failed to get controller-gen";
  exit 1;
fi

MODULE=github.com/Huawei/eSDK_K8S_Plugin/v4
$CONTROLLER_GEN paths=${MODULE}/client/apis/xuanwu/v1 crd:crdVersions=v1 output:crd:artifacts:config=deploy/crd
