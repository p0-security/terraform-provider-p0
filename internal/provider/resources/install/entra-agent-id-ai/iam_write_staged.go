package installentraagentidai

import (
	"context"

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

var _ resource.Resource = &EntraAgentIdAiIamWriteStaged{}
var _ resource.ResourceWithConfigure = &EntraAgentIdAiIamWriteStaged{}
var _ resource.ResourceWithImportState = &EntraAgentIdAiIamWriteStaged{}

type EntraAgentIdAiIamWriteStaged struct {
	installer *common.Install
}

type entraAgentIdAiIamWriteStagedModel struct {
	DirectoryId         types.String `tfsdk:"directory_id"`
	SubscriptionId      types.String `tfsdk:"subscription_id"`
	Region              types.String `tfsdk:"region"`
	ServiceAccountEmail types.String `tfsdk:"service_account_email"`
	ServiceAccountId    types.String `tfsdk:"service_account_id"`
	ConnectorName       types.String `tfsdk:"connector_name"`
	State               types.String `tfsdk:"state"`
}

type entraAgentIdAiIamWriteStagedJson struct {
	SubscriptionId      *string `json:"subscriptionId,omitempty"`
	Region              *string `json:"region,omitempty"`
	ServiceAccountEmail *string `json:"serviceAccountEmail,omitempty"`
	ServiceAccountId    *string `json:"serviceAccountId,omitempty"`
	ConnectorName       *string `json:"connectorName,omitempty"`
	State               *string `json:"state,omitempty"`
}

type entraAgentIdAiIamWriteStagedApi struct {
	Item *entraAgentIdAiIamWriteStagedJson `json:"item"`
}

func NewEntraAgentIdAiIamWriteStaged() resource.Resource {
	return &EntraAgentIdAiIamWriteStaged{}
}

func (*EntraAgentIdAiIamWriteStaged) Metadata(_ context.Context, req resource.MetadataRequest, res *resource.MetadataResponse) {
	res.TypeName = req.ProviderTypeName + "_entra_agent_id_ai_staged"
}

// P0 accepts these only when it creates the item, since the connector's Terraform is
// rendered from them, so a change replaces the install.
func stagedInputAttribute(description string, validators ...validator.String) schema.StringAttribute {
	return schema.StringAttribute{
		Required:            true,
		MarkdownDescription: description,
		Validators:          validators,
		PlanModifiers: []planmodifier.String{
			stringplanmodifier.RequiresReplace(),
		},
	}
}

func (*EntraAgentIdAiIamWriteStaged) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: `A staged Microsoft Entra Agent ID (AI) installation for a Microsoft Entra directory. Staging picks the P0 service account that calls the connector, which the connector's app registration must trust.

Use the read-only ` + "`service_account_id`" + ` attribute as the subject of that app registration's federated identity credential, and deploy the connector's resource group, Container Apps environment and Container App, all named ` + "`connector_name`" + `, together with the agent identity blueprint and the sign-in client. Once they are deployed, create a ` + "`p0_entra_agent_id_ai`" + ` resource with the same ` + "`directory_id`" + ` to complete the installation.

**Prerequisites:** An Azure subscription that trusts the directory, and a P0 gateway, whose issuer the blueprint and the sign-in client trust.

A directory connects to one P0 organization, and P0 refuses to stage a directory that another P0 organization already uses. Each directory gets its own P0 service account, so for another service account, install Microsoft Entra Agent ID (AI) for another directory.

` + previewNote,
		Attributes: map[string]schema.Attribute{
			"directory_id": directoryIdAttribute(`The Microsoft Entra directory (tenant) ID, in lowercase, that P0 creates an agent identity in for each agentic grant`),
			"subscription_id": stagedInputAttribute(
				`The Azure subscription ID, in lowercase, that the connector's Container App is deployed in`,
				guidValidator("subscription ID"),
			),
			"region": stagedInputAttribute(
				`The Azure region the connector runs in, e.g. `+"`eastus`",
				stringvalidator.RegexMatches(azureRegionRegex, "Enter an Azure region name, e.g. eastus"),
			),
			"service_account_email": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: `The email of the P0 service account that calls the connector`,
			},
			"service_account_id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: `The numeric ID of the P0 service account that calls the connector. The connector of every Microsoft product integration in the directory trusts this account: the connector's app registration names it as the subject of a federated identity credential with issuer ` + "`https://accounts.google.com`" + `.`,
			},
			"connector_name": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: `The name to give the connector's resource group, Container Apps environment and Container App, where P0 looks for them`,
			},
			"state": common.StateAttribute,
		},
	}
}

