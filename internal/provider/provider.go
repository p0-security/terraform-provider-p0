// Copyright (c) HashiCorp, Inc. and P0 Security, Inc.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sync"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/function"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/p0-security/terraform-provider-p0/internal"
	installawss3audit "github.com/p0-security/terraform-provider-p0/internal/provider/event_collectors/install/aws-s3-audit"
	installawssqs "github.com/p0-security/terraform-provider-p0/internal/provider/event_collectors/install/aws-sqs"
	installdatadog "github.com/p0-security/terraform-provider-p0/internal/provider/event_collectors/install/datadog"
	installsplunk "github.com/p0-security/terraform-provider-p0/internal/provider/event_collectors/install/splunk"
	accesspolicy "github.com/p0-security/terraform-provider-p0/internal/provider/resources/access_policy"
	installaigateway "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/ai_gateway"
	installapp "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/app"
	installargocd "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/argocd"
	installauth0 "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/auth0"
	installaws "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/aws"
	installawscloudwatch "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/aws-cloudwatch"
	installawsiamfederation "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/aws-iam-federation"
	installawslambdanotifier "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/aws-lambda-notifier"
	installawsmidc "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/aws-midc"
	installawsoidc "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/aws-oidc"
	installawssm "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/aws-sm"
	installawsssmai "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/aws-ssm-ai"
	installazure "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/azure"
	installclickhouse "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/clickhouse"
	installcloudflareai "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/cloudflare-ai"
	installdatabricks "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/databricks"
	installdatabricksai "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/databricks-ai"
	installdatadogai "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/datadog-ai"
	installdocker "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/docker"
	installdynamodbai "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/dynamodb-ai"
	installentraid "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/entra-id"
	installentraidai "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/entra-id-ai"
	installentraidawsiamfederation "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/entra-id-aws-iam-federation"
	installfiletransfer "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/file_transfer"
	installgcp "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/gcp"
	installgcpcloudlogging "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/gcp-cloud-logging"
	installgcpcloudsql "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/gcp-cloudsql"
	installgcpserviceaccount "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/gcp-service-account"
	installgcpsm "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/gcp-sm"
	installgcpwif "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/gcp-wif"
	installgitguardianai "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/gitguardian-ai"
	installgithub "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/github"
	installgithubai "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/github-ai"
	installgithubrepositories "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/github-repositories"
	installgitlabai "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/gitlab-ai"
	installgoogledriveai "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/google-drive-ai"
	installharbor "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/harbor"
	installidentityprovider "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/identity-provider"
	installintegrationitem "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/integration-item"
	installjiraai "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/jira-ai"
	installjiratracker "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/jira-tracker"
	installk8s "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/k8s"
	installlaunchdarkly "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/launchdarkly"
	installlookerai "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/looker-ai"
	installmiroai "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/miro-ai"
	installmongodbatlasai "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/mongodb-atlas-ai"
	installmysql "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/mysql"
	installokta "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/okta"
	installoktaawsiamfederation "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/okta-aws-iam-federation"
	installonepassword "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/onepassword"
	installpagerdutyai "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/pagerduty-ai"
	installpingfederateawsiamfederation "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/pingfederate-aws-iam-federation"
	installpingoneawsiamfederation "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/pingone-aws-iam-federation"
	installpostgres "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/postgres"
	installpostgresai "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/postgres-ai"
	installrds "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/rds"
	installredshiftai "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/redshift-ai"
	installsalesforceai "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/salesforce-ai"
	installservicenowai "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/servicenow-ai"
	installsharepointai "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/sharepoint-ai"
	installsnowflakeai "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/snowflake-ai"
	installssh "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/ssh"
	installtableauai "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/tableau-ai"
	installtailscale "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/tailscale"
	"github.com/p0-security/terraform-provider-p0/internal/provider/resources/settings"
)

// Ensure P0Provider satisfies various provider interfaces.
var _ provider.Provider = &P0Provider{}
var _ provider.ProviderWithFunctions = &P0Provider{}

// P0Provider defines the provider implementation.
type P0Provider struct {
	// version is set to the provider version on release, "dev" when the
	// provider is built and ran locally, and "test" when running acceptance
	// testing.
	version string
}

// P0ProviderModel describes the provider data model.
type P0ProviderModel struct {
	Host                   types.String `tfsdk:"host"`
	Org                    types.String `tfsdk:"org"`
	ApiToken               types.String `tfsdk:"api_token"`
	EnablePreviewResources types.Bool   `tfsdk:"enable_preview_resources"`
}

func (p *P0Provider) Metadata(ctx context.Context, req provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "p0"
	resp.Version = p.version
}

