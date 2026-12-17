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

var _ resource.Resource = &SharePointAiConnector{}
var _ resource.ResourceWithConfigure = &SharePointAiConnector{}
var _ resource.ResourceWithImportState = &SharePointAiConnector{}

type SharePointAiConnector struct {
	installer *common.Install
}

type sharePointAiConnectorModel struct {
	DirectoryId            types.String `tfsdk:"directory_id"`
	ConnectorClientId      types.String `tfsdk:"connector_client_id"`
	ConnectorName          types.String `tfsdk:"connector_name"`
	ContainerAppResourceId types.String `tfsdk:"container_app_resource_id"`
	ConnectorServiceUri    types.String `tfsdk:"connector_service_uri"`
	State                  types.String `tfsdk:"state"`
}

type sharePointAiConnectorJson struct {
	ConnectorClientId      *string `json:"connectorClientId,omitempty"`
	ConnectorName          *string `json:"connectorName,omitempty"`
	ContainerAppResourceId *string `json:"containerAppResourceId,omitempty"`
	ConnectorServiceUri    *string `json:"connectorServiceUri,omitempty"`
	State                  *string `json:"state,omitempty"`
}

type sharePointAiConnectorApi struct {
	Item *sharePointAiConnectorJson `json:"item"`
}

func NewSharePointAiConnector() resource.Resource {
	return &SharePointAiConnector{}
}

func (*SharePointAiConnector) Metadata(_ context.Context, req resource.MetadataRequest, res *resource.MetadataResponse) {
	res.TypeName = req.ProviderTypeName + "_sharepoint_ai_connector"
}

func (*SharePointAiConnector) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: `A Microsoft SharePoint (AI) connector installation for a Microsoft Entra directory.

Installing the Microsoft SharePoint (AI) connector lets P0 grant the agent identities Microsoft Entra Agent ID (AI) makes for agentic grants access to SharePoint sites in this directory.

**Important:** Before creating this resource you must stage the installation with ` + "`p0_sharepoint_ai_connector_staged`" + ` and deploy the connector's Container App and app registration. Creating this resource reads the Container App as that app registration, checks that the connector runs with Microsoft Entra Agent ID (AI)'s blueprint, and checks that P0 can reach the connector. A new federated identity credential can take a few minutes to start working, so the first apply can take several minutes.

` + previewNote,
		Attributes: map[string]schema.Attribute{
			"directory_id": directoryIdAttribute(`The ` + "`directory_id`" + ` of the ` + "`p0_sharepoint_ai_connector_staged`" + ` resource being finalized`),
			"connector_client_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: `The client ID, in lowercase, of the connector's app registration, which P0 calls the connector as. It is the Terraform output ` + "`p0_sharepoint_ai_connector_client_id`" + ` of the Terraform P0 shows.`,
				Validators:          []validator.String{guidValidator("connector client ID")},
			},
			"connector_name": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: `The name of the connector's Container App`,
			},
			"container_app_resource_id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: `The resource ID of the connector's Container App`,
			},
			"connector_service_uri": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: `The connector's URL, read from its Container App`,
			},
			"state": common.StateAttribute,
		},
	}
}

func (r *SharePointAiConnector) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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
func (r *SharePointAiConnector) getId(data any) *string {
	model, ok := data.(*sharePointAiConnectorModel)
	if !ok {
		return nil
	}
	str := model.DirectoryId.ValueString()
	return &str
}

func (r *SharePointAiConnector) getItemJson(json any) any {
	inner, ok := json.(*sharePointAiConnectorApi)
	if !ok {
		return nil
	}
	return inner.Item
}

func (r *SharePointAiConnector) fromJson(_ context.Context, _ *diag.Diagnostics, id string, json any) any {
	jsonv, ok := json.(*sharePointAiConnectorJson)
	if !ok {
		return nil
	}

	return &sharePointAiConnectorModel{
		DirectoryId:            types.StringValue(id),
		ConnectorClientId:      types.StringPointerValue(jsonv.ConnectorClientId),
		ConnectorName:          types.StringPointerValue(jsonv.ConnectorName),
		ContainerAppResourceId: types.StringPointerValue(jsonv.ContainerAppResourceId),
		ConnectorServiceUri:    types.StringPointerValue(jsonv.ConnectorServiceUri),
		State:                  types.StringPointerValue(jsonv.State),
	}
}

// Sends only the connector's client ID: P0 generates every other field.
func (r *SharePointAiConnector) toJson(data any) any {
	datav, ok := data.(*sharePointAiConnectorModel)
	if !ok {
		return nil
	}
	return &sharePointAiConnectorJson{
		ConnectorClientId: datav.ConnectorClientId.ValueStringPointer(),
	}
}

func (r *SharePointAiConnector) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var json sharePointAiConnectorApi
	var data sharePointAiConnectorModel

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

func (r *SharePointAiConnector) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	r.installer.Read(ctx, &resp.Diagnostics, &resp.State, &sharePointAiConnectorApi{}, &sharePointAiConnectorModel{})
}

// P0 checks the connector again on configure, so an update posts to configure alone:
// a refused client ID then leaves the installed item, and this resource's state, as
// they were.
func (r *SharePointAiConnector) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	r.installer.UpsertFromConfigure(ctx, &resp.Diagnostics, &req.Plan, &resp.State, &sharePointAiConnectorApi{}, &sharePointAiConnectorModel{})
}

// Returns the item to the "stage" state rather than deleting it, so that the staged
// resource still owns it.
func (r *SharePointAiConnector) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	r.installer.Rollback(ctx, &resp.Diagnostics, &req.State, &sharePointAiConnectorModel{})
}

func (r *SharePointAiConnector) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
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
