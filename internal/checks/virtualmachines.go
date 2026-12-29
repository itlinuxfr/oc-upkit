// Copyright 2026 The oc-upkit Authors.
// SPDX-License-Identifier: Apache-2.0

package checks

import (
	"context"
	"fmt"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/itlinuxfr/oc-upkit/internal/report"
)

// migrationStuckAge is the age after which an unfinished migration is reported.
const migrationStuckAge = 15 * time.Minute

// CheckVirtualMachines reports the KubeVirt VMs that a node drain would block
// on or stop, and the migrations that failed or do not finish.
func CheckVirtualMachines(ctx context.Context, env *Env, o *Options) *report.Section {
	s := report.NewSection("virtualmachines", "Virtual machines (KubeVirt)")
	vmis, err := env.Dyn.Resource(gvrVMI).Namespace("").List(ctx, metaList)
	if err != nil {
		if notInstalled(err) {
			return s.Skipped("KubeVirt is not installed")
		}
		return s.Fail(err, "")
	}
	var running []unstructured.Unstructured
	for _, v := range vmis.Items {
		phase, _, _ := unstructured.NestedString(v.Object, "status", "phase")
		if phase == "Running" || phase == "Scheduled" {
			running = append(running, v)
		}
	}
	if len(running) == 0 {
		return s.Skipped("no running virtual machine")
	}

	// A VMI without an eviction strategy follows the cluster-wide one.
	clusterStrategy := ""
	kvs, err := env.Dyn.Resource(gvrKubeVirt).Namespace("").List(ctx, metaList)
	if err != nil {
		s.Add(report.Error, "cannot read the cluster eviction strategy: %v", err)
	} else if len(kvs.Items) > 0 {
		clusterStrategy, _, _ = unstructured.NestedString(kvs.Items[0].Object, "spec", "configuration", "evictionStrategy")
	}

	r := newRuler(s, o)
	tVM := s.NewTable("Virtual machines", "Namespace", "VM", "Node", "Eviction strategy", "Live-migratable", "Effect of a drain")
	var blocked, stopped int
	for _, v := range running {
		strategy, _, _ := unstructured.NestedString(v.Object, "spec", "evictionStrategy")
		if strategy == "" {
			strategy = clusterStrategy
		}
		node, _, _ := unstructured.NestedString(v.Object, "status", "nodeName")
		c := conditions(v.Object)
		migratable := isTrue(c, "LiveMigratable")
		why := oneLine(c["LiveMigratable"].Message, 400)

		rule, effect := "", "live-migrated"
		switch {
		case strategy == "LiveMigrate" && !migratable:
			rule, effect = "virtualmachines.blocks-drain", "BLOCKS the drain"
		case strategy == "External" && !migratable:
			rule, effect = "virtualmachines.external-eviction", "waits for an external controller"
		case strategy == "External":
			effect = "left to an external controller"
		case strategy == "" || strategy == "None":
			rule, effect = "virtualmachines.stopped-on-drain", "VM stopped: no live migration on eviction"
		case !migratable:
			rule, effect = "virtualmachines.stopped-on-drain", "VM stopped"
		}
		cells := []string{v.GetNamespace(), v.GetName(), orDash(node), orDash(strategy), orDash(c["LiveMigratable"].Status), effect}
		if rule != "" {
			if lvl, kept := r.row(tVM, rule, v.GetNamespace(), v.GetName(), cells...); kept {
				// Table columns are truncated: give the whole reason here.
				if !migratable {
					s.AddRule(rule, lvl, fmt.Sprintf("[%s/%s] not live-migratable: %s", v.GetNamespace(), v.GetName(), orDash(why)))
				}
				if rule == "virtualmachines.blocks-drain" {
					blocked++
				} else {
					stopped++
				}
				continue
			}
		}
		if o.Verbose {
			tVM.AddRow(report.Pass, cells...)
		}
	}
	tVM.Limit(o.MaxRows)

	// Old failed migrations are history: only the latest one of a VM counts.
	latest := map[string]unstructured.Unstructured{}
	migrations, err := env.Dyn.Resource(gvrVMIMigration).Namespace("").List(ctx, metaList)
	if err != nil {
		s.Add(report.Error, "cannot list migrations: %v", err)
	} else {
		for _, m := range migrations.Items {
			vm, _, _ := unstructured.NestedString(m.Object, "spec", "vmiName")
			key := m.GetNamespace() + "/" + vm
			if prev, ok := latest[key]; !ok || prev.GetCreationTimestamp().Time.Before(m.GetCreationTimestamp().Time) {
				latest[key] = m
			}
		}
	}
	tMig := s.NewTable("Migrations", "Namespace", "Migration", "VM", "Phase", "Age")
	for _, v := range running {
		m, ok := latest[v.GetNamespace()+"/"+v.GetName()]
		if !ok {
			continue
		}
		phase, _, _ := unstructured.NestedString(m.Object, "status", "phase")
		created := m.GetCreationTimestamp().Time
		rule := ""
		switch {
		case phase == "Failed":
			rule = "virtualmachines.migration-failed"
		case phase != "Succeeded" && time.Since(created) > migrationStuckAge:
			rule = "virtualmachines.migration-stuck"
		}
		if rule != "" {
			r.row(tMig, rule, m.GetNamespace(), m.GetName(), m.GetNamespace(), m.GetName(), v.GetName(), orDash(phase), age(created))
		}
	}
	tMig.Limit(o.MaxRows)

	s.Summary = fmt.Sprintf("%d running VM(s): %d block drains, %d would be stopped or left waiting", len(running), blocked, stopped)
	r.done()
	return s
}
