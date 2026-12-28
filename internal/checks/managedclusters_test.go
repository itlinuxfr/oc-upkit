// Copyright 2026 The oc-upkit Authors.
// SPDX-License-Identifier: Apache-2.0

package checks

import (
	"context"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/itlinuxfr/oc-upkit/internal/report"
)

func TestManagedClusters(t *testing.T) {
	mc := func(name, joined, available string) *unstructured.Unstructured {
		return u("cluster.open-cluster-management.io/v1", "ManagedCluster", "", name, map[string]any{
			"status": map[string]any{"conditions": []any{cond("HubAcceptedManagedCluster", "True", ""),
				cond("ManagedClusterJoined", joined, ""), cond("ManagedClusterConditionAvailable", available, "")}}})
	}
	addOn := func(cluster, name, available, degraded string) *unstructured.Unstructured {
		return u("addon.open-cluster-management.io/v1alpha1", "ManagedClusterAddOn", cluster, name, map[string]any{
			"status": map[string]any{"conditions": []any{cond("Available", available, ""), cond("Degraded", degraded, "")}}})
	}
	hc := u("hypershift.openshift.io/v1beta1", "HostedCluster", "clusters", "hosted", nil)
	env := &Env{Dyn: newDyn(
		mc("ok", "True", "True"), mc("lost", "True", "Unknown"), mc("new", "False", "Unknown"),
		mc("hosted", "True", "False"), hc,
		addOn("ok", "work-manager", "True", "False"),
		addOn("ok", "search", "False", "False"),
		addOn("ok", "proxy", "True", "True"),
		addOn("lost", "work-manager", "Unknown", "False"),
	)}

	rows := func(s *report.Section, title string) string {
		var out []string
		for _, tab := range s.Tables {
			if tab.Title == title {
				for _, r := range tab.Rows {
					out = append(out, r[0]+"/"+r[1])
				}
			}
		}
		return strings.Join(out, " ")
	}

	o := DefaultOptions()
	s := CheckManagedClusters(context.Background(), env, o)
	if s.Status != report.Warn {
		t.Fatalf("status %v %+v", s.Status, s.Findings)
	}
	for _, want := range []string{"lost/", "new/", "hosted/"} {
		if got := rows(s, "ManagedClusters"); !strings.Contains(got, want) {
			t.Errorf("ManagedClusters %q: missing %q", got, want)
		}
	}
	got := rows(s, "ManagedClusterAddOns")
	if !strings.Contains(got, "ok/search") || !strings.Contains(got, "ok/proxy") ||
		strings.Contains(got, "work-manager") {
		t.Errorf("add-ons reported: %q", got)
	}

	// With hostedclusters in the same run, the hosted cluster is not repeated.
	o.HostedClustersChecked = true
	s = CheckManagedClusters(context.Background(), env, o)
	if got := rows(s, "ManagedClusters"); strings.Contains(got, "hosted/") || !strings.Contains(got, "lost/") {
		t.Errorf("with hostedclusters: %q", got)
	}
}

func TestManagedClustersSkippedWithoutClusters(t *testing.T) {
	s := CheckManagedClusters(context.Background(), &Env{Dyn: newDyn()}, DefaultOptions())
	if s.Status != report.Skip {
		t.Fatalf("status %v", s.Status)
	}
}
