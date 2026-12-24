package installsharepointai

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

var _ resource.Resource = &SharePointAiConnectorStaged{}
var _ resource.ResourceWithConfigure = &SharePointAiConnectorStaged{}
var _ resource.ResourceWithImportState = &SharePointAiConnectorStaged{}

type SharePointAiConnectorStaged struct {
	installer *common.Install
}

type sharePointAiConnectorStagedModel struct {
	DirectoryId            types.String `tfsdk:"directory_id"`
	ConnectorName          types.String `tfsdk:"connector_name"`
	ContainerAppResourceId types.String `tfsdk:"container_app_resource_id"`
	State                  types.String `tfsdk:"state"`
}

type sharePointAiConnectorStagedJson struct {
	ConnectorName          *string `json:"connectorName,omitempty"`
	ContainerAppResourceId *string `json:"containerAppResourceId,omitempty"`
	State                  *string `json:"state,omitempty"`
}

type sharePointAiConnectorStagedApi struct {
	Item *sharePointAiConnectorStagedJson `json:"item"`
}

func NewSharePointAiConnectorStaged() resource.Resource {
	return &SharePointAiConnectorStaged{}
}

func (*SharePointAiConnectorStaged) Metadata(_ context.Context, req resource.MetadataRequest, res *resource.MetadataResponse) {
	res.TypeName = req.ProviderTypeName + "_sharepoint_ai_connector_staged"
}

func (*SharePointAiConnectorStaged) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: `A staged Microsoft SharePoint (AI) connector installation for a Microsoft Entra directory. Staging names the Container App to deploy the connector as. The connector has no P0 service account of its own: P0 calls it as Microsoft Entra Agent ID (AI)'s service account for the same directory, which the connector's app registration must trust.

Use the read-only ` + "`service_account_id`" + ` attribute of ` + "`p0_entra_agent_id_ai_staged`" + ` as the subject of that app registration's federated identity credential, and deploy the connector's Container App with the name and resource ID this resource returns, in Microsoft Entra Agent ID (AI)'s Container Apps environment. The same Terraform gives the connector's managed identity the Microsoft Graph app roles ` + "`Sites.FullControl.All`" + ` and ` + "`Application.Read.All`" + `, and consents the blueprint of ` + "`p0_entra_agent_id_ai`" + ` to Microsoft Graph's delegated ` + "`Sites.Selected`" + ` scope, which the agent identities inherit. Once the connector is deployed, create a ` + "`p0_sharepoint_ai_connector`" + ` resource with the same ` + "`directory_id`" + ` to complete the installation.

**Prerequisite:** Microsoft Entra Agent ID (AI) (` + "`p0_entra_agent_id_ai`" + `) must be installed for the same directory. P0 refuses to stage the connector otherwise.

` + previewNote,
		Attributes: map[string]schema.Attribute{
			"directory_id": directoryIdAttribute(`The Microsoft Entra directory (tenant) ID, in lowercase, whose SharePoint sites P0 grants access to. Microsoft Entra Agent ID (AI) must be installed for it.`),
			"connector_name": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: `The name to give the connector's Container App and its managed identity`,
			},
			"container_app_resource_id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: `The resource ID P0 reads the connector's Container App at: in Microsoft Entra Agent ID (AI)'s subscription and resource group, named ` + "`connector_name`",
			},
			"state": common.StateAttribute,
		},
	}
}

func (r *SharePointAiConnectorStaged) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	data := internal.Configure(&req, resp)
	r.installer = &common.Install{
		Integration:           SharePointAiKey,
		Component:             installresources.Connector,
		ProviderData:          data,
		GetId:                 r.getId,
		GetItemJson:           r.getItemJson,
		FromJson:              r.fromJson,
		ToJson:                r.toJson,
		DescribeWriteNotFound: describeNotOffered,
	}
}

// The item is keyed by the directory.
func (r *SharePointAiConnectorStaged) getId(data any) *string {
	model, ok := data.(*sharePointAiConnectorStagedModel)
	if !ok {
		return nil
	}
	str := model.DirectoryId.ValueString()
	return &str
}

func (r *SharePointAiConnectorStaged) getItemJson(json any) any {
	inner, ok := json.(*sharePointAiConnectorStagedApi)
	if !ok {
		return nil
	}
	return inner.Item
}

func (r *SharePointAiConnectorStaged) fromJson(_ context.Context, _ *diag.Diagnostics, id string, json any) any {
	jsonv, ok := json.(*sharePointAiConnectorStagedJson)
	if !ok {
		return nil
	}

	return &sharePointAiConnectorStagedModel{
		DirectoryId:            types.StringValue(id),
		ConnectorName:          types.StringPointerValue(jsonv.ConnectorName),
		ContainerAppResourceId: types.StringPointerValue(jsonv.ContainerAppResourceId),
		State:                  types.StringPointerValue(jsonv.State),
	}
}

func (r *SharePointAiConnectorStaged) toJson(data any) any {
	if _, ok := data.(*sharePointAiConnectorStagedModel); !ok {
		return nil
	}
	// The directory is the item ID, and P0 assigns every other field, so the body is
	// empty.
	return &sharePointAiConnectorStagedJson{}
}

func (r *SharePointAiConnectorStaged) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var json sharePointAiConnectorStagedApi
	var data sharePointAiConnectorStagedModel

	r.installer.EnsureConfig(ctx, &resp.Diagnostics, &req.Plan, &resp.State, &data)
	if resp.Diagnostics.HasError() {
		return
	}

	r.installer.Stage(ctx, &resp.Diagnostics, &req.Plan, &resp.State, &json, &data, r.toJson(&data))
}

func (r *SharePointAiConnectorStaged) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	r.installer.Read(ctx, &resp.Diagnostics, &resp.State, &sharePointAiConnectorStagedApi{}, &sharePointAiConnectorStagedModel{})
}

// Every attribute that can be set requires replacement, so Terraform never
// updates a staged connector in place. Staging it again would also return an
// installed connector to the "stage" state.
func (r *SharePointAiConnectorStaged) Update(context.Context, resource.UpdateRequest, *resource.UpdateResponse) {
}

func (r *SharePointAiConnectorStaged) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	r.installer.Delete(ctx, &resp.Diagnostics, &req.State, &sharePointAiConnectorStagedModel{})
}

func (r *SharePointAiConnectorStaged) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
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
