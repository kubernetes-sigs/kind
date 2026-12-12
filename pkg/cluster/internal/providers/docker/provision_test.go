/*
Copyright 2026 The Kubernetes Authors.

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

package docker

import (
	"testing"

	"sigs.k8s.io/kind/pkg/cluster/internal/loadbalancer"
	"sigs.k8s.io/kind/pkg/internal/apis/config"
)

func TestRunArgsForLoadBalancerImage(t *testing.T) {
	const override = "registry.example.com/envoyproxy/envoy:v1.36.2"
	cases := []struct {
		name     string
		env      string
		expected string
	}{
		{name: "default image", env: "", expected: loadbalancer.Image},
		{name: "overridden image", env: override, expected: override},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(loadbalancer.ImageEnv, tc.env)
			cfg := &config.Cluster{
				Name:       "kind",
				Networking: config.Networking{IPFamily: config.IPv4Family},
			}
			args, err := runArgsForLoadBalancer(cfg, "kind-external-load-balancer", nil)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			found := false
			for _, a := range args {
				if a == tc.expected {
					found = true
				}
			}
			if !found {
				t.Errorf("expected image %q in args %v", tc.expected, args)
			}
		})
	}
}
