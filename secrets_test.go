// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"regexp"
	"slices"
	"testing"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
)

// A secret the API answers is a secret output, so it never goes in a status.
func TestAnsweredSecretsAreSecretOutputs(t *testing.T) {
	secret := regexp.MustCompile(`(^|_)(password|private_key|secret_key|token|download_url|vnc_url)$`)
	file, err := descriptor.Parse(Types)
	if err != nil {
		t.Fatal(err)
	}
	outputs := map[string][]string{}
	for _, k := range file.Reconcilable().Kinds {
		outputs[k.Kind] = k.SecretOutputs
		for f := range k.ServerFields {
			if secret.MatchString(f) && !slices.Contains(k.SecretOutputs, f) {
				t.Errorf("%s: the API answers %s, which would go in the status: add it to vendor.yaml's secretOutputs", k.Kind, f)
			}
		}
	}
	// Those inside an object, which serverFields does not show.
	for kind, fields := range map[string][]string{
		"AppleSiliconRunner": {"configuration.github_configuration.token", "configuration.gitlab_configuration.token"},
		"AppleSiliconServer": {"runner_configuration.token"},
		"BaremetalServer":    {"rescue_server.password"},
	} {
		for _, f := range fields {
			if !slices.Contains(outputs[kind], f) {
				t.Errorf("%s: %s is not a secret output", kind, f)
			}
		}
	}
}