func (p *P0Provider) Schema(ctx context.Context, req provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: `Configures a P0 organization. Requires a P0 account. Go to https://p0.app to create an account.

You must also configure a P0 API token (on your P0 app "/settings" page). Pass it via the ` + "`api_token`" + ` provider
attribute, or by setting the ` + "`P0_API_TOKEN`" + ` environment variable. The ` + "`api_token`" + ` attribute takes
precedence when both are set.

All API requests made by this provider include a ` + "`User-Agent`" + ` header of the form
` + "`terraform-provider-p0/<provider-version> Terraform/<terraform-version>`" + `, so provider traffic can be
identified in P0 API logs.`,
		Attributes: map[string]schema.Attribute{
			"host": schema.StringAttribute{
				MarkdownDescription: "Your P0 application API host (defaults to `https://api.p0.app`)",
				Optional:            true,
			},
			"org": schema.StringAttribute{
				MarkdownDescription: "Your P0 organization identifier",
				Required:            true,
			},
			"api_token": schema.StringAttribute{
				MarkdownDescription: "Your P0 API token. If unset, falls back to the `P0_API_TOKEN` environment variable.",
				Optional:            true,
				Sensitive:           true,
			},
			"enable_preview_resources": schema.BoolAttribute{
				MarkdownDescription: "Set to `true` to use preview resources. Defaults to `false`. Preview resources may change their schema in a minor version of this provider, so pin the provider version when you use them.",
				Optional:            true,
			},
		},
	}
}

// resolveApiToken returns the P0 API token to authenticate with, consulting the
// following sources in order of precedence: the api_token provider attribute,
// the P0_API_TOKEN environment variable, and the P0 CLI session (whose OIDC
// credential is exchanged for a Firebase ID token).
func resolveApiToken(ctx context.Context, model P0ProviderModel, diags *diag.Diagnostics) string {
	var token string
	if !model.ApiToken.IsNull() && !model.ApiToken.IsUnknown() {
		token = model.ApiToken.ValueString()
	} else if envToken, ok := os.LookupEnv("P0_API_TOKEN"); ok {
		token = envToken
	} else {
		cliToken, err := cliFirebaseToken(ctx)
		if err != nil && !errors.Is(err, errNoCliSession) {
			diags.AddError("Could not authenticate using the P0 CLI session", err.Error())
			return ""
		}
		// A missing CLI session falls through to the "no auth configured" error below.
		token = cliToken
	}
	if token == "" {
		diags.AddError(
			"No P0 authentication configured",
			fmt.Sprintf(
				"Authentication is required to use the P0 Terraform provider. Either login via the P0 CLI or provide an API token via the `api_token` provider attribute or the P0_API_TOKEN environment variable. To create a token, navigate to https://p0.app/o/%s/settings.",
				model.Org.ValueString(),
			),
		)
	}
	return token
}

func (p *P0Provider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var model P0ProviderModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &model)...)

	if model.Org.IsUnknown() {
		resp.Diagnostics.AddError(
			"P0 organization identifier is required",
			"This is the identifier you use when logging in to https://p0.app.",
		)
	}

	api_token := resolveApiToken(ctx, model, &resp.Diagnostics)

	p0_host := model.Host.ValueString()
	if p0_host == "" {
		p0_host = "https://api.p0.app"
	}

	if resp.Diagnostics.HasError() {
		return
	}

	data := internal.P0ProviderData{
		Authentication: fmt.Sprintf("Bearer %s", api_token),
		UserAgent:      fmt.Sprintf("terraform-provider-p0/%s Terraform/%s", p.version, req.TerraformVersion),
		Client:         http.DefaultClient,
		BaseUrl:        fmt.Sprintf("%s/o/%s", p0_host, model.Org.ValueString()),
		// Each resource gets its own copy of data; they share this throttle,
		// so a 429 on any of them pauses them all.
		Throttle:                internal.NewThrottle(),
		PolicyWriteLock:         &sync.Mutex{},
		PreviewResourcesEnabled: model.EnablePreviewResources.ValueBool(),
	}
	resp.DataSourceData = data
	resp.ResourceData = data
}

