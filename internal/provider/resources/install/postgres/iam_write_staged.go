package installpostgres

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/p0-security/terraform-provider-p0/internal"
	"github.com/p0-security/terraform-provider-p0/internal/common"
	installresources "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install"
)

var _ resource.Resource = &PostgresIamWriteStaged{}
var _ resource.ResourceWithImportState = &PostgresIamWriteStaged{}
var _ resource.ResourceWithConfigure = &PostgresIamWriteStaged{}
var _ resource.ResourceWithValidateConfig = &PostgresIamWriteStaged{}

func NewPostgresIamWriteStaged() resource.Resource {
	return &PostgresIamWriteStaged{}
}

type PostgresIamWriteStaged struct {
	installer *common.Install
}

type postgresIamWriteStagedJson struct {
	State   *string      `json:"state"`
	Hosting *HostingJson `json:"hosting"`
}

type postgresIamWriteStagedApi struct {
	Item *postgresIamWriteStagedJson `json:"item"`
}

type postgresIamWriteStagedModel struct {
	Id      types.String  `tfsdk:"id"`
	Hosting *HostingModel `tfsdk:"hosting"`
	State   types.String  `tfsdk:"state"`
}

func (r *PostgresIamWriteStaged) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_postgres_staged"
}

func (r *PostgresIamWriteStaged) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: `A staged PostgreSQL installation. Staged resources generate the infrastructure configuration needed to deploy P0's PostgreSQL connector.

**Important:** If using RDS hosting, you must first install the p0_aws_rds resource for the instance's VPC.

With ` + "`aws-rds-vaulted`" + ` hosting (preview), P0's connector signs in to the database with a login stored in AWS Secrets Manager, rather than with IAM authentication. The connector is named ` + "`p0-pg-vaulted-<vpc_id>`" + `.

After staging, deploy the P0 connector infrastructure using the Terraform configuration shown in the P0 app (modules p0-security/p0-connector/aws and p0-security/p0-db/aws). The computed hosting.connector_arn attribute identifies the connector Lambda that will be deployed.

For the full install steps, see [Installing an RDS instance](https://docs.p0.dev/integrations/resource-integrations/postgresql/installing-an-rds-database).`,
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: `A unique identifier for this PostgreSQL installation (can be any string, e.g., "production-db" or "staging-postgres")`,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"hosting": HostingAttribute(),
			"state": schema.StringAttribute{
				MarkdownDescription: common.StateMarkdownDescription,
				Computed:            true,
			},
		},
	}
}

func (*PostgresIamWriteStaged) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	ValidateHosting(ctx, req.Config, &resp.Diagnostics)
}

func (r *PostgresIamWriteStaged) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	providerData := internal.Configure(&req, resp)
	r.installer = &common.Install{
		Integration:  PostgresKey,
		Component:    installresources.IamWrite,
		ProviderData: providerData,
		GetId:        r.getId,
		GetItemJson:  r.getItemJson,
		FromJson:     r.fromJson,
		ToJson:       r.toJson,
	}
}

func (r *PostgresIamWriteStaged) getId(data any) *string {
	model, ok := data.(*postgresIamWriteStagedModel)
	if !ok {
		return nil
	}
	str := model.Id.ValueString()
	return &str
}

func (r *PostgresIamWriteStaged) getItemJson(json any) any {
	inner, ok := json.(*postgresIamWriteStagedApi)
	if !ok {
		return nil
	}
	return inner.Item
}

func (r *PostgresIamWriteStaged) fromJson(ctx context.Context, diags *diag.Diagnostics, id string, json any) any {
	data := postgresIamWriteStagedModel{}

	jsonv, ok := json.(*postgresIamWriteStagedJson)
	if !ok {
		return nil
	}

	data.Id = types.StringValue(id)

	if jsonv.State != nil {
		data.State = types.StringValue(*jsonv.State)
	}

	data.Hosting = HostingFromJson(jsonv.Hosting)

	return &data
}

func (r *PostgresIamWriteStaged) toJson(data any) any {
	json := postgresIamWriteStagedJson{}

	datav, ok := data.(*postgresIamWriteStagedModel)
	if !ok {
		return nil
	}

	json.Hosting = HostingToJson(datav.Hosting)

	return &json
}

func (r *PostgresIamWriteStaged) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var json postgresIamWriteStagedApi
	var data postgresIamWriteStagedModel

	var inputData postgresIamWriteStagedModel
	req.Plan.Get(ctx, &inputData)
	inputJson := r.toJson(&inputData)

	r.installer.EnsureConfig(ctx, &resp.Diagnostics, &req.Plan, &resp.State, &data)
	r.installer.Stage(ctx, &resp.Diagnostics, &req.Plan, &resp.State, &json, &data, inputJson)
}

func (r *PostgresIamWriteStaged) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var json postgresIamWriteStagedApi
	var data postgresIamWriteStagedModel
	r.installer.Read(ctx, &resp.Diagnostics, &resp.State, &json, &data)
}

func (r *PostgresIamWriteStaged) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var json postgresIamWriteStagedApi
	var data postgresIamWriteStagedModel

	var inputData postgresIamWriteStagedModel
	req.Plan.Get(ctx, &inputData)
	inputJson := r.toJson(&inputData)

	r.installer.EnsureConfig(ctx, &resp.Diagnostics, &req.Plan, &resp.State, &data)
	r.installer.Stage(ctx, &resp.Diagnostics, &req.Plan, &resp.State, &json, &data, inputJson)
}

func (r *PostgresIamWriteStaged) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data postgresIamWriteStagedModel
	r.installer.Delete(ctx, &resp.Diagnostics, &req.State, &data)
}

func (r *PostgresIamWriteStaged) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
