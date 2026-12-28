// Copyright 2026 The oc-upkit Authors.
// SPDX-License-Identifier: Apache-2.0

package checks

import (
	"encoding/json"
	"strings"
)

// maxOpenShiftVersion returns the olm.maxOpenShiftVersion declared by a CSV in
// its olm.properties annotation, or "" when it declares none. The value is
// read as text: written as a number, 4.10 must not become 4.1.
func maxOpenShiftVersion(annotations map[string]string) string {
	var props []struct {
		Type  string          `json:"type"`
		Value json.RawMessage `json:"value"`
	}
	if json.Unmarshal([]byte(annotations["olm.properties"]), &props) != nil {
		return ""
	}
	for _, p := range props {
		if p.Type == "olm.maxOpenShiftVersion" {
			return strings.Trim(string(p.Value), `"`)
		}
	}
	return ""
}

// minorAbove reports whether the minor release of target is newer than the one
// of limit: 5.1.3 is not above 5.1, 5.2.0 is.
func minorAbove(target, limit string) bool {
	t, l := versionParts(target), versionParts(limit)
	t, l = append(t, 0), append(l, 0)
	return t[0] > l[0] || (t[0] == l[0] && t[1] > l[1])
}
