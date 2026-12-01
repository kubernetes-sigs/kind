/*
Copyright The Kubernetes Authors.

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

package kubeadm

import (
	"strings"
	"sync"
	"testing"
)

func TestConfigVersion(t *testing.T) {
	cases := []struct {
		name              string
		kubernetesVersion string
		expectedVersion   string
	}{
		{
			name:              "v1.22.0 - v1beta2",
			kubernetesVersion: "v1.22.0",
			expectedVersion:   "kubeadm.k8s.io/v1beta2",
		},
		{
			name:              "v1.23.0 - v1beta3",
			kubernetesVersion: "v1.23.0",
			expectedVersion:   "kubeadm.k8s.io/v1beta3",
		},
		{
			name:              "v1.35.0 - v1beta3",
			kubernetesVersion: "v1.35.0",
			expectedVersion:   "kubeadm.k8s.io/v1beta3",
		},
		{
			name:              "v1.36.0 - v1beta4",
			kubernetesVersion: "v1.36.0",
			expectedVersion:   "kubeadm.k8s.io/v1beta4",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := ConfigData{
				KubernetesVersion: tc.kubernetesVersion,
			}
			cfg, err := Config(data)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !strings.Contains(cfg, tc.expectedVersion) {
				t.Errorf("expected config to contain %q, but got:\n%s", tc.expectedVersion, cfg)
			}
		})
	}
}

func TestConfigDoesNotModifyFeatureGates(t *testing.T) {
	gates := map[string]bool{"Foo": true}
	data := ConfigData{
		KubernetesVersion: "v1.30.0",
		RootlessProvider:  true,
		FeatureGates:      gates,
	}
	cfg, err := Config(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(cfg, "KubeletInUserNamespace=true") {
		t.Errorf("expected rootless config to enable KubeletInUserNamespace, got:\n%s", cfg)
	}
	if len(gates) != 1 || !gates["Foo"] {
		t.Errorf("Config modified the caller's feature gates: %v", gates)
	}
}

// the config action renders the kubeadm config for every node concurrently
// from the same cluster feature gates, run with -race to catch shared writes
func TestConfigSharedFeatureGatesConcurrent(t *testing.T) {
	gates := map[string]bool{"Foo": true, "Bar": false}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			data := ConfigData{
				KubernetesVersion: "v1.30.0",
				RootlessProvider:  true,
				FeatureGates:      gates,
			}
			if _, err := Config(data); err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		}()
	}
	wg.Wait()
}
