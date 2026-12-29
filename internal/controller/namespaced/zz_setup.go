// SPDX-FileCopyrightText: 2026 The Crossplane Authors <https://crossplane.io>
//
// SPDX-License-Identifier: Apache-2.0

package controller

import (
	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/crossplane/upjet/v2/pkg/controller"

	apikey "github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/account/apikey"
	auth "github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/auth/auth"
	oauthclient "github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/auth/oauthclient"
	oauthprovider "github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/auth/oauthprovider"
	oauthserver "github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/auth/oauthserver"
	trusteddomain "github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/auth/trusteddomain"
	backupschedule "github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/branch/backupschedule"
	branch "github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/branch/branch"
	connectionuri "github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/branch/connectionuri"
	customdomain "github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/branch/customdomain"
	database "github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/branch/database"
	endpoint "github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/branch/endpoint"
	realtime "github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/branch/realtime"
	realtimesecret "github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/branch/realtimesecret"
	role "github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/branch/role"
	rolepassword "github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/branch/rolepassword"
	servicecredential "github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/branch/servicecredential"
	snapshot "github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/branch/snapshot"
	dataapi "github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/dataapi/dataapi"
	jwksurl "github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/dataapi/jwksurl"
	function "github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/functions/function"
	trigger "github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/functions/trigger"
	apikeyorganization "github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/organization/apikey"
	memberrole "github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/organization/memberrole"
	spendinglimit "github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/organization/spendinglimit"
	vpcendpointassignment "github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/organization/vpcendpointassignment"
	memberroleproject "github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/project/memberrole"
	permission "github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/project/permission"
	project "github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/project/project"
	vpcendpointrestriction "github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/project/vpcendpointrestriction"
	providerconfig "github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/providerconfig"
	bucket "github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/storage/bucket"
	bucketobject "github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/storage/bucketobject"
)

// Setup creates all controllers with the supplied logger and adds them to
// the supplied manager.
func Setup(mgr ctrl.Manager, o controller.Options) error {
	for _, setup := range []func(ctrl.Manager, controller.Options) error{
		apikey.Setup,
		auth.Setup,
		oauthclient.Setup,
		oauthprovider.Setup,
		oauthserver.Setup,
		trusteddomain.Setup,
		backupschedule.Setup,
		branch.Setup,
		connectionuri.Setup,
		customdomain.Setup,
		database.Setup,
		endpoint.Setup,
		realtime.Setup,
		realtimesecret.Setup,
		role.Setup,
		rolepassword.Setup,
		servicecredential.Setup,
		snapshot.Setup,
		dataapi.Setup,
		jwksurl.Setup,
		function.Setup,
		trigger.Setup,
		apikeyorganization.Setup,
		memberrole.Setup,
		spendinglimit.Setup,
		vpcendpointassignment.Setup,
		memberroleproject.Setup,
		permission.Setup,
		project.Setup,
		vpcendpointrestriction.Setup,
		providerconfig.Setup,
		bucket.Setup,
		bucketobject.Setup,
	} {
		if err := setup(mgr, o); err != nil {
			return err
		}
	}
	return nil
}

// SetupGated creates all controllers with the supplied logger and adds them to
// the supplied manager gated.
func SetupGated(mgr ctrl.Manager, o controller.Options) error {
	for _, setup := range []func(ctrl.Manager, controller.Options) error{
		apikey.SetupGated,
		auth.SetupGated,
		oauthclient.SetupGated,
		oauthprovider.SetupGated,
		oauthserver.SetupGated,
		trusteddomain.SetupGated,
		backupschedule.SetupGated,
		branch.SetupGated,
		connectionuri.SetupGated,
		customdomain.SetupGated,
		database.SetupGated,
		endpoint.SetupGated,
		realtime.SetupGated,
		realtimesecret.SetupGated,
		role.SetupGated,
		rolepassword.SetupGated,
		servicecredential.SetupGated,
		snapshot.SetupGated,
		dataapi.SetupGated,
		jwksurl.SetupGated,
		function.SetupGated,
		trigger.SetupGated,
		apikeyorganization.SetupGated,
		memberrole.SetupGated,
		spendinglimit.SetupGated,
		vpcendpointassignment.SetupGated,
		memberroleproject.SetupGated,
		permission.SetupGated,
		project.SetupGated,
		vpcendpointrestriction.SetupGated,
		providerconfig.SetupGated,
		bucket.SetupGated,
		bucketobject.SetupGated,
	} {
		if err := setup(mgr, o); err != nil {
			return err
		}
	}
	return nil
}

// SetupWebhookWithManager registers conversion webhooks for all resource kinds in the group.
func SetupWebhookWithManager(mgr ctrl.Manager) error {
	for _, setup := range []func(ctrl.Manager) error{
		apikey.SetupWebhookWithManager,
		auth.SetupWebhookWithManager,
		oauthclient.SetupWebhookWithManager,
		oauthprovider.SetupWebhookWithManager,
		oauthserver.SetupWebhookWithManager,
		trusteddomain.SetupWebhookWithManager,
		backupschedule.SetupWebhookWithManager,
		branch.SetupWebhookWithManager,
		connectionuri.SetupWebhookWithManager,
		customdomain.SetupWebhookWithManager,
		database.SetupWebhookWithManager,
		endpoint.SetupWebhookWithManager,
		realtime.SetupWebhookWithManager,
		realtimesecret.SetupWebhookWithManager,
		role.SetupWebhookWithManager,
		rolepassword.SetupWebhookWithManager,
		servicecredential.SetupWebhookWithManager,
		snapshot.SetupWebhookWithManager,
		dataapi.SetupWebhookWithManager,
		jwksurl.SetupWebhookWithManager,
		function.SetupWebhookWithManager,
		trigger.SetupWebhookWithManager,
		apikeyorganization.SetupWebhookWithManager,
		memberrole.SetupWebhookWithManager,
		spendinglimit.SetupWebhookWithManager,
		vpcendpointassignment.SetupWebhookWithManager,
		memberroleproject.SetupWebhookWithManager,
		permission.SetupWebhookWithManager,
		project.SetupWebhookWithManager,
		vpcendpointrestriction.SetupWebhookWithManager,
		providerconfig.SetupWebhookWithManager,
		bucket.SetupWebhookWithManager,
		bucketobject.SetupWebhookWithManager,
	} {
		if err := setup(mgr); err != nil {
			return err
		}
	}
	return nil
}
