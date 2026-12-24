// Copyright (c) 2026 P0 Security, Inc
// SPDX-License-Identifier: MPL-2.0

package installaigateway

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
)

const httpProxyComponent = "http-proxy"

var _ resource.Resource = &HttpProxy{}
var _ resource.ResourceWithImportState = &HttpProxy{}
var _ resource.ResourceWithConfigure = &HttpProxy{}

func NewHttpProxy() resource.Resource {
	return &HttpProxy{}
}

type HttpProxy struct {
	installer *common.Install
}

type httpProxyModel struct {
	Id         string                   `tfsdk:"id"`
	Gateway    types.String             `tfsdk:"gateway"`
	Definition *httpProxyDefinitionJson `tfsdk:"definition"`
}

type httpProxyDefinitionJson struct {
	Type string `tfsdk:"type" json:"type"`
}

type httpProxyJson struct {
	Gateway    string                  `json:"gateway"`
	Definition httpProxyDefinitionJson `json:"definition"`
	State      string                  `json:"state"`
}

type httpProxyApi struct {
	Item httpProxyJson `json:"item"`
}

// P0 accepts `gateway` only when the item is added, so later steps leave it out.
type httpProxyStageJson struct {
	Gateway string `json:"gateway"`
}

type httpProxyConfigureJson struct {
	Definition httpProxyDefinitionJson `json:"definition"`
	State      string                  `json:"state"`
}

func (r *HttpProxy) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_ai_gateway_http_proxy"
}

func (r *HttpProxy) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: `Lets agents call an HTTP service, such as git, through an AI gateway with local tools.
The gateway serves the proxy at ` + "`/http/<id>`" + `, and keeps the service's credential.

P0 also adds one MCP server to the gateway, ` + "`http-<gateway>`" + `, where agents request access to all its
proxies. P0 removes it with the gateway's last proxy. Do not manage it with ` + "`p0_ai_gateway_server`" + `.

**Note:** This resource is currently in preview.`,
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "A unique identifier for this proxy. It is a segment of the proxy's URL path.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"gateway": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The `id` of the `p0_ai_gateway` that hosts this proxy",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"definition": schema.SingleNestedAttribute{
				Required:            true,
				MarkdownDescription: "The HTTP service that agents reach through this proxy",
				Attributes: map[string]schema.Attribute{
					"type": schema.StringAttribute{
						Required: true,
						MarkdownDescription: `The service:
    - 'github': clone, fetch and push GitHub repositories with git. Requires an installed GitHub (AI)
      organization`,
						Validators: []validator.String{
							stringvalidator.OneOf("github"),
						},
					},
				},
			},
		},
	}
}

func (r *HttpProxy) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	providerData := internal.Configure(&req, resp)
	r.installer = &common.Install{
		Integration:  IntegrationKey,
		Component:    httpProxyComponent,
		ProviderData: providerData,
		GetId:        r.getId,
		GetItemJson:  r.getItemJson,
		FromJson:     r.fromJson,
		ToJson:       r.toJson,
	}
}

func (r *HttpProxy) getId(data any) *string {
	model, ok := data.(*httpProxyModel)
	if !ok {
		return nil
	}
	return &model.Id
}

func (r *HttpProxy) getItemJson(json any) any {
	api, ok := json.(*httpProxyApi)
	if !ok {
		return nil
	}
	return &api.Item
}

func (r *HttpProxy) fromJson(ctx context.Context, diags *diag.Diagnostics, id string, jsonData any) any {
	json, ok := jsonData.(*httpProxyJson)
	if !ok {
		return nil
	}
	definition := json.Definition
	return &httpProxyModel{
		Id:         id,
		Gateway:    types.StringValue(json.Gateway),
		Definition: &definition,
	}
}

func (r *HttpProxy) toJson(data any) any {
	model, ok := data.(*httpProxyModel)
	if !ok || model.Definition == nil {
		return nil
	}
	return &httpProxyConfigureJson{
		Definition: *model.Definition,
		State:      common.Config,
	}
}

func (r *HttpProxy) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	r.installer.EnsureConfig(ctx, &resp.Diagnostics, &req.Plan, &resp.State, &httpProxyModel{})

	var inputData httpProxyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &inputData)...)
	if resp.Diagnostics.HasError() {
		return
	}

	r.installer.Stage(ctx, &resp.Diagnostics, &req.Plan, &resp.State, &httpProxyApi{}, &httpProxyModel{}, &httpProxyStageJson{Gateway: inputData.Gateway.ValueString()})
	if resp.Diagnostics.HasError() {
		return
	}
	r.installer.UpsertFromStage(ctx, &resp.Diagnostics, &req.Plan, &resp.State, &httpProxyApi{}, &httpProxyModel{})
}

func (r *HttpProxy) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	r.installer.Read(ctx, &resp.Diagnostics, &resp.State, &httpProxyApi{}, &httpProxyModel{})
}

func (r *HttpProxy) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	r.installer.EnsureConfig(ctx, &resp.Diagnostics, &req.Plan, &resp.State, &httpProxyModel{})
	r.installer.UpsertFromStage(ctx, &resp.Diagnostics, &req.Plan, &resp.State, &httpProxyApi{}, &httpProxyModel{})
}

func (r *HttpProxy) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	r.installer.Delete(ctx, &resp.Diagnostics, &req.State, &httpProxyModel{})
}

func (r *HttpProxy) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
