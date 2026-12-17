package installentraagentidai

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/p0-security/terraform-provider-p0/internal"
	"github.com/p0-security/terraform-provider-p0/internal/common"
	installresources "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install"
)

var _ resource.Resource = &EntraAgentIdAiIamWrite{}
var _ resource.ResourceWithConfigure = &EntraAgentIdAiIamWrite{}
var _ resource.ResourceWithImportState = &EntraAgentIdAiIamWrite{}
var _ resource.ResourceWithModifyPlan = &EntraAgentIdAiIamWrite{}

type EntraAgentIdAiIamWrite struct {
	installer *common.Install
}

type entraAgentIdAiIamWriteModel struct {
	DirectoryId               types.String `tfsdk:"directory_id"`
	ConnectorClientId         types.String `tfsdk:"connector_client_id"`
	BlueprintAppId            types.String `tfsdk:"blueprint_app_id"`
	BlueprintObjectId         types.String `tfsdk:"blueprint_object_id"`
	BlueprintPrincipalId      types.String `tfsdk:"blueprint_principal_id"`
	SignInClientId            types.String `tfsdk:"sign_in_client_id"`
	ServiceAccountEmail       types.String `tfsdk:"service_account_email"`
	ServiceAccountId          types.String `tfsdk:"service_account_id"`
	ConnectorName             types.String `tfsdk:"connector_name"`
	ContainerAppResourceId    types.String `tfsdk:"container_app_resource_id"`
	EnvironmentId             types.String `tfsdk:"environment_id"`
	ConnectorServiceUri       types.String `tfsdk:"connector_service_uri"`
	ConnectorIdentityClientId types.String `tfsdk:"connector_identity_client_id"`
	State                     types.String `tfsdk:"state"`
}

type entraAgentIdAiIamWriteJson struct {
	ConnectorClientId         *string `json:"connectorClientId,omitempty"`
	BlueprintAppId            *string `json:"blueprintAppId,omitempty"`
	BlueprintObjectId         *string `json:"blueprintObjectId,omitempty"`
	BlueprintPrincipalId      *string `json:"blueprintPrincipalId,omitempty"`
	SignInClientId            *string `json:"signInClientId,omitempty"`
	ServiceAccountEmail       *string `json:"serviceAccountEmail,omitempty"`
	ServiceAccountId          *string `json:"serviceAccountId,omitempty"`
	ConnectorName             *string `json:"connectorName,omitempty"`
	ContainerAppResourceId    *string `json:"containerAppResourceId,omitempty"`
	EnvironmentId             *string `json:"environmentId,omitempty"`
	ConnectorServiceUri       *string `json:"connectorServiceUri,omitempty"`
	ConnectorIdentityClientId *string `json:"connectorIdentityClientId,omitempty"`
	State                     *string `json:"state,omitempty"`
}

type entraAgentIdAiIamWriteApi struct {
	Item *entraAgentIdAiIamWriteJson `json:"item"`
}

func NewEntraAgentIdAiIamWrite() resource.Resource {
	return &EntraAgentIdAiIamWrite{}
}

func (*EntraAgentIdAiIamWrite) Metadata(_ context.Context, req resource.MetadataRequest, res *resource.MetadataResponse) {
	res.TypeName = req.ProviderTypeName + "_entra_agent_id_ai"
}

// A Terraform output of the install's Terraform, which the customer enters to complete
// the install.
func terraformOutputAttribute(description string, label string) schema.StringAttribute {
	return schema.StringAttribute{
		Required:            true,
		MarkdownDescription: description,
		Validators:          []validator.String{guidValidator(label)},
	}
}

