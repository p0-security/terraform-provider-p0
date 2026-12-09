package installentraidawsiamfederation

import (
	"context"
	"fmt"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/p0-security/terraform-provider-p0/internal"
	"github.com/p0-security/terraform-provider-p0/internal/common"
	installresources "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install"
)

// copy of internal/provider/resources/install/pingfederate-aws-iam-federation/app.go, renamed for
// Entra ID (AWS IAM Federation), with the tenant, SAML app and claims app IDs in place of
// PingFederate's URL and role source. Entra ID reads the roles from P0 at sign-in, so
// there is no connector and no secret.

const EntraIdAwsIamFederationKey = "entra-id-aws-iam-federation"

// P0's rules for the app's ID and fields, from
// packages/integrations/entra-id-aws-iam-federation/shared/src/components.ts in the app.

// The app's ID names its Terraform resources in P0, so it follows a DNS label's rule
// (`isItemId`).
var AppIdRegex = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

const AppIdMaxLength = 63

// An Entra tenant ID or application ID (GUID_PATTERN).
var GuidRegex = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// P0's messages (INVALID_TENANT_ID, INVALID_SAML_APP_ID, INVALID_CLAIMS_APP_ID), without
// their full stop, because the framework's validator ends the sentence with the value.
const (
	invalidTenantId    = "Enter the Directory (tenant) ID from Entra's Overview page, such as 00000000-0000-0000-0000-000000000000"
	invalidSamlAppId   = "Enter the Application ID of the enterprise application that signs users in to AWS"
	invalidClaimsAppId = "Enter the Application (client) ID of the app registration that the custom authentication extension authenticates with"
)

var _ resource.Resource = &EntraIdAwsIamFederationApp{}
var _ resource.ResourceWithConfigure = &EntraIdAwsIamFederationApp{}
var _ resource.ResourceWithImportState = &EntraIdAwsIamFederationApp{}

type EntraIdAwsIamFederationApp struct {
	installer *common.Install
}

type entraIdAwsIamFederationAppModel struct {
	Id              types.String `tfsdk:"id"`
	TenantId        types.String `tfsdk:"tenant_id"`
	SamlAppId       types.String `tfsdk:"saml_app_id"`
	ClaimsAppId     types.String `tfsdk:"claims_app_id"`
	SamlMetadataUrl types.String `tfsdk:"saml_metadata_url"`
	State           types.String `tfsdk:"state"`
}

type entraIdAwsIamFederationAppJson struct {
	TenantId    *string `json:"tenantId,omitempty"`
	SamlAppId   *string `json:"samlAppId,omitempty"`
	ClaimsAppId *string `json:"claimsAppId,omitempty"`
	State       *string `json:"state,omitempty"`
}

// What P0 computes for the item without storing it.
type entraIdAwsIamFederationAppMetadataJson struct {
	SamlMetadataUrl *string `json:"samlMetadataUrl,omitempty"`
}

type entraIdAwsIamFederationAppApi struct {
	Item     *entraIdAwsIamFederationAppJson         `json:"item"`
	Metadata *entraIdAwsIamFederationAppMetadataJson `json:"metadata,omitempty"`
}

func NewEntraIdAwsIamFederationApp() resource.Resource {
	return &EntraIdAwsIamFederationApp{}
}

func (*EntraIdAwsIamFederationApp) Metadata(_ context.Context, req resource.MetadataRequest, res *resource.MetadataResponse) {
	res.TypeName = req.ProviderTypeName + "_entra_id_aws_iam_federation_app"
}

func guidAttribute(description string, message string) schema.StringAttribute {
	return schema.StringAttribute{
		Required:            true,
		MarkdownDescription: description,
		Validators:          []validator.String{stringvalidator.RegexMatches(GuidRegex, message)},
		PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
	}
}

func (*EntraIdAwsIamFederationApp) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: `A Microsoft Entra ID enterprise application that signs users in to AWS. A ` + "`p0_aws_iam_federation`" + ` resource has an AWS account trust it.

Entra ID reads each user's AWS roles from P0 at each sign-in, through a custom authentication extension. P0 calls nothing in your tenant and holds no secret. It accepts only tokens that Entra ID issues for ` + "`claims_app_id`" + `. A grant or a revoke takes effect at the user's next sign-in.

P0 fixes every field when it adds the app, so changing one replaces the installation. If the app is already added in P0, import it rather than creating it: P0 refuses to add an app twice.

Creating this resource doesn't call Entra ID, so a mistake in Entra ID's setup shows as a failed sign-in. Set up Entra ID with these values:

- A custom authentication extension for the ` + "`TokenIssuanceStart`" + ` event, whose target URL is ` + "`<P0 API URL>/integrations/entra-id-aws-iam-federation/<org>/apps/<id>/claims`" + `, and whose claims are ` + "`awsRoles`" + ` and ` + "`sessionName`" + `. It authenticates with the app registration ` + "`claims_app_id`" + `, which needs admin consent for Microsoft Graph's ` + "`CustomAuthenticationExtension.Receive.Payload`" + `.

- The enterprise application ` + "`saml_app_id`" + `, with the identifier ` + "`urn:amazon:webservices`" + ` and the reply URL ` + "`https://signin.aws.amazon.com/saml`" + `. Use the extension as its custom claims provider, and map ` + "`awsRoles`" + ` to ` + "`https://aws.amazon.com/SAML/Attributes/Role`" + ` and ` + "`sessionName`" + ` to ` + "`https://aws.amazon.com/SAML/Attributes/RoleSessionName`" + `.

**Note:** This integration is currently in preview.

For the install steps, see [Entra ID (AWS IAM Federation)](https://docs.p0.dev/integrations/resource-integrations/aws/installation-methods/aws-iam-federation/entra-id).`,
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "A name you choose for the app, such as `acme-aws`. Use lowercase letters, digits and hyphens only, starting and ending with a letter or digit, up to 63 characters.",
				Validators: []validator.String{
					stringvalidator.LengthAtMost(AppIdMaxLength),
					stringvalidator.RegexMatches(AppIdRegex, fmt.Sprintf(
						"Use lowercase letters, digits and hyphens only, starting and ending with a letter or digit, up to %d characters",
						AppIdMaxLength,
					)),
				},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"tenant_id":     guidAttribute("The Directory (tenant) ID of your Entra tenant.", invalidTenantId),
			"saml_app_id":   guidAttribute("The Application ID of the enterprise application that signs users in to AWS. P0 reads its SAML metadata.", invalidSamlAppId),
			"claims_app_id": guidAttribute("The Application (client) ID of the app registration that the custom authentication extension authenticates with. Not the extension's own ID.", invalidClaimsAppId),
			"saml_metadata_url": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The URL of the app's SAML metadata. Create each AWS account's SAML provider from it.",
			},
			"state": common.StateAttribute,
		},
	}
}

