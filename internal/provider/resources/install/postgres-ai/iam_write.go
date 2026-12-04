package installpostgresai

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/p0-security/terraform-provider-p0/internal"
	"github.com/p0-security/terraform-provider-p0/internal/common"
	installresources "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install"
	installpostgres "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install/postgres"
)

// Ensure provider defined types fully satisfy framework interfaces.
var _ resource.Resource = &postgresAiIamWrite{}
var _ resource.ResourceWithConfigure = &postgresAiIamWrite{}
var _ resource.ResourceWithImportState = &postgresAiIamWrite{}

type postgresAiIamWrite struct {
	installer *common.Install
}

type postgresAiIamWriteModel struct {
	Id        types.String `tfsdk:"id" json:"id,omitempty"`
	Hostname  types.String `tfsdk:"hostname" json:"hostname,omitempty"`
	Port      types.String `tfsdk:"port" json:"port,omitempty"`
	DefaultDb types.String `tfsdk:"default_db" json:"defaultDb,omitempty"`
	State     types.String `tfsdk:"state" json:"state,omitempty"`
}

type postgresAiIamWriteJson struct {
	Hostname  *string `json:"hostname,omitempty"`
	Port      *string `json:"port,omitempty"`
	DefaultDb *string `json:"defaultDb,omitempty"`
	State     string  `json:"state"`
}

type postgresAiIamWriteApi struct {
	Item *postgresAiIamWriteJson `json:"item"`
}

func NewPostgresAiIamWrite() resource.Resource {
	return &postgresAiIamWrite{}
}

func (*postgresAiIamWrite) Metadata(_ context.Context, req resource.MetadataRequest, res *resource.MetadataResponse) {
	res.TypeName = req.ProviderTypeName + "_postgres_ai"
}

func (*postgresAiIamWrite) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: `A PostgreSQL (AI) installation for AWS RDS (preview).

Installing PostgreSQL (AI) lets you manage AI agent access to your PostgreSQL database instances and clusters.

**Note:** This Terraform resource currently supports AWS RDS PostgreSQL instances and clusters.

For the full install steps, including the SQL to run in the database before applying this resource, see [Installing an RDS instance](https://docs.p0.dev/integrations/resource-integrations/postgresql/installing-an-rds-database).`,
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: `A unique identifier for this PostgreSQL (AI) installation (can be any string, e.g., "production-db" or "staging-postgres")`,
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"hostname": schema.StringAttribute{
				MarkdownDescription: `The hostname or IP address of the PostgreSQL instance`,
				Computed:            true,
			},
			"port": schema.StringAttribute{
				MarkdownDescription: `The PostgreSQL port number (defaults to 5432)`,
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString(installpostgres.PostgresDefaultPort),
				Validators: []validator.String{
					stringvalidator.RegexMatches(installpostgres.PortRegex, "Must be a valid port number (1-65535)"),
				},
			},
			"default_db": schema.StringAttribute{
				MarkdownDescription: `Optional default database for access requests`,
				Optional:            true,
			},
			"state": schema.StringAttribute{
				MarkdownDescription: common.StateMarkdownDescription,
				Computed:            true,
			},
		},
	}
}

func (r *postgresAiIamWrite) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	data := internal.Configure(&req, resp)
	r.installer = &common.Install{
		Integration:  PostgresAiKey,
		Component:    installresources.IamWrite,
		ProviderData: data,
		GetId:        r.getId,
		GetItemJson:  r.getItemJson,
		FromJson:     r.fromJson,
		ToJson:       r.toJson,
	}
}

func (r *postgresAiIamWrite) getId(data any) *string {
	model, ok := data.(*postgresAiIamWriteModel)
	if !ok {
		return nil
	}

	str := model.Id.ValueString()
	return &str
}

func (r *postgresAiIamWrite) getItemJson(json any) any {
	inner, ok := json.(*postgresAiIamWriteApi)
	if !ok {
		return nil
	}
	return inner.Item
}

func (r *postgresAiIamWrite) fromJson(ctx context.Context, diags *diag.Diagnostics, id string, json any) any {
	data := postgresAiIamWriteModel{}
	jsonv, ok := json.(*postgresAiIamWriteJson)
	if !ok {
		return nil
	}

	data.Id = types.StringValue(id)
	data.State = types.StringValue(jsonv.State)
	data.Hostname = types.StringNull()
	if jsonv.Hostname != nil {
		data.Hostname = types.StringValue(*jsonv.Hostname)
	}

	data.Port = types.StringNull()
	if jsonv.Port != nil {
		data.Port = types.StringValue(*jsonv.Port)
	}

	data.DefaultDb = types.StringNull()
	if jsonv.DefaultDb != nil {
		data.DefaultDb = types.StringValue(*jsonv.DefaultDb)
	}

	return &data
}

func (r *postgresAiIamWrite) toJson(data any) any {
	json := postgresAiIamWriteJson{}

	datav, ok := data.(*postgresAiIamWriteModel)
	if !ok {
		return nil
	}

	if !datav.Hostname.IsNull() && !datav.Hostname.IsUnknown() {
		hostname := datav.Hostname.ValueString()
		json.Hostname = &hostname
	}

	if !datav.Port.IsNull() && !datav.Port.IsUnknown() {
		port := datav.Port.ValueString()
		json.Port = &port
	}

	if !datav.DefaultDb.IsNull() && !datav.DefaultDb.IsUnknown() {
		defaultDb := datav.DefaultDb.ValueString()
		json.DefaultDb = &defaultDb
	}

	return &json
}

func (s *postgresAiIamWrite) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var json postgresAiIamWriteApi
	var data postgresAiIamWriteModel

	s.installer.EnsureConfig(ctx, &resp.Diagnostics, &req.Plan, &resp.State, &data)

	inputJson := s.toJson(&data)

	s.installer.Stage(ctx, &resp.Diagnostics, &req.Plan, &resp.State, &json, &data, inputJson)
	s.installer.UpsertFromStage(ctx, &resp.Diagnostics, &req.Plan, &resp.State, &json, &data)
}

func (s *postgresAiIamWrite) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	s.installer.Read(ctx, &resp.Diagnostics, &resp.State, &postgresAiIamWriteApi{}, &postgresAiIamWriteModel{})
}

func (s *postgresAiIamWrite) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	s.installer.Rollback(ctx, &resp.Diagnostics, &req.State, &postgresAiIamWriteModel{})
}

func (s *postgresAiIamWrite) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	s.installer.UpsertFromStage(ctx, &resp.Diagnostics, &req.Plan, &resp.State, &postgresAiIamWriteApi{}, &postgresAiIamWriteModel{})
}

func (s *postgresAiIamWrite) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
