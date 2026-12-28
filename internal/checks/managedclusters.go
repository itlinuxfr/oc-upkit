// Copyright 2026 The oc-upkit Authors.
// SPDX-License-Identifier: Apache-2.0

package checks

import (
	"context"
	"fmt"

	"github.com/itlinuxfr/oc-upkit/internal/report"
)

// CheckManagedClusters reports the ACM / MCE view of a hub: ManagedClusters
// and their add-ons.
func CheckManagedClusters(ctx context.Context, env *Env, o *Options) *report.Section {
	s := report.NewSection("managedclusters", "ManagedClusters and add-ons (ACM / MCE hub)")
	clusters, err := env.Dyn.Resource(gvrManagedCluster).List(ctx, metaList)
	if err != nil {
		if notInstalled(err) {
			return s.Skipped("not an ACM / MCE hub (ManagedCluster API not served)")
		}
		return s.Fail(err, "")
	}
	if len(clusters.Items) == 0 {
		return s.Skipped("no ManagedCluster")
	}

	// An unavailable hosted cluster is already reported by hostedclusters
	// (hcp.acm-unavailable): do not report it twice when that check runs too.
	hosted := map[string]bool{}
	if o.HostedClustersChecked {
		if hcs, err := CollectHostedClusters(ctx, env, o, false); err == nil {
			for _, h := range hcs {
				hosted[h.Name] = true
			}
		}
	}

	r := newRuler(s, o)
	tMC := s.NewTable("ManagedClusters", "ManagedCluster", "Accepted", "Joined", "Available")
	unreachable := map[string]bool{}
	var badMC int
	for _, mc := range clusters.Items {
		name := mc.GetName()
		c := conditions(mc.Object)
		cells := []string{name, condCell(c, "HubAcceptedManagedCluster"), condCell(c, "ManagedClusterJoined"),
			condCell(c, "ManagedClusterConditionAvailable")}
		rule := ""
		switch {
		case !isTrue(c, "HubAcceptedManagedCluster"):
			rule = "managedclusters.not-accepted"
		case !isTrue(c, "ManagedClusterJoined"):
			rule = "managedclusters.not-joined"
		case !isTrue(c, "ManagedClusterConditionAvailable"):
			rule = "managedclusters.unavailable"
		}
		// The add-ons of an unreachable cluster have no meaningful status.
		unreachable[name] = rule != ""
		if rule == "managedclusters.unavailable" && hosted[name] {
			rule = ""
		}
		if rule != "" {
			if _, kept := r.row(tMC, rule, "", name, cells...); kept {
				badMC++
				continue
			}
		}
		if o.Verbose {
			tMC.AddRow(report.Pass, cells...)
		}
	}
	tMC.Limit(o.MaxRows)

	tAddOn := s.NewTable("ManagedClusterAddOns", "ManagedCluster", "Add-on", "Available", "Degraded", "Message")
	var nAddOn, badAddOn int
	addOns, err := env.Dyn.Resource(gvrManagedClusterAddOn).Namespace("").List(ctx, metaList)
	switch {
	case err == nil:
		for _, a := range addOns.Items {
			nAddOn++
			if unreachable[a.GetNamespace()] {
				continue
			}
			c := conditions(a.Object)
			rule, msg := "", ""
			switch {
			case isTrue(c, "Degraded"):
				rule, msg = "managedclusters.addon-degraded", c["Degraded"].Message
			case !isTrue(c, "Available"):
				rule, msg = "managedclusters.addon-unavailable", c["Available"].Message
			}
			cells := []string{a.GetNamespace(), a.GetName(), condCell(c, "Available"), condCell(c, "Degraded"), oneLine(msg, 140)}
			if rule != "" {
				if _, kept := r.row(tAddOn, rule, a.GetNamespace(), a.GetName(), cells...); kept {
					badAddOn++
					continue
				}
			}
			if o.Verbose {
				tAddOn.AddRow(report.Pass, cells...)
			}
		}
	case !notInstalled(err):
		s.Add(report.Error, "cannot list ManagedClusterAddOns: %v", err)
	}
	tAddOn.Limit(o.MaxRows)

	s.Summary = fmt.Sprintf("%d ManagedCluster(s) (%d need attention), %d add-on(s) (%d need attention)",
		len(clusters.Items), badMC, nAddOn, badAddOn)
	r.done()
	return s
}