func (p *P0Provider) Resources(ctx context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		accesspolicy.NewAccessBundle,
		accesspolicy.NewAccessPolicy,
		accesspolicy.NewRoutingRule, // deprecated alias of p0_access_policy
		settings.NewOwnerUser,
		settings.NewOwnerGroup,
		settings.NewSecurityReviewerUser,
		settings.NewSecurityReviewerGroup,
		settings.NewAssessmentUser,
		settings.NewAssessmentGroup,
		settings.NewAssessmentViewerUser,
		settings.NewAssessmentViewerGroup,
		settings.NewAccessDurations,
		settings.NewExpiryOptions,
		installaws.NewAwsIamWrite,
		installaws.NewIamWriteStagedAws,
		installaws.NewAwsInventory,
		installaws.NewAwsInventoryStaged,
		installaws.NewAwsFunctionCallerStaged,
		installaws.NewAwsFunctionCaller,
		installawslambdanotifier.NewAwsLambdaNotifier,
		installawsiamfederation.NewAwsIamFederation,
		installawsiamfederation.NewAwsIamFederationStaged,
		installawsmidc.NewAwsMidc,
		installawsmidc.NewAwsMidcStaged,
		installk8s.NewAwsKubernetes,
		installk8s.NewKubernetesStagedAws,
		installazure.NewAzure,
		installazure.NewAzureApp,
		installazure.NewAzureAppStaged,
		installazure.NewAzureBastionHost,
		installazure.NewAzureBastionHostStaged,
		installazure.NewAzureIamWrite,
		installazure.NewAzureIamWriteStaged,
		installazure.NewAzureJumpHost,
		installgcp.NewGcp,
		installgcp.NewGcpAccessLogs,
		installgcp.NewGcpIamAssessment,
		installgcp.NewGcpIamAssessmentStaged,
		installgcp.NewGcpIamWrite,
		installgcp.NewGcpIamWriteStaged,
		installgcp.NewGcpOrgAccessLogs,
		installgcp.NewGcpOrgIamAssessment,
		installgcp.NewGcpSecurityPerimeter,
		installgcp.NewGcpSecurityPerimeterStage,
		installgcp.NewGcpSharingRestriction,
		installssh.NewSshAwsIamWrite,
		installssh.NewSshGcpIamWrite,
		installssh.NewSshAzureIamWrite,
		installmysql.NewMysqlIamWriteStaged,
		installmysql.NewMysqlIamWrite,
		installpostgres.NewPostgresIamWriteStaged,
		installpostgres.NewPostgresIamWrite,
		installpostgresai.NewPostgresAiIamWriteStaged,
		installpostgresai.NewPostgresAiIamWrite,
		installokta.NewOktaDirectoryListingStaged,
		installokta.NewOktaDirectoryListing,
		installokta.NewOktaGroupAssignment,
		installrds.NewRdsIamWrite,
		installdynamodbai.NewDynamoDbAiIamWrite,
		installgcpcloudsql.NewGcpCloudSqlIamWriteStaged,
		installgcpcloudsql.NewGcpCloudSqlIamWrite,
		installgcpserviceaccount.NewGcpServiceAccountIamWriteStaged,
		installgcpserviceaccount.NewGcpServiceAccountIamWrite,
		installentraidai.NewEntraIdAiIamWriteStaged,
		installentraidai.NewEntraIdAiIamWrite,
		installsharepointai.NewSharePointAiConnectorStaged,
		installsharepointai.NewSharePointAiConnector,
		installgoogledriveai.NewGoogleDriveConnectorStaged,
		installgoogledriveai.NewGoogleDriveConnector,
		installgoogledriveai.NewGoogleDriveSharedDrive,
		installdocker.NewDockerConnectorStaged,
		installdocker.NewDockerConnector,
		installdocker.NewDockerOrganization,
		installclickhouse.NewClickHouseConnectorStaged,
		installclickhouse.NewClickHouseConnector,
		installclickhouse.NewClickHouseOrganization,
		installonepassword.NewOnePasswordConnectorStaged,
		installonepassword.NewOnePasswordConnector,
		installonepassword.NewOnePasswordAccount,
		installlaunchdarkly.NewLaunchDarklyConnectorStaged,
		installlaunchdarkly.NewLaunchDarklyConnector,
		installlaunchdarkly.NewLaunchDarklyAccount,
		installmiroai.NewMiroAiConnectorStaged,
		installmiroai.NewMiroAiConnector,
		installmiroai.NewMiroAiTeam,
		installharbor.NewHarborConnectorStaged,
		installharbor.NewHarborConnector,
		installharbor.NewHarborInstance,
		installjiraai.NewJiraAiConnectorStaged,
		installjiraai.NewJiraAiConnector,
		installjiraai.NewJiraAiSite,
		installjiraai.NewJiraAiPoolAccount,
		installjiratracker.NewJiraTrackerSite,
		installargocd.NewArgocdConnectorStaged,
		installargocd.NewArgocdConnector,
		installargocd.NewArgocdInstance,
		installauth0.NewAuth0ConnectorStaged,
		installauth0.NewAuth0Connector,
		installauth0.NewAuth0Tenant,
		installoktaawsiamfederation.NewOktaAwsIamFederationConnectorStaged,
		installoktaawsiamfederation.NewOktaAwsIamFederationConnector,
		installoktaawsiamfederation.NewOktaAwsIamFederationApp,
		installpingoneawsiamfederation.NewPingOneAwsIamFederationConnectorStaged,
		installpingoneawsiamfederation.NewPingOneAwsIamFederationConnector,
		installpingoneawsiamfederation.NewPingOneAwsIamFederationApp,
		installpingfederateawsiamfederation.NewPingFederateAwsIamFederationConnectorStaged,
		installpingfederateawsiamfederation.NewPingFederateAwsIamFederationConnector,
		installpingfederateawsiamfederation.NewPingFederateAwsIamFederationApp,
		installentraidawsiamfederation.NewEntraIdAwsIamFederationApp,
		installtailscale.NewTailscaleConnectorStaged,
		installtailscale.NewTailscaleConnector,
		installtailscale.NewTailscaleTailnet,
		installfiletransfer.NewFileTransferIamWrite,
		installawssm.NewAwsSmVault,
		installgcpsm.NewGcpSmVault,
		installapp.NewAppIamWrite,
		installsplunk.NewAuditLogs,
		installdatadog.NewAuditLogs,
		installawssqs.NewAuditLogsStaged,
		installawssqs.NewAuditLogs,
		installawss3audit.NewAuditLogsStaged,
		installawss3audit.NewAuditLogs,
		installawsoidc.NewAwsOidcIdentityStaged,
		installawsoidc.NewAwsOidcIdentity,
		installgcpwif.NewGcpWifIdentityStaged,
		installgcpwif.NewGcpWifIdentity,
		installgitguardianai.NewGitguardianAiCredentialStaged,
		installgitguardianai.NewGitguardianAiCredential,
		installgithubai.NewGithubAiCredentialStaged,
		installgithubai.NewGithubAiCredential,
		installcloudflareai.NewCloudflareAiCredentialStaged,
		installcloudflareai.NewCloudflareAiCredential,
		installdatadogai.NewDatadogAiCredentialStaged,
		installdatadogai.NewDatadogAiCredential,
		installgitlabai.NewGitlabAiCredentialStaged,
		installgitlabai.NewGitlabAiCredential,
		installmongodbatlasai.NewMongodbAtlasAiCredentialStaged,
		installmongodbatlasai.NewMongodbAtlasAiCredential,
		installpagerdutyai.NewPagerdutyAiCredentialStaged,
		installpagerdutyai.NewPagerdutyAiCredential,
		installsalesforceai.NewSalesforceAiOrgStaged,
		installsalesforceai.NewSalesforceAiOrg,
		installservicenowai.NewServiceNowAiInstanceStaged,
		installservicenowai.NewServiceNowAiInstance,
		installsnowflakeai.NewSnowflakeAiCredentialStaged,
		installsnowflakeai.NewSnowflakeAiCredential,
		installtableauai.NewTableauAiCredentialStaged,
		installtableauai.NewTableauAiCredential,
		installlookerai.NewLookerAiCredentialStaged,
		installlookerai.NewLookerAiCredential,
		installentraid.NewEntraIdStaged,
		installentraid.NewEntraId,
		installgithubrepositories.NewRepositoryAccess,
		installgithub.NewRepositoryAccess,
		installdatabricks.NewConnectorStaged,
		installdatabricks.NewConnector,
		installdatabricks.NewAccountStaged,
		installdatabricks.NewAccount,
		installdatabricks.NewWorkspace,
		installdatabricks.NewCatalog,
		installdatabricksai.NewConnectorStaged,
		installdatabricksai.NewConnector,
		installdatabricksai.NewAccountStaged,
		installdatabricksai.NewAccount,
		installredshiftai.NewConnectorStaged,
		installredshiftai.NewConnector,
		installredshiftai.NewClusterStaged,
		installredshiftai.NewCluster,
		installawsssmai.NewConnectorStaged,
		installawsssmai.NewConnector,
		installawscloudwatch.NewLogsStaged,
		installawscloudwatch.NewLogs,
		installgcpcloudlogging.NewProjectStaged,
		installgcpcloudlogging.NewProject,
		installgcpcloudlogging.NewOrganizationStaged,
		installgcpcloudlogging.NewOrganization,
		installaigateway.NewGatewayStaged,
		installaigateway.NewGateway,
		installaigateway.NewServer,
		installaigateway.NewLogProvider,
		installaigateway.NewLogProviderLink,
		installidentityprovider.NewIdentityProvider,
		installintegrationitem.NewIntegrationItemStaged,
		installintegrationitem.NewIntegrationItem,
	}
}

func (p *P0Provider) DataSources(ctx context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{}
}

func (p *P0Provider) Functions(ctx context.Context) []func() function.Function {
	return []func() function.Function{}
}

func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &P0Provider{
			version: version,
		}
	}
}
