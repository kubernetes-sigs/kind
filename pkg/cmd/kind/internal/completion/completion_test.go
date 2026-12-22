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

package completion

import (
	"errors"
	"reflect"
	"testing"

	"github.com/spf13/cobra"
)

func TestClusterNames(t *testing.T) {
	t.Parallel()

	t.Run("returns cluster names without file completion", func(t *testing.T) {
		t.Parallel()
		want := []string{"kind", "dev"}
		fn := clusterNames(func() ([]string, error) {
			return want, nil
		})

		got, directive := fn(&cobra.Command{}, nil, "")
		if directive != cobra.ShellCompDirectiveNoFileComp {
			t.Fatalf("directive = %v, want %v", directive, cobra.ShellCompDirectiveNoFileComp)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("clusters = %q, want %q", got, want)
		}
	})

	t.Run("returns error directive when listing clusters fails", func(t *testing.T) {
		t.Parallel()
		fn := clusterNames(func() ([]string, error) {
			return nil, errors.New("runtime unavailable")
		})

		got, directive := fn(&cobra.Command{}, nil, "")
		if directive != cobra.ShellCompDirectiveError {
			t.Fatalf("directive = %v, want %v", directive, cobra.ShellCompDirectiveError)
		}
		if got != nil {
			t.Fatalf("clusters = %q, want nil", got)
		}
	})
}
