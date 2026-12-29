// Copyright 2026 The oc-upkit Authors.
// SPDX-License-Identifier: Apache-2.0

package checks

import (
	"context"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/itlinuxfr/oc-upkit/internal/report"
)

func TestVirtualMachines(t *testing.T) {
	vmi := func(name, strategy, migratable string) *unstructured.Unstructured {
		spec := map[string]any{}
		if strategy != "" {
			spec["evictionStrategy"] = strategy
		}
		return u("kubevirt.io/v1", "VirtualMachineInstance", "vms", name, map[string]any{
			"spec": spec,
			"status": map[string]any{"phase": "Running",
				"conditions": []any{cond("LiveMigratable", migratable, "disk is not shared")}}})
	}
	migration := func(name, vm, phase string, ago time.Duration) *unstructured.Unstructured {
		m := u("kubevirt.io/v1", "VirtualMachineInstanceMigration", "vms", name, map[string]any{
			"spec": map[string]any{"vmiName": vm}, "status": map[string]any{"phase": phase}})
		m.SetCreationTimestamp(metav1.NewTime(time.Now().Add(-ago)))
		return m
	}
	kv := u("kubevirt.io/v1", "KubeVirt", "openshift-cnv", "kv", map[string]any{
		"spec": map[string]any{"configuration": map[string]any{"evictionStrategy": "LiveMigrate"}}})
	env := &Env{Dyn: newDyn(kv,
		vmi("ok", "", "True"),
		vmi("pinned", "", "False"), // follows the cluster strategy
		vmi("maybe", "LiveMigrateIfPossible", "False"),
		vmi("none", "None", "True"),
		vmi("external", "External", "False"),
		migration("old", "ok", "Failed", 2*time.Hour),
		migration("new", "ok", "Succeeded", time.Hour),
		migration("broken", "none", "Failed", time.Hour),
		migration("slow", "maybe", "Running", time.Hour),
		migration("recent", "pinned", "Running", time.Minute),
	)}

	s := CheckVirtualMachines(context.Background(), env, DefaultOptions())
	if s.Status != report.Crit {
		t.Fatalf("status %v %+v", s.Status, s.Findings)
	}
	// The reason is given in full, outside the truncated table.
	if !hasFinding(s, report.Crit, "[vms/pinned] not live-migratable: disk is not shared") {
		t.Errorf("missing reason: %+v", s.Findings)
	}
	got := map[string]string{}
	for _, tab := range s.Tables {
		var names []string
		for _, r := range tab.Rows {
			names = append(names, r[1])
		}
		got[tab.Title] = strings.Join(names, " ")
	}
	for _, want := range []string{"pinned", "maybe", "none", "external"} {
		if !strings.Contains(got["Virtual machines"], want) {
			t.Errorf("VMs %q: missing %q", got["Virtual machines"], want)
		}
	}
	if strings.Contains(got["Virtual machines"], "ok") {
		t.Errorf("migratable VM reported: %q", got["Virtual machines"])
	}
	m := got["Migrations"]
	if !strings.Contains(m, "broken") || !strings.Contains(m, "slow") ||
		strings.Contains(m, "old") || strings.Contains(m, "recent") {
		t.Errorf("migrations reported: %q", m)
	}
}

func TestVirtualMachinesSkippedWithoutVM(t *testing.T) {
	s := CheckVirtualMachines(context.Background(), &Env{Dyn: newDyn()}, DefaultOptions())
	if s.Status != report.Skip {
		t.Fatalf("status %v", s.Status)
	}
}
