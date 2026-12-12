# Copyright 2022 Google LLC
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#      http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

# This Dockefile builds a thin image containing the manager binary
ARG GKE_DISTROLESS_IMG=gcr.io/gke-release/gke-distroless/static:gke_distroless_20260207.00_p0

# Build the manager binary
FROM --platform=$BUILDPLATFORM golang:1.27.4 AS builder

# Copy in the Go source code
WORKDIR /go/src/github.com/GoogleCloudPlatform/k8s-config-connector

COPY go.mod go.mod
COPY go.sum go.sum
COPY third_party/ third_party/
COPY mockgcp/ mockgcp/
# go.mod replaces the generator module with this directory, so its go.mod
# is needed to load the module graph.
COPY dev/tools/controllerbuilder/go.mod dev/tools/controllerbuilder/go.mod
RUN --mount=type=cache,target=/go/pkg/mod go mod download

COPY operator/pkg/      operator/pkg/
COPY operator/cmd/      operator/cmd/
COPY operator/config/ operator/config/
COPY operator/channels/ operator/channels/
COPY operator/autopilot-channels/ operator/autopilot-channels/
COPY apis/ apis/
COPY dev/tasks/      dev/tasks/
COPY dev/metadata/   dev/metadata/
COPY mockgcp/ mockgcp/
COPY pkg/ pkg/
COPY ptr/ ptr/
COPY third_party/ third_party/
COPY version/ version/
COPY config/ config/
COPY scripts/ scripts/

# Generate channel manifests
RUN dev/tasks/generate-channels

# Build the binary from source
ARG TARGETOS=linux
ARG TARGETARCH=amd64
RUN --mount=type=cache,target=/root/.cache/go-build \
    --mount=type=cache,target=/go/pkg/mod \
    CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -p 4 -ldflags "-s -w -buildid=" -o manager github.com/GoogleCloudPlatform/k8s-config-connector/operator/cmd/manager
RUN --mount=type=cache,target=/root/.cache/go-build \
    --mount=type=cache,target=/go/pkg/mod \
    CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -p 4 -ldflags "-s -w -buildid=" -a -o gke_addon_poststart github.com/GoogleCloudPlatform/k8s-config-connector/operator/cmd/gke_addon_poststart

# Generate licenses
ARG SKIP_LICENSES=0
RUN --mount=type=cache,target=/go/pkg/mod \
    mkdir -p THIRD_PARTY_NOTICES MIRRORED_LIBRARY_SOURCE && \
    if [ "${SKIP_LICENSES}" != "1" ]; then \
      go mod vendor -o temp-vendor && \
      go run scripts/generate-third-party-licenses/main.go && \
      rm -rf temp-vendor; \
    fi

# Prepare a directory containing the binaries and other artifacts, and
# configure any required permissions
FROM alpine:latest AS packager
WORKDIR /configconnector-operator/
COPY --from=builder /go/src/github.com/GoogleCloudPlatform/k8s-config-connector/manager .
COPY --from=builder /go/src/github.com/GoogleCloudPlatform/k8s-config-connector/gke_addon_poststart .
COPY --from=builder /go/src/github.com/GoogleCloudPlatform/k8s-config-connector/operator/channels/ channels/
COPY --from=builder /go/src/github.com/GoogleCloudPlatform/k8s-config-connector/operator/autopilot-channels/ autopilot-channels/
COPY --from=builder /go/src/github.com/GoogleCloudPlatform/k8s-config-connector/THIRD_PARTY_NOTICES/ THIRD_PARTY_NOTICES/
COPY --from=builder /go/src/github.com/GoogleCloudPlatform/k8s-config-connector/MIRRORED_LIBRARY_SOURCE/ MIRRORED_LIBRARY_SOURCE/

# Set user with UID 1000 as the owner of the directory
RUN chown 1000 -R /configconnector-operator

# Copy the directory into a thin, distroless image (go/gke-distroless)
FROM ${GKE_DISTROLESS_IMG} AS final
WORKDIR /configconnector-operator/
COPY --from=packager /configconnector-operator /configconnector-operator
ENV PATH="/configconnector-operator/:${PATH}"

# Set the user to user with UID 1000 for subsequent commands
USER 1000
ENTRYPOINT ["./manager"]