func (r *EntraIdAwsIamFederationApp) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	data := internal.Configure(&req, resp)
	r.installer = &common.Install{
		Integration:        EntraIdAwsIamFederationKey,
		Component:          installresources.App,
		ProviderData:       data,
		GetId:              r.getId,
		GetItemJson:        r.getItemJson,
		FromJson:           r.fromJson,
		ToJson:             r.toJson,
		DescribeCheckError: describeCheckError,
	}
}

func describeCheckError(id string, err error) (string, string) {
	return "Entra ID (AWS IAM Federation) app install check failed",
		fmt.Sprintf("P0 rejected the install check for the Entra ID (AWS IAM Federation) app %q:\n\n%s", id, err)
}

func (r *EntraIdAwsIamFederationApp) getId(data any) *string {
	model, ok := data.(*entraIdAwsIamFederationAppModel)
	if !ok {
		return nil
	}
	str := model.Id.ValueString()
	return &str
}

// Returns the whole response rather than the item alone, because the metadata URL is in
// the response's metadata, beside the item.
func (r *EntraIdAwsIamFederationApp) getItemJson(json any) any {
	inner, ok := json.(*entraIdAwsIamFederationAppApi)
	if !ok || inner.Item == nil {
		return nil
	}
	return inner
}

func (r *EntraIdAwsIamFederationApp) fromJson(_ context.Context, _ *diag.Diagnostics, id string, json any) any {
	api, ok := json.(*entraIdAwsIamFederationAppApi)
	if !ok || api.Item == nil {
		return nil
	}
	samlMetadataUrl := types.StringNull()
	if api.Metadata != nil {
		samlMetadataUrl = types.StringPointerValue(api.Metadata.SamlMetadataUrl)
	}
	return &entraIdAwsIamFederationAppModel{
		Id:              types.StringValue(id),
		TenantId:        types.StringPointerValue(api.Item.TenantId),
		SamlAppId:       types.StringPointerValue(api.Item.SamlAppId),
		ClaimsAppId:     types.StringPointerValue(api.Item.ClaimsAppId),
		SamlMetadataUrl: samlMetadataUrl,
		State:           types.StringPointerValue(api.Item.State),
	}
}

// The body of the PUT that stages the item, and of verify and configure.
func (r *EntraIdAwsIamFederationApp) toJson(data any) any {
	datav, ok := data.(*entraIdAwsIamFederationAppModel)
	if !ok {
		return nil
	}
	return &entraIdAwsIamFederationAppJson{
		TenantId:    datav.TenantId.ValueStringPointer(),
		SamlAppId:   datav.SamlAppId.ValueStringPointer(),
		ClaimsAppId: datav.ClaimsAppId.ValueStringPointer(),
	}
}

func (r *EntraIdAwsIamFederationApp) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var json entraIdAwsIamFederationAppApi
	var data entraIdAwsIamFederationAppModel

	r.installer.EnsureConfig(ctx, &resp.Diagnostics, &req.Plan, &resp.State, &data)
	if resp.Diagnostics.HasError() {
		return
	}

	r.installer.Stage(ctx, &resp.Diagnostics, &req.Plan, &resp.State, &json, &data, r.toJson(&data))
	if resp.Diagnostics.HasError() {
		return
	}

	r.installer.UpsertFromStage(ctx, &resp.Diagnostics, &req.Plan, &resp.State, &json, &data)
}

func (r *EntraIdAwsIamFederationApp) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	r.installer.Read(ctx, &resp.Diagnostics, &resp.State, &entraIdAwsIamFederationAppApi{}, &entraIdAwsIamFederationAppModel{})
}

// Every field replaces the app, so an update only finishes an install that stopped
// before configure.
func (r *EntraIdAwsIamFederationApp) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var state types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("state"), &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	upsert := r.installer.UpsertFromConfigure
	if state.ValueString() == common.StateStage {
		upsert = r.installer.UpsertFromStage
	}
	upsert(ctx, &resp.Diagnostics, &req.Plan, &resp.State, &entraIdAwsIamFederationAppApi{}, &entraIdAwsIamFederationAppModel{})
}

func (r *EntraIdAwsIamFederationApp) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	r.installer.Delete(ctx, &resp.Diagnostics, &req.State, &entraIdAwsIamFederationAppModel{})
}

func (r *EntraIdAwsIamFederationApp) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
