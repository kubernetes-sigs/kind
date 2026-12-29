/*
Copyright 2019 The Kubernetes Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package patch

import (
	"fmt"
	"strings"
	"testing"

	"sigs.k8s.io/kind/pkg/internal/apis/config"
	"sigs.k8s.io/kind/pkg/internal/assert"
	"sigs.k8s.io/kind/pkg/log"
)

func TestKubeYAML(t *testing.T) {
	t.Parallel()
	type testCase struct {
		Name            string
		ToPatch         string
		Patches         []string
		PatchesJSON6902 []config.PatchJSON6902
		ExpectError     bool
		ExpectOutput    string
	}
	cases := []testCase{
		{
			Name:         "kubeadm config no patches",
			ToPatch:      normalKubeadmConfig,
			ExpectError:  false,
			ExpectOutput: normalKubeadmConfigKustomized,
		},
		{
			Name:        "kubeadm config bogus patches",
			ToPatch:     normalKubeadmConfig,
			Patches:     []string{"b o g u s"},
			ExpectError: true,
		},
		{
			Name:         "kubeadm config one merge-patch",
			ToPatch:      normalKubeadmConfig,
			Patches:      []string{trivialPatch},
			ExpectError:  false,
			ExpectOutput: normalKubeadmConfigTrivialPatched,
		},
		{
			Name:            "kubeadm config one merge-patch, one 6902 patch",
			ToPatch:         normalKubeadmConfig,
			Patches:         []string{trivialPatch},
			PatchesJSON6902: []config.PatchJSON6902{trivialPatch6902},
			ExpectError:     false,
			ExpectOutput:    normalKubeadmConfigTrivialPatchedAnd6902Patched,
		},
		{
			Name:         "kubeadm v1beta4 target with unversioned old-style patch",
			ToPatch:      v1beta4KubeadmConfig,
			Patches:      []string{unversionedOldStylePatch},
			ExpectError:  false,
			ExpectOutput: v1beta4KubeadmConfigPatched,
		},
		{
			Name:         "kubeadm v1beta4 target with versioned v1beta4 patch",
			ToPatch:      v1beta4KubeadmConfig,
			Patches:      []string{versionedV1beta4Patch},
			ExpectError:  false,
			ExpectOutput: v1beta4KubeadmConfigPatchedVersioned,
		},
		{
			Name:         "kubeadm v1beta3 target with versioned v1beta3 patch",
			ToPatch:      v1beta3KubeadmConfig,
			Patches:      []string{versionedV1beta3Patch},
			ExpectError:  false,
			ExpectOutput: v1beta3KubeadmConfigPatched,
		},
		{
			Name:         "kubeadm config one merge-patch with malformed yaml (duplicate key)",
			ToPatch:      normalKubeadmConfig,
			Patches:      []string{malformedPatchWithDuplicateKey},
			ExpectOutput: malformedPatchWithDuplicateKeyKustomized,
			ExpectError:  false,
		},
	}
	for _, tc := range cases {
		tc := tc // capture test case
		t.Run(tc.Name, func(t *testing.T) {
			t.Parallel()
			out, err := KubeYAML(tc.ToPatch, tc.Patches, tc.PatchesJSON6902, log.NoopLogger{})
			assert.ExpectError(t, tc.ExpectError, err)
			if err == nil {
				assert.StringEqual(t, tc.ExpectOutput, out)
			}
		})
	}
}

type warningLogger struct {
	log.NoopLogger
	warnings []string
}

func (l *warningLogger) Warnf(format string, args ...interface{}) {
	l.warnings = append(l.warnings, fmt.Sprintf(format, args...))
}

func TestKubeYAMLRepeatedJSON6902Fields(t *testing.T) {
	t.Parallel()
	const resource = "apiVersion: v1\nkind: ConfigMap\ndata:\n  setting: original\n"
	const patched = "apiVersion: v1\ndata:\n  setting: final\nkind: ConfigMap\n"
	cases := []struct {
		name        string
		patch       string
		output      string
		warnings    []string
		errorPrefix string
	}{
		{
			name:     "repeated op",
			patch:    "- op: remove\n  op: replace\n  path: /data/setting\n  value: final\n",
			output:   patched,
			warnings: []string{"op"},
		},
		{
			name:     "repeated path",
			patch:    "- op: replace\n  path: /missing\n  path: /data/setting\n  value: final\n",
			output:   patched,
			warnings: []string{"path"},
		},
		{
			name:     "quoted and tagged fields",
			patch:    "- 'op': remove\n  !!str op: replace\n  path: /missing\n  \"path\": /data/setting\n  value: final\n",
			output:   patched,
			warnings: []string{"op", "path"},
		},
		{
			name:     "repeated JSON member",
			patch:    `[{"op":"remove","op":"replace","path":"/data/setting","value":"final"}]`,
			output:   patched,
			warnings: []string{"op"},
		},
		{
			name:   "valid YAML",
			patch:  "- op: replace\n  path: /data/setting\n  value: final\n",
			output: patched,
		},
		{
			name:   "valid JSON",
			patch:  `[{"op":"replace","path":"/data/setting","value":"final"}]`,
			output: patched,
		},
		{
			name:   "separate operations",
			patch:  "- op: replace\n  path: /data/setting\n  value: interim\n- op: replace\n  path: /data/setting\n  value: final\n",
			output: patched,
		},
		{
			name:   "valid operation merge override",
			patch:  "- <<: {op: remove, path: /missing}\n  op: replace\n  path: /data/setting\n  value: final\n",
			output: patched,
		},
		{
			name:   "valid nested merge override",
			patch:  "- op: replace\n  path: /data\n  value:\n    <<: [{setting: base}, {setting: other}]\n    setting: final\n",
			output: patched,
		},
		{
			name:   "repeated merge directives unchanged",
			patch:  "- <<: {op: replace}\n  <<: {path: /data/setting}\n  value: final\n",
			output: patched,
		},
		{
			name:   "operation alias unchanged",
			patch:  "- &operation {op: replace, path: /data/setting, value: final}\n- *operation\n",
			output: patched,
		},
		{
			name:   "distinct typed keys",
			patch:  "- op: replace\n  path: /data\n  value:\n    01: first\n    '01': final\n",
			output: "apiVersion: v1\ndata:\n  \"1\": first\n  \"01\": final\nkind: ConfigMap\n",
		},
		{
			name:   "nested repeated op and path",
			patch:  "- op: replace\n  path: /data\n  value:\n    op: first\n    op: final\n    path: first\n    path: final\n",
			output: "apiVersion: v1\ndata:\n  op: final\n  path: final\nkind: ConfigMap\n",
		},
		{
			name:   "repeated value",
			patch:  "- op: replace\n  path: /data/setting\n  value: ignored\n  value: final\n",
			output: patched,
		},
		{
			name:   "repeated from",
			patch:  "- op: copy\n  from: /missing\n  from: /data/setting\n  path: /data/copy\n",
			output: "apiVersion: v1\ndata:\n  copy: original\n  setting: original\nkind: ConfigMap\n",
		},
		{
			name:        "invalid YAML",
			patch:       "[",
			errorPrefix: "failed to parse JSON 6902 patches",
		},
		{
			name:        "invalid JSON patch",
			patch:       "op: replace\npath: /data/setting\nvalue: final\n",
			errorPrefix: "failed to parse JSON 6902 patches",
		},
		{
			name:        "unsupported operation",
			patch:       "- op: replace\n  op: unsupported\n  path: /data/setting\n  value: final\n",
			errorPrefix: "failed to parse JSON 6902 patches",
		},
		{
			name:        "invalid application",
			patch:       "- op: remove\n  path: /missing\n",
			errorPrefix: "failed to apply JSON 6902 patch",
		},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			logger := &warningLogger{}
			out, err := KubeYAML(resource, nil, []config.PatchJSON6902{{
				Kind:    "ConfigMap",
				Version: "v1",
				Patch:   tc.patch,
			}}, logger)
			if tc.errorPrefix != "" {
				if err == nil || !strings.Contains(err.Error(), tc.errorPrefix) {
					t.Fatalf("expected error containing %q, got %v", tc.errorPrefix, err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			assert.StringEqual(t, tc.output, out)
			if len(logger.warnings) != len(tc.warnings) {
				t.Fatalf("expected %d warnings, got %v", len(tc.warnings), logger.warnings)
			}
			for i, field := range tc.warnings {
				if !strings.Contains(logger.warnings[i], fmt.Sprintf("%q", field)) ||
					!strings.Contains(logger.warnings[i], "ConfigMap") {
					t.Fatalf("expected warning for %q in ConfigMap, got %q", field, logger.warnings[i])
				}
			}
		})
	}
}

const normalKubeadmConfig = `# config generated by kind
apiVersion: kubeadm.k8s.io/v1beta2
kind: ClusterConfiguration
metadata:
  name: config
kubernetesVersion: v1.15.3
clusterName: "kind"
controlPlaneEndpoint: "192.168.9.3:6443"
# on docker for mac we have to expose the api server via port forward,
# so we need to ensure the cert is valid for localhost so we can talk
# to the cluster after rewriting the kubeconfig to point to localhost
apiServer:
  certSANs: [localhost, "127.0.0.1"]
controllerManager:
  extraArgs:
    enable-hostpath-provisioner: "true"
    # configure ipv6 default addresses for IPv6 clusters
    
scheduler:
  extraArgs:
    # configure ipv6 default addresses for IPv6 clusters
    
networking:
  podSubnet: "10.244.0.0/16"
  serviceSubnet: "10.96.0.0/12"
---
apiVersion: kubeadm.k8s.io/v1beta2
kind: InitConfiguration
metadata:
  name: config
# we use a well know token for TLS bootstrap
bootstrapTokens:
- token: "abcdef.0123456789abcdef"
# we use a well know port for making the API server discoverable inside docker network. 
# from the host machine such port will be accessible via a random local port instead.
localAPIEndpoint:
  advertiseAddress: "192.168.9.6"
  bindPort: 6443
nodeRegistration:
  criSocket: "/run/containerd/containerd.sock"
  kubeletExtraArgs:
    fail-swap-on: "false"
    node-ip: "192.168.9.6"
---
# no-op entry that exists solely so it can be patched
apiVersion: kubeadm.k8s.io/v1beta2
kind: JoinConfiguration
metadata:
  name: config
controlPlane:
  localAPIEndpoint:
    advertiseAddress: "192.168.9.6"
    bindPort: 6443
nodeRegistration:
  criSocket: "/run/containerd/containerd.sock"
  kubeletExtraArgs:
    fail-swap-on: "false"
    node-ip: "192.168.9.6"
discovery:
  bootstrapToken:
    apiServerEndpoint: "192.168.9.3:6443"
    token: "abcdef.0123456789abcdef"
    unsafeSkipCAVerification: true
---
apiVersion: kubelet.config.k8s.io/v1beta1
kind: KubeletConfiguration
metadata:
  name: config
# configure ipv6 addresses in IPv6 mode
 
# disable disk resource management by default
# kubelet will see the host disk that the inner container runtime
# is ultimately backed by and attempt to recover disk space. we don't want that.
imageGCHighThresholdPercent: 100
evictionHard:
  nodefs.available: "0%"
  nodefs.inodesFree: "0%"
  imagefs.available: "0%"
---
# no-op entry that exists solely so it can be patched
apiVersion: kubeproxy.config.k8s.io/v1alpha1
kind: KubeProxyConfiguration
metadata:
  name: config
---`

const normalKubeadmConfigKustomized = `apiServer:
  certSANs:
  - localhost
  - 127.0.0.1
apiVersion: kubeadm.k8s.io/v1beta2
clusterName: kind
controlPlaneEndpoint: 192.168.9.3:6443
controllerManager:
  extraArgs:
    enable-hostpath-provisioner: "true"
kind: ClusterConfiguration
kubernetesVersion: v1.15.3
metadata:
  name: config
networking:
  podSubnet: 10.244.0.0/16
  serviceSubnet: 10.96.0.0/12
scheduler:
  extraArgs: null
---
apiVersion: kubeadm.k8s.io/v1beta2
bootstrapTokens:
- token: abcdef.0123456789abcdef
kind: InitConfiguration
localAPIEndpoint:
  advertiseAddress: 192.168.9.6
  bindPort: 6443
metadata:
  name: config
nodeRegistration:
  criSocket: /run/containerd/containerd.sock
  kubeletExtraArgs:
    fail-swap-on: "false"
    node-ip: 192.168.9.6
---
apiVersion: kubeadm.k8s.io/v1beta2
controlPlane:
  localAPIEndpoint:
    advertiseAddress: 192.168.9.6
    bindPort: 6443
discovery:
  bootstrapToken:
    apiServerEndpoint: 192.168.9.3:6443
    token: abcdef.0123456789abcdef
    unsafeSkipCAVerification: true
kind: JoinConfiguration
metadata:
  name: config
nodeRegistration:
  criSocket: /run/containerd/containerd.sock
  kubeletExtraArgs:
    fail-swap-on: "false"
    node-ip: 192.168.9.6
---
apiVersion: kubelet.config.k8s.io/v1beta1
evictionHard:
  imagefs.available: 0%
  nodefs.available: 0%
  nodefs.inodesFree: 0%
imageGCHighThresholdPercent: 100
kind: KubeletConfiguration
metadata:
  name: config
---
apiVersion: kubeproxy.config.k8s.io/v1alpha1
kind: KubeProxyConfiguration
metadata:
  name: config
`

const trivialPatch = `
kind: ClusterConfiguration
apiVersion: kubeadm.k8s.io/v1beta2

scheduler:
  extraArgs:
   some-extra-arg: the-arg
----
kind: InitConfiguration
nodeRegistration:
  kubeletExtraArgs:
    "v": "4"
    "logging-format": "json"
`

const normalKubeadmConfigTrivialPatched = `apiServer:
  certSANs:
  - localhost
  - 127.0.0.1
apiVersion: kubeadm.k8s.io/v1beta2
clusterName: kind
controlPlaneEndpoint: 192.168.9.3:6443
controllerManager:
  extraArgs:
    enable-hostpath-provisioner: "true"
kind: ClusterConfiguration
kubernetesVersion: v1.15.3
metadata:
  name: config
networking:
  podSubnet: 10.244.0.0/16
  serviceSubnet: 10.96.0.0/12
scheduler:
  extraArgs:
    some-extra-arg: the-arg
---
apiVersion: kubeadm.k8s.io/v1beta2
bootstrapTokens:
- token: abcdef.0123456789abcdef
kind: InitConfiguration
localAPIEndpoint:
  advertiseAddress: 192.168.9.6
  bindPort: 6443
metadata:
  name: config
nodeRegistration:
  criSocket: /run/containerd/containerd.sock
  kubeletExtraArgs:
    fail-swap-on: "false"
    logging-format: json
    node-ip: 192.168.9.6
    v: "4"
---
apiVersion: kubeadm.k8s.io/v1beta2
controlPlane:
  localAPIEndpoint:
    advertiseAddress: 192.168.9.6
    bindPort: 6443
discovery:
  bootstrapToken:
    apiServerEndpoint: 192.168.9.3:6443
    token: abcdef.0123456789abcdef
    unsafeSkipCAVerification: true
kind: JoinConfiguration
metadata:
  name: config
nodeRegistration:
  criSocket: /run/containerd/containerd.sock
  kubeletExtraArgs:
    fail-swap-on: "false"
    node-ip: 192.168.9.6
---
apiVersion: kubelet.config.k8s.io/v1beta1
evictionHard:
  imagefs.available: 0%
  nodefs.available: 0%
  nodefs.inodesFree: 0%
imageGCHighThresholdPercent: 100
kind: KubeletConfiguration
metadata:
  name: config
---
apiVersion: kubeproxy.config.k8s.io/v1alpha1
kind: KubeProxyConfiguration
metadata:
  name: config
`

var trivialPatch6902 = config.PatchJSON6902{
	Group:   "kubeadm.k8s.io",
	Version: "v1beta2",
	Kind:    "ClusterConfiguration",
	Patch: `
- op: add
  path: /apiServer/certSANs/-
  value: my-hostname`,
}

const normalKubeadmConfigTrivialPatchedAnd6902Patched = `apiServer:
  certSANs:
  - localhost
  - 127.0.0.1
  - my-hostname
apiVersion: kubeadm.k8s.io/v1beta2
clusterName: kind
controlPlaneEndpoint: 192.168.9.3:6443
controllerManager:
  extraArgs:
    enable-hostpath-provisioner: "true"
kind: ClusterConfiguration
kubernetesVersion: v1.15.3
metadata:
  name: config
networking:
  podSubnet: 10.244.0.0/16
  serviceSubnet: 10.96.0.0/12
scheduler:
  extraArgs:
    some-extra-arg: the-arg
---
apiVersion: kubeadm.k8s.io/v1beta2
bootstrapTokens:
- token: abcdef.0123456789abcdef
kind: InitConfiguration
localAPIEndpoint:
  advertiseAddress: 192.168.9.6
  bindPort: 6443
metadata:
  name: config
nodeRegistration:
  criSocket: /run/containerd/containerd.sock
  kubeletExtraArgs:
    fail-swap-on: "false"
    logging-format: json
    node-ip: 192.168.9.6
    v: "4"
---
apiVersion: kubeadm.k8s.io/v1beta2
controlPlane:
  localAPIEndpoint:
    advertiseAddress: 192.168.9.6
    bindPort: 6443
discovery:
  bootstrapToken:
    apiServerEndpoint: 192.168.9.3:6443
    token: abcdef.0123456789abcdef
    unsafeSkipCAVerification: true
kind: JoinConfiguration
metadata:
  name: config
nodeRegistration:
  criSocket: /run/containerd/containerd.sock
  kubeletExtraArgs:
    fail-swap-on: "false"
    node-ip: 192.168.9.6
---
apiVersion: kubelet.config.k8s.io/v1beta1
evictionHard:
  imagefs.available: 0%
  nodefs.available: 0%
  nodefs.inodesFree: 0%
imageGCHighThresholdPercent: 100
kind: KubeletConfiguration
metadata:
  name: config
---
apiVersion: kubeproxy.config.k8s.io/v1alpha1
kind: KubeProxyConfiguration
metadata:
  name: config
`

const v1beta4KubeadmConfig = `apiVersion: kubeadm.k8s.io/v1beta4
kind: ClusterConfiguration
metadata:
  name: config
apiServer:
  certSANs: [localhost, "127.0.0.1"]
  extraArgs:
  - name: "v"
    value: "4"
---
apiVersion: kubeadm.k8s.io/v1beta4
kind: InitConfiguration
metadata:
  name: config
nodeRegistration:
  kubeletExtraArgs:
  - name: "fail-swap-on"
    value: "false"
`

const unversionedOldStylePatch = `kind: ClusterConfiguration
apiServer:
  extraArgs:
    "v": "5"
    "enable-hostpath-provisioner": "true"
  certSANs:
    - "my-host"
---
kind: InitConfiguration
nodeRegistration:
  kubeletExtraArgs:
    "fail-swap-on": null
    "node-ip": "192.168.9.6"
`

const v1beta4KubeadmConfigPatched = `apiServer:
  certSANs:
  - localhost
  - 127.0.0.1
  - my-host
  extraArgs:
  - name: v
    value: "5"
  - name: enable-hostpath-provisioner
    value: "true"
apiVersion: kubeadm.k8s.io/v1beta4
kind: ClusterConfiguration
metadata:
  name: config
---
apiVersion: kubeadm.k8s.io/v1beta4
kind: InitConfiguration
metadata:
  name: config
nodeRegistration:
  kubeletExtraArgs:
  - name: node-ip
    value: 192.168.9.6
`

const versionedV1beta4Patch = `apiVersion: kubeadm.k8s.io/v1beta4
kind: ClusterConfiguration
apiServer:
  extraArgs:
  - name: "enable-hostpath-provisioner"
    value: "true"
  certSANs:
  - "my-host"
`

const v1beta4KubeadmConfigPatchedVersioned = `apiServer:
  certSANs:
  - localhost
  - 127.0.0.1
  - my-host
  extraArgs:
  - name: v
    value: "4"
  - name: enable-hostpath-provisioner
    value: "true"
apiVersion: kubeadm.k8s.io/v1beta4
kind: ClusterConfiguration
metadata:
  name: config
---
apiVersion: kubeadm.k8s.io/v1beta4
kind: InitConfiguration
metadata:
  name: config
nodeRegistration:
  kubeletExtraArgs:
  - name: fail-swap-on
    value: "false"
`

const v1beta3KubeadmConfig = `apiVersion: kubeadm.k8s.io/v1beta3
kind: ClusterConfiguration
metadata:
  name: config
apiServer:
  certSANs: [localhost, "127.0.0.1"]
  extraArgs:
    "v": "4"
`

const versionedV1beta3Patch = `apiVersion: kubeadm.k8s.io/v1beta3
kind: ClusterConfiguration
apiServer:
  extraArgs:
    "enable-hostpath-provisioner": "true"
  certSANs:
    - "my-host"
`

const v1beta3KubeadmConfigPatched = `apiServer:
  certSANs:
  - localhost
  - 127.0.0.1
  - my-host
  extraArgs:
    enable-hostpath-provisioner: "true"
    v: "4"
apiVersion: kubeadm.k8s.io/v1beta3
kind: ClusterConfiguration
metadata:
  name: config
`

const malformedPatchWithDuplicateKey = `
kind: ClusterConfiguration
apiVersion: kubeadm.k8s.io/v1beta2

scheduler:
  extraArgs:
   some-duplicate-key: value1
   some-duplicate-key: value2
`

const malformedPatchWithDuplicateKeyKustomized = `apiServer:
  certSANs:
  - localhost
  - 127.0.0.1
apiVersion: kubeadm.k8s.io/v1beta2
clusterName: kind
controlPlaneEndpoint: 192.168.9.3:6443
controllerManager:
  extraArgs:
    enable-hostpath-provisioner: "true"
kind: ClusterConfiguration
kubernetesVersion: v1.15.3
metadata:
  name: config
networking:
  podSubnet: 10.244.0.0/16
  serviceSubnet: 10.96.0.0/12
scheduler:
  extraArgs:
    some-duplicate-key: value2
---
apiVersion: kubeadm.k8s.io/v1beta2
bootstrapTokens:
- token: abcdef.0123456789abcdef
kind: InitConfiguration
localAPIEndpoint:
  advertiseAddress: 192.168.9.6
  bindPort: 6443
metadata:
  name: config
nodeRegistration:
  criSocket: /run/containerd/containerd.sock
  kubeletExtraArgs:
    fail-swap-on: "false"
    node-ip: 192.168.9.6
---
apiVersion: kubeadm.k8s.io/v1beta2
controlPlane:
  localAPIEndpoint:
    advertiseAddress: 192.168.9.6
    bindPort: 6443
discovery:
  bootstrapToken:
    apiServerEndpoint: 192.168.9.3:6443
    token: abcdef.0123456789abcdef
    unsafeSkipCAVerification: true
kind: JoinConfiguration
metadata:
  name: config
nodeRegistration:
  criSocket: /run/containerd/containerd.sock
  kubeletExtraArgs:
    fail-swap-on: "false"
    node-ip: 192.168.9.6
---
apiVersion: kubelet.config.k8s.io/v1beta1
evictionHard:
  imagefs.available: 0%
  nodefs.available: 0%
  nodefs.inodesFree: 0%
imageGCHighThresholdPercent: 100
kind: KubeletConfiguration
metadata:
  name: config
---
apiVersion: kubeproxy.config.k8s.io/v1alpha1
kind: KubeProxyConfiguration
metadata:
  name: config
`
