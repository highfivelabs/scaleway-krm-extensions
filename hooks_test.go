// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/highfivelabs/krm-rest-runtime/rest"
)

// A policy's rules are written by a call of their own, and only when they
// are not the spec's.
func TestPolicyRules(t *testing.T) {
	const (
		read  = `{"id":"r1","srn":"s","permission_set_names":["A","B"],"permission_sets_scope_type":"projects","condition":"","project_ids":["p1","p2"],"organization_id":null,"account_root_user_id":null,"deny":false}`
		org   = `{"id":"r2","srn":"s","permission_set_names":["C"],"permission_sets_scope_type":"organization","condition":"x","project_ids":null,"organization_id":"o","account_root_user_id":null,"deny":true}`
		specA = `{"permission_set_names":["B","A"],"project_ids":["p2","p1"]}`
		specO = `{"permission_set_names":["C"],"organization_id":"o","condition":"x","deny":true}`
	)
	for _, c := range []struct {
		name, id, spec string
		have           []string
		put            bool
	}{
		{"the same, in another order", "p", `{"rules":[` + specO + `,` + specA + `]}`, []string{read, org}, false},
		{"a rule removed from the spec", "p", `{"rules":[` + specA + `]}`, []string{read, org}, true},
		{"every rule removed", "p", `{"rules":[]}`, []string{read}, true},
		{"a rule added", "p", `{"rules":[` + specA + `,` + specO + `]}`, []string{read}, true},
		{"a permission added elsewhere", "p", `{"rules":[{"permission_set_names":["A"],"project_ids":["p1","p2"]}]}`, []string{read}, true},
		{"a grant turned into a denial", "p", `{"rules":[{"permission_set_names":["A","B"],"project_ids":["p1","p2"],"deny":true}]}`, []string{read}, true},
		{"a condition dropped", "p", `{"rules":[{"permission_set_names":["C"],"organization_id":"o","deny":true}]}`, []string{org}, true},
		{"another scope", "p", `{"rules":[{"permission_set_names":["C"],"project_ids":["o"],"condition":"x","deny":true}]}`, []string{org}, true},
		{"rules the spec leaves alone", "p", `{"name":"n"}`, []string{read}, false},
		{"a policy to be created", "", `{"rules":[` + specA + `]}`, nil, false},
		{"rules past the first page", "p", `{"rules":[` + strings.TrimSuffix(strings.Repeat(specA+",", 101), ",") + `]}`, slices.Repeat([]string{read}, 101), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			var put map[string]any
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != rulesPath {
					t.Errorf("%s %s", r.Method, r.URL)
				}
				if r.Method == http.MethodPut {
					if err := json.NewDecoder(r.Body).Decode(&put); err != nil {
						t.Error(err)
					}
					_, _ = fmt.Fprint(w, `{"rules":[]}`)
					return
				}
				if r.URL.Query().Get("policy_id") != "p" {
					t.Errorf("read the rules of %q", r.URL.Query().Get("policy_id"))
				}
				page := c.have
				if len(page) > rulesPageSize {
					page = page[:rulesPageSize]
				}
				if r.URL.Query().Get("page") == "2" {
					page = c.have[rulesPageSize:]
				}
				_, _ = fmt.Fprintf(w, `{"rules":[%s],"total_count":%d}`, strings.Join(page, ","), len(c.have))
			}))
			defer srv.Close()
			var body map[string]any
			if err := json.Unmarshal([]byte(c.spec), &body); err != nil {
				t.Fatal(err)
			}
			api := rest.New(Vendor, srv.URL, map[string]string{"secretKey": "k"})
			if err := policyRules(t.Context(), api, nil, map[string]string{"policy_id": c.id}, body); err != nil {
				t.Fatal(err)
			}
			if (put != nil) != c.put {
				t.Fatalf("written: %v, want %t", put, c.put)
			}
			if c.put && (put["policy_id"] != "p" || !reflect.DeepEqual(put["rules"], body["rules"])) {
				t.Errorf("wrote %v, want the spec's rules", put)
			}
		})
	}
}

// A policy deleted elsewhere is made again, and any other failure stops the
// sync: rules that were not written are never passed over.
func TestPolicyRulesFail(t *testing.T) {
	for status, fails := range map[int]bool{http.StatusNotFound: false, http.StatusForbidden: true} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
		api := rest.New(Vendor, srv.URL, map[string]string{"secretKey": "k"})
		err := policyRules(t.Context(), api, nil, map[string]string{"policy_id": "p"}, map[string]any{"rules": []any{}})
		if (err != nil) != fails {
			t.Errorf("status %d: %v", status, err)
		}
		srv.Close()
	}
}
