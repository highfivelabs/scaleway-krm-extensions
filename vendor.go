// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"net/http"

	"github.com/highfivelabs/krm-rest-runtime/rest"
)

// Vendor is how the manager reaches Scaleway's API: one host, with an IAM
// API key's secret key in X-Auth-Token.
var Vendor = &rest.Vendor{
	Name:           "scaleway",
	DefaultBaseURL: "https://api.scaleway.com",
	// AllowedHosts: under the "public" endpoint policy (--endpoints),
	// only the API's host.
	AllowedHosts: []string{"api.scaleway.com"},
	// A conservative default; --api-qps names another.
	RateLimit:      rest.RateLimit{QPS: 1, Burst: 20},
	CredentialKeys: []string{"secretKey"},
	Authorize:      func(r *http.Request, c map[string]string) { r.Header.Set("X-Auth-Token", c["secretKey"]) },
}
