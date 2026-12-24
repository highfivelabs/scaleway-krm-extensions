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
				if r.Method == http.MethodGet && r.URL.Path == "/iam/v1alpha1/policies/p" {
					_, _ = fmt.Fprint(w, `{"id":"p"}`)
					return
				}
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

// An edit of both the principal and the rules never gives either principal
// the other's rules: the policy has none while it moves, and keeps none if
// the move fails.
func TestPolicyRulesFollowThePrincipal(t *testing.T) {
	const rules = `[{"permission_set_names":["Admin"],"organization_id":"o"}]`
	for _, c := range []struct {
		name, spec, now string
		refused         bool
		want            []string
	}{
		{"moved", `{"application_id":"b","rules":` + rules + `}`, `{"application_id":"a","user_id":null}`, false,
			[]string{"PUT []", `PATCH {"application_id":"b"}`, "PUT " + `[{"organization_id":"o","permission_set_names":["Admin"]}]`}},
		{"another kind of principal, refused", `{"group_id":"g","rules":` + rules + `}`, `{"application_id":"a","group_id":null}`, true,
			[]string{"PUT []", `PATCH {"group_id":"g"}`}},
		{"the same principal", `{"application_id":"a","rules":` + rules + `}`, `{"application_id":"a"}`, false,
			[]string{"PUT " + `[{"organization_id":"o","permission_set_names":["Admin"]}]`}},
	} {
		t.Run(c.name, func(t *testing.T) {
			var calls []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var sent map[string]any
				if r.Method != http.MethodGet {
					if err := json.NewDecoder(r.Body).Decode(&sent); err != nil {
						t.Error(err)
					}
				}
				switch {
				case r.Method == http.MethodGet && r.URL.Path == rulesPath:
					_, _ = fmt.Fprint(w, `{"rules":[{"permission_set_names":["ReadOnly"],"organization_id":"o"}]}`)
				case r.Method == http.MethodGet:
					_, _ = fmt.Fprint(w, c.now)
				case r.Method == http.MethodPut:
					data, _ := json.Marshal(sent["rules"])
					calls = append(calls, "PUT "+string(data))
					_, _ = fmt.Fprint(w, `{}`)
				default:
					data, _ := json.Marshal(sent)
					calls = append(calls, r.Method+" "+string(data))
					if c.refused {
						w.WriteHeader(http.StatusBadRequest)
					}
					_, _ = fmt.Fprint(w, `{}`)
				}
			}))
			defer srv.Close()
			var body map[string]any
			if err := json.Unmarshal([]byte(c.spec), &body); err != nil {
				t.Fatal(err)
			}
			api := rest.New(Vendor, srv.URL, map[string]string{"secretKey": "k"})
			if err := policyRules(t.Context(), api, nil, map[string]string{"policy_id": "p"}, body); (err != nil) != c.refused {
				t.Fatal(err)
			}
			if !slices.Equal(calls, c.want) {
				t.Errorf("made %q, want %q", calls, c.want)
			}
		})
	}
}

// A policy deleted elsewhere is made again, and any other failure stops the
// sync: rules that were not written are never passed over. That is so for a
// 404 too, where what is missing is something the spec names.
func TestPolicyRulesFail(t *testing.T) {
	const move = `{"application_id":"b","rules":[{"permission_set_names":["A"],"organization_id":"o"}]}`
	const same = `{"application_id":"a","rules":[{"permission_set_names":["A"],"organization_id":"o"}]}`
	for _, c := range []struct {
		name, spec string
		refuse     func(r *http.Request, puts int) int // a status, or 0
		fails      string
	}{
		{"no policy", same, func(*http.Request, int) int { return http.StatusNotFound }, ""},
		{"no policy, but an empty list of its rules", same, func(r *http.Request, _ int) int {
			if r.URL.Path != rulesPath {
				return http.StatusNotFound
			}
			return 0
		}, ""},
		{"no right to read", same, func(*http.Request, int) int { return http.StatusForbidden }, "spec.rules: "},
		{"rules that name what is not there", same, func(r *http.Request, _ int) int {
			if r.Method == http.MethodPut {
				return http.StatusNotFound
			}
			return 0
		}, "spec.rules: "},
		{"a principal that is not there", move, func(r *http.Request, _ int) int {
			if r.Method == http.MethodPatch {
				return http.StatusNotFound
			}
			return 0
		}, "the policy has no rules until this succeeds"},
		{"a principal that is, with rules refused", move, func(r *http.Request, puts int) int {
			if r.Method == http.MethodPut && puts == 2 {
				return http.StatusBadRequest
			}
			return 0
		}, "the policy has no rules until this succeeds"},
	} {
		t.Run(c.name, func(t *testing.T) {
			puts := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPut {
					puts++
				}
				if status := c.refuse(r, puts); status != 0 {
					w.WriteHeader(status)
				}
				_, _ = fmt.Fprint(w, `{"application_id":"a","rules":[]}`)
			}))
			defer srv.Close()
			var body map[string]any
			if err := json.Unmarshal([]byte(c.spec), &body); err != nil {
				t.Fatal(err)
			}
			api := rest.New(Vendor, srv.URL, map[string]string{"secretKey": "k"})
			err := policyRules(t.Context(), api, nil, map[string]string{"policy_id": "p"}, body)
			if (err != nil) != (c.fails != "") || err != nil && !strings.Contains(err.Error(), c.fails) {
				t.Errorf("error %v, want %q", err, c.fails)
			}
		})
	}
}