func (*EntraAgentIdAiIamWrite) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: `A Microsoft Entra Agent ID (AI) installation for a Microsoft Entra directory.

Installing Microsoft Entra Agent ID (AI) lets P0 create an agent identity from the directory's agent identity blueprint for each agentic grant, sponsored by the person who requested it, so that Microsoft product integrations in the directory can grant that agent identity access.

**Important:** Before creating this resource you must stage the installation with ` + "`p0_entra_agent_id_ai_staged`" + ` and deploy the connector's Container App and app registration, the agent identity blueprint and the sign-in client. Creating this resource reads the Container App as that app registration, checks that the connector runs as the blueprint, and checks that P0 can reach the connector. A new federated identity credential can take a few minutes to start working, so the first apply can take several minutes.

` + previewNote,
		Attributes: map[string]schema.Attribute{
			"directory_id": directoryIdAttribute(`The ` + "`directory_id`" + ` of the ` + "`p0_entra_agent_id_ai_staged`" + ` resource being finalized`),
			"connector_client_id": terraformOutputAttribute(
				`The client ID, in lowercase, of the connector's app registration, which P0 calls the connector as. It is the Terraform output `+"`p0_entra_agent_id_ai_connector_client_id`"+` of the Terraform P0 shows.`,
				"connector client ID",
			),
			"blueprint_app_id": terraformOutputAttribute(
				`The app ID, in lowercase, of the agent identity blueprint each grant's agent identity comes from. It is the Terraform output `+"`p0_entra_agent_id_ai_blueprint_app_id`"+` of the Terraform P0 shows.`,
				"blueprint app ID",
			),
			"blueprint_object_id": terraformOutputAttribute(
				`The object ID, in lowercase, of the agent identity blueprint. It is the Terraform output `+"`p0_entra_agent_id_ai_blueprint_object_id`"+` of the Terraform P0 shows.`,
				"blueprint object ID",
			),
			"blueprint_principal_id": terraformOutputAttribute(
				`The object ID, in lowercase, of the blueprint's service principal, which Microsoft product integrations grant their consent to. It is the Terraform output `+"`p0_entra_agent_id_ai_blueprint_principal_id`"+` of the Terraform P0 shows.`,
				"blueprint principal ID",
			),
			"sign_in_client_id": terraformOutputAttribute(
				`The client ID, in lowercase, of the app registration requesters sign in to P0's gateway with. It is the Terraform output `+"`p0_entra_agent_id_ai_sign_in_client_id`"+` of the Terraform P0 shows.`,
				"sign-in client ID",
			),
			"service_account_email": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: `The email of the P0 service account that calls the connector`,
			},
			"service_account_id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: `The numeric ID of the P0 service account that calls the connector. The connector of every Microsoft product integration in the directory trusts this account.`,
			},
			"connector_name": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: `The name of the connector's resource group, Container Apps environment and Container App. The connectors of Microsoft product integrations in this directory are deployed in this resource group.`,
			},
			"container_app_resource_id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: `The resource ID of the connector's Container App`,
			},
			"environment_id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: `The resource ID of the Container Apps environment that the connectors of Microsoft product integrations in this directory are deployed in`,
			},
			"connector_service_uri": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: `The connector's URL, read from its Container App`,
			},
			"connector_identity_client_id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: `The client ID of the connector's managed identity, read from its Container App. That identity owns the blueprint.`,
			},
			"state": common.StateAttribute,
		},
	}
}

func (r *EntraAgentIdAiIamWrite) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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
func (r *EntraAgentIdAiIamWrite) getId(data any) *string {
	model, ok := data.(*entraAgentIdAiIamWriteModel)
	if !ok {
		return nil
	}
	str := model.DirectoryId.ValueString()
	return &str
}

func (r *EntraAgentIdAiIamWrite) getItemJson(json any) any {
	inner, ok := json.(*entraAgentIdAiIamWriteApi)
	if !ok {
		return nil
	}
	return inner.Item
}

func (r *EntraAgentIdAiIamWrite) fromJson(_ context.Context, _ *diag.Diagnostics, id string, json any) any {
	jsonv, ok := json.(*entraAgentIdAiIamWriteJson)
	if !ok {
		return nil
	}

	return &entraAgentIdAiIamWriteModel{
		DirectoryId:               types.StringValue(id),
		ConnectorClientId:         types.StringPointerValue(jsonv.ConnectorClientId),
		BlueprintAppId:            types.StringPointerValue(jsonv.BlueprintAppId),
		BlueprintObjectId:         types.StringPointerValue(jsonv.BlueprintObjectId),
		BlueprintPrincipalId:      types.StringPointerValue(jsonv.BlueprintPrincipalId),
		SignInClientId:            types.StringPointerValue(jsonv.SignInClientId),
		ServiceAccountEmail:       types.StringPointerValue(jsonv.ServiceAccountEmail),
		ServiceAccountId:          types.StringPointerValue(jsonv.ServiceAccountId),
		ConnectorName:             types.StringPointerValue(jsonv.ConnectorName),
		ContainerAppResourceId:    types.StringPointerValue(jsonv.ContainerAppResourceId),
		EnvironmentId:             types.StringPointerValue(jsonv.EnvironmentId),
		ConnectorServiceUri:       types.StringPointerValue(jsonv.ConnectorServiceUri),
		ConnectorIdentityClientId: types.StringPointerValue(jsonv.ConnectorIdentityClientId),
		State:                     types.StringPointerValue(jsonv.State),
	}
}