func (r *EntraAgentIdAiIamWriteStaged) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	data := internal.Configure(&req, resp)
	r.installer = &common.Install{
		Integration:           EntraAgentIdAiKey,
		Component:             installresources.IamWrite,
		ProviderData:          data,
		GetId:                 r.getId,
		GetItemJson:           r.getItemJson,
		FromJson:              r.fromJson,
		ToJson:                r.toJson,
		DescribeWriteNotFound: describeNotOffered,
	}
}

// The item is keyed by the directory.
func (r *EntraAgentIdAiIamWriteStaged) getId(data any) *string {
	model, ok := data.(*entraAgentIdAiIamWriteStagedModel)
	if !ok {
		return nil
	}
	str := model.DirectoryId.ValueString()
	return &str
}

func (r *EntraAgentIdAiIamWriteStaged) getItemJson(json any) any {
	inner, ok := json.(*entraAgentIdAiIamWriteStagedApi)
	if !ok {
		return nil
	}
	return inner.Item
}

func (r *EntraAgentIdAiIamWriteStaged) fromJson(_ context.Context, _ *diag.Diagnostics, id string, json any) any {
	jsonv, ok := json.(*entraAgentIdAiIamWriteStagedJson)
	if !ok {
		return nil
	}

	return &entraAgentIdAiIamWriteStagedModel{
		DirectoryId:         types.StringValue(id),
		SubscriptionId:      types.StringPointerValue(jsonv.SubscriptionId),
		Region:              types.StringPointerValue(jsonv.Region),
		ServiceAccountEmail: types.StringPointerValue(jsonv.ServiceAccountEmail),
		ServiceAccountId:    types.StringPointerValue(jsonv.ServiceAccountId),
		ConnectorName:       types.StringPointerValue(jsonv.ConnectorName),
		State:               types.StringPointerValue(jsonv.State),
	}
}

// Sends only the inputs: P0 generates the service account and connector fields.
func (r *EntraAgentIdAiIamWriteStaged) toJson(data any) any {
	datav, ok := data.(*entraAgentIdAiIamWriteStagedModel)
	if !ok {
		return nil
	}
	return &entraAgentIdAiIamWriteStagedJson{
		SubscriptionId: datav.SubscriptionId.ValueStringPointer(),
		Region:         datav.Region.ValueStringPointer(),
	}
}

func (r *EntraAgentIdAiIamWriteStaged) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var json entraAgentIdAiIamWriteStagedApi
	var data entraAgentIdAiIamWriteStagedModel

	r.installer.EnsureConfig(ctx, &resp.Diagnostics, &req.Plan, &resp.State, &data)
	if resp.Diagnostics.HasError() {
		return
	}

	r.installer.Stage(ctx, &resp.Diagnostics, &req.Plan, &resp.State, &json, &data, r.toJson(&data))
}

func (r *EntraAgentIdAiIamWriteStaged) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	r.installer.Read(ctx, &resp.Diagnostics, &resp.State, &entraAgentIdAiIamWriteStagedApi{}, &entraAgentIdAiIamWriteStagedModel{})
}

// Every attribute that can be set requires replacement, so Terraform never
// updates a staged install in place. Staging it again would also return an
// installed item to the "stage" state.
func (r *EntraAgentIdAiIamWriteStaged) Update(context.Context, resource.UpdateRequest, *resource.UpdateResponse) {
}

func (r *EntraAgentIdAiIamWriteStaged) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	r.installer.Delete(ctx, &resp.Diagnostics, &req.State, &entraAgentIdAiIamWriteStagedModel{})
}

func (r *EntraAgentIdAiIamWriteStaged) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// The read that follows an import puts the ID in a URL path, where `12#34` reads
	// the item `12`, and the provider's client crashes on a path that doesn't parse,
	// such as one with `12%zz`. So the ID gets the configuration's directory_id check
	// first.
	result := &validator.StringResponse{}
	guidValidator("directory (tenant) ID").ValidateString(ctx, validator.StringRequest{
		Path:        path.Root("directory_id"),
		ConfigValue: types.StringValue(req.ID),
	}, result)
	resp.Diagnostics.Append(result.Diagnostics...)
	if resp.Diagnostics.HasError() {
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("directory_id"), req, resp)
}
