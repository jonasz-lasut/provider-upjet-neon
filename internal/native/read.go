// SPDX-FileCopyrightText: 2026 The Crossplane Authors <https://crossplane.io>
//
// SPDX-License-Identifier: Apache-2.0

package native

import (
	"net/url"

	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
	neon "github.com/kislerdm/neon-sdk-go"
)

// Every kind has one function here, which does what the Open function of the
// upstream ephemeral resource does. The SDK puts its arguments into the URL as
// they are, so the names a user chooses are escaped first.

const errRealtimePending = "Neon is still applying a change to Realtime, and the secret may change with it"

// ReadConnectionURI reads the URI of a direct and of a pooled connection.
func ReadConnectionURI(c *neon.Client, a ConnectionURIArguments) (ConnectionURICredentials, error) {
	read := func(pooled bool) (string, error) {
		r, err := c.GetConnectionURI(a.ProjectID, a.BranchID, a.EndpointID, url.QueryEscape(a.Database), url.QueryEscape(a.Role), &pooled)
		return r.URI, err
	}
	direct, err := read(false)
	if err != nil {
		return ConnectionURICredentials{}, err
	}
	pooled, err := read(true)
	if err != nil {
		return ConnectionURICredentials{}, err
	}
	return ConnectionURICredentials{URI: direct, URIPooler: pooled}, nil
}

// ReadRolePassword reads the password of a role.
func ReadRolePassword(c *neon.Client, a RolePasswordArguments) (RolePasswordCredentials, error) {
	r, err := c.GetProjectBranchRolePassword(a.ProjectID, a.BranchID, url.PathEscape(a.Name))
	if err != nil {
		return RolePasswordCredentials{}, err
	}
	return RolePasswordCredentials{Password: r.Password}, nil
}

// ReadRealtimeSecret reads the secret of Realtime. While a rotation is pending
// Neon returns the previous secret, which is about to stop working.
func ReadRealtimeSecret(c *neon.Client, a RealtimeSecretArguments) (RealtimeSecretCredentials, error) {
	r, err := c.GetProjectBranchRealtimeSecret(a.ProjectID, a.BranchID)
	if err != nil {
		return RealtimeSecretCredentials{}, err
	}
	if r.Pending {
		return RealtimeSecretCredentials{}, errors.New(errRealtimePending)
	}
	return RealtimeSecretCredentials{Secret: r.Secret}, nil
}