// Sends only the Terraform outputs. P0 keeps the staged inputs it already holds, and
// its verify and configure steps refuse a change to them, so they are never resent.
// It sets every other field itself, and refuses a request that names another value
// for one.
func (r *EntraAgentIdAiIamWrite) toJson(data any) any {
	datav, ok := data.(*entraAgentIdAiIamWriteModel)
	if !ok {
		return nil
	}
	return &entraAgentIdAiIamWriteJson{
		ConnectorClientId:    datav.ConnectorClientId.ValueStringPointer(),
		BlueprintAppId:       datav.BlueprintAppId.ValueStringPointer(),
		BlueprintObjectId:    datav.BlueprintObjectId.ValueStringPointer(),
		BlueprintPrincipalId: datav.BlueprintPrincipalId.ValueStringPointer(),
		SignInClientId:       datav.SignInClientId.ValueStringPointer(),
	}
}

func (r *EntraAgentIdAiIamWrite) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var json entraAgentIdAiIamWriteApi
	var data entraAgentIdAiIamWriteModel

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

func (r *EntraAgentIdAiIamWrite) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	r.installer.Read(ctx, &resp.Diagnostics, &resp.State, &entraAgentIdAiIamWriteApi{}, &entraAgentIdAiIamWriteModel{})
}

// Plans an update for an item that P0 hasn't installed, even when the configuration
// hasn't changed, so that the next apply finishes the install. That covers an item
// imported before P0 finished installing it, one a failed update left unfinished, and
// one staged again when the staged resource was replaced. An installed item keeps the
// framework's plan, which shows no difference while the configuration matches it. As
// in Auth0's planUnfinishedInstall.
func (*EntraAgentIdAiIamWrite) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	// Nothing is installed yet on create, and nothing is left to finish on destroy.
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}

	var state types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("state"), &state)...)
	if resp.Diagnostics.HasError() || state.ValueString() == common.StateInstalled {
		return
	}

	// As in any update the framework plans, what only P0 sets is unknown until apply:
	// the state, and what configure reads from the connector. Staging can't change the
	// rest here: P0 keeps the staged fields, and a new staging drops the outputs, which
	// the configuration then plans to send. Update takes them from P0's response.
	for _, attribute := range []string{"state", "connector_service_uri", "connector_identity_client_id"} {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root(attribute), types.StringUnknown())...)
	}
}

// Applies the plan from the step that P0 has the item at, so it also finishes an
// install that ModifyPlan plans an update for. An item that P0 has verified, at
// configure or installed, gets the configure step alone, which checks the connector
// again. P0 saves nothing when the step fails, so a failed update leaves the item,
// and the resource's state, as they were. Any other item, such as a staged one, is
// verified first, as Create does.
func (r *EntraAgentIdAiIamWrite) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var state types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("state"), &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	switch state.ValueString() {
	case common.StateConfigure, common.StateInstalled:
		r.installer.UpsertFromConfigure(ctx, &resp.Diagnostics, &req.Plan, &resp.State, &entraAgentIdAiIamWriteApi{}, &entraAgentIdAiIamWriteModel{})
	default:
		r.installer.UpsertFromStage(ctx, &resp.Diagnostics, &req.Plan, &resp.State, &entraAgentIdAiIamWriteApi{}, &entraAgentIdAiIamWriteModel{})
	}
}

// Returns the item to the "stage" state rather than deleting it, so that the staged
// resource still owns it.
func (r *EntraAgentIdAiIamWrite) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	r.installer.Rollback(ctx, &resp.Diagnostics, &req.State, &entraAgentIdAiIamWriteModel{})
}

func (r *EntraAgentIdAiIamWrite) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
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
