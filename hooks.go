// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/reconciler"
	"github.com/highfivelabs/krm-rest-runtime/rest"
)

// Hooks are what types.yaml cannot say about a kind.
var Hooks = map[string][]reconciler.Hook{
	"IamPolicy": {policyRules},
}

const (
	rulesPath     = "/iam/v1alpha1/rules"
	rulesPageSize = 100
)

// policyRules replaces an IAM policy's rules when they are not the spec's.
// The API takes them with the policy only when it is created. Afterwards they
// are read and written by calls of their own, and an update that names them
// changes nothing.
func policyRules(ctx context.Context, api *rest.Client, _ *descriptor.Kind, params map[string]string, body map[string]any) error {
	id := params["policy_id"]
	want, managed := body["rules"].([]any)
	if id == "" || !managed {
		return nil // to be created, with its rules; or the spec leaves them alone
	}
	have, err := readRules(ctx, api, id)
	if err == nil && sameRules(want, have) {
		return nil
	}
	var now any
	if err == nil {
		now, err = api.Do(ctx, http.MethodGet, policyPath(id), nil)
	}
	if errors.Is(err, rest.ErrNotFound) {
		return nil // the policy is gone: made again, with its rules
	}
	if err != nil {
		return fmt.Errorf("spec.rules: %w", err)
	}
	// From here a 404 is of something the spec names, not of the policy.
	policy, _ := now.(map[string]any)
	moved, err := movePrincipal(ctx, api, id, policy, body)
	if err == nil {
		err = writeRules(ctx, api, id, want)
	}
	if err != nil && moved {
		return fmt.Errorf("spec.rules: the principal changes with the rules, and the policy has no rules until this succeeds: %w", err)
	}
	if err != nil {
		return fmt.Errorf("spec.rules: %w", err)
	}
	return nil
}

func policyPath(id string) string { return "/iam/v1alpha1/policies/" + url.PathEscape(id) }

// principals are the fields that say whom a policy is for: one is set.
var principals = []string{"user_id", "group_id", "application_id", "no_principal"}

// movePrincipal gives a policy whose rules are about to change the spec's
// principal, if it has another. The policy has no rules on the way: the old
// principal never gets the new ones, nor the new principal the old ones. It
// reports whether it took the rules away.
func movePrincipal(ctx context.Context, api *rest.Client, id string, now, body map[string]any) (bool, error) {
	to := map[string]any{}
	for _, f := range principals {
		if v, ok := body[f]; ok {
			to[f] = v
		}
	}
	if reconciler.Drift(to, now, nil) == "" {
		return false, nil
	}
	if err := writeRules(ctx, api, id, []any{}); err != nil {
		return false, err
	}
	_, err := api.Do(ctx, http.MethodPatch, policyPath(id), to)
	return true, err
}

// writeRules replaces every rule of a policy.
func writeRules(ctx context.Context, api *rest.Client, policy string, rules []any) error {
	_, err := api.Do(ctx, http.MethodPut, rulesPath, map[string]any{"policy_id": policy, "rules": rules})
	return err
}

// readRules is every rule of a policy.
func readRules(ctx context.Context, api *rest.Client, policy string) ([]any, error) {
	var all []any
	for page := 1; ; page++ {
		resp, err := api.Do(ctx, http.MethodGet, fmt.Sprintf("%s?policy_id=%s&page=%d&page_size=%d", rulesPath, url.QueryEscape(policy), page, rulesPageSize), nil)
		if err != nil {
			return nil, err
		}
		answer, _ := resp.(map[string]any)
		rules, ok := answer["rules"].([]any)
		if !ok {
			return nil, errors.New("the API's answer has no rules")
		}
		if all = append(all, rules...); len(rules) < rulesPageSize {
			return all, nil
		}
	}
}

// sameRules reports whether two lists hold the same rules, in any order.
func sameRules(a, b []any) bool {
	return slices.Equal(ruleKeys(a), ruleKeys(b))
}

// ruleKeys is each rule as text, sorted: what it grants or denies, on what
// and when, without the IDs and names the API adds.
func ruleKeys(rules []any) []string {
	keys := make([]string, 0, len(rules))
	for _, r := range rules {
		rule, _ := r.(map[string]any)
		names := func(field string) []string {
			list, _ := rule[field].([]any)
			out := make([]string, 0, len(list))
			for _, v := range list {
				out = append(out, descriptor.Text(v))
			}
			slices.Sort(out)
			return out
		}
		text := func(field string) string {
			s, _ := rule[field].(string)
			return s
		}
		deny, _ := rule["deny"].(bool)
		keys = append(keys, fmt.Sprintf("%q %q %q %q %t", names("permission_set_names"), names("project_ids"), text("organization_id"), text("condition"), deny))
	}
	slices.Sort(keys)
	return keys
}
