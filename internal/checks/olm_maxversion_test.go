// Copyright 2026 The oc-upkit Authors.
// SPDX-License-Identifier: Apache-2.0

package checks

import (
	"context"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/itlinuxfr/oc-upkit/internal/report"
)

func TestOLMMaxOpenShiftVersion(t *testing.T) {
	csv := func(name, properties string) *unstructured.Unstructured {
		c := u("operators.coreos.com/v1alpha1", "ClusterServiceVersion", "ops", name,
			map[string]any{"status": map[string]any{"phase": "Succeeded"}})
		c.SetAnnotations(map[string]string{"olm.properties": properties})
		return c
	}
	copied := csv("acm-copy", `[{"type":"olm.maxOpenShiftVersion","value":"5.1"}]`)
	copied.SetLabels(map[string]string{"olm.copiedFrom": "ops"})
	env := &Env{Dyn: newDyn(
		csv("acm", `[{"type":"olm.maxOpenShiftVersion","value":"5.1"}]`),
		csv("numeric", `[{"type":"olm.maxOpenShiftVersion","value":5.10}]`),
		csv("unbounded", `[{"type":"olm.other","value":"x"}]`),
		csv("broken", `not json`),
		copied,
	)}

	for _, tc := range []struct {
		target string
		want   int
	}{
		{"", 0},
		{"5.0.6", 0},
		{"5.1.3", 0},
		{"5.2.0", 1},
		{"5.11.0", 2},
		{"6.0.0", 2},
	} {
		o := DefaultOptions()
		o.TargetVersion = tc.target
		s := CheckOLM(context.Background(), env, o)
		got := 0
		for _, tab := range s.Tables {
			if tab.Title == "Operators blocking the target version" {
				got = len(tab.Rows)
			}
		}
		if got != tc.want {
			t.Errorf("target %q: %d blocking operator(s), want %d", tc.target, got, tc.want)
		}
		if want := tc.want > 0; (s.Status == report.Crit) != want {
			t.Errorf("target %q: status %v", tc.target, s.Status)
		}
	}
}
