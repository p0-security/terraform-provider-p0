// Copyright (c) 2026 P0 Security, Inc
// SPDX-License-Identifier: MPL-2.0

package installjiratracker

import (
	"context"
	"fmt"
	"net/http"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/p0-security/terraform-provider-p0/internal"
	"github.com/p0-security/terraform-provider-p0/internal/common"
	installresources "github.com/p0-security/terraform-provider-p0/internal/provider/resources/install"
)

var _ resource.Resource = &JiraTrackerSite{}
var _ resource.ResourceWithConfigure = &JiraTrackerSite{}
var _ resource.ResourceWithImportState = &JiraTrackerSite{}
var _ resource.ResourceWithModifyPlan = &JiraTrackerSite{}

const (
	JiraTrackerKey = "jira-tracker"
	typeName       = "p0_jira_tracker_site"
)

// The app's rules (packages/integrations/jira-tracker/shared/src/site.ts and
// backend/src/install/site.ts). The messages are the app's.
var (
	siteHostRegex = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*\.atlassian\.net$`)
	clientIdRegex = regexp.MustCompile(`^[\x21-\x7e]{1,256}$`)
	trimmedRegex  = regexp.MustCompile(`(?s)^\S(?:.*\S)?$`)
)

const (
	invalidSiteHost = "Enter the site's host in lowercase, as <name>.atlassian.net, such as acme.atlassian.net. " +
		"Leave out https:// and anything after the host."
	invalidClientId     = "That doesn't look like an OAuth client ID. Enter the client ID from the service account's OAuth credential in Atlassian Administration, not its secret."
	paddedClientSecret  = "The client secret starts or ends with whitespace. Paste it again without it."
	secretVersionAttr   = "client_secret_wo_version"
	secretWriteOnlyAttr = "client_secret_wo"
)

type JiraTrackerSite struct {
	installer *common.Install
}

type siteModel struct {
	Id                    types.String `tfsdk:"id"`
	ClientId              types.String `tfsdk:"client_id"`
	ClientSecretWo        types.String `tfsdk:"client_secret_wo"`
	ClientSecretWoVersion types.Int64  `tfsdk:"client_secret_wo_version"`
	CloudId               types.String `tfsdk:"cloud_id"`
	State                 types.String `tfsdk:"state"`
}

// The item, as P0 answers it. P0 never answers the client secret.
type siteJson struct {
	ClientId *string `json:"clientId,omitempty"`
	CloudId  *string `json:"cloudId,omitempty"`
	State    *string `json:"state,omitempty"`
}

type siteApi struct {
	Item *siteJson `json:"item"`
}

type clearTextJson struct {
	ClearText string `json:"clearText"`
}

// The body of a configure or verify request.
type siteRequestJson struct {
	ClientId     *string        `json:"clientId,omitempty"`
	ClientSecret *clearTextJson `json:"clientSecret,omitempty"`
}

func NewJiraTrackerSite() resource.Resource {
	return &JiraTrackerSite{}
}

func (*JiraTrackerSite) Metadata(_ context.Context, req resource.MetadataRequest, res *resource.MetadataResponse) {
	res.TypeName = req.ProviderTypeName + "_jira_tracker_site"
}

func (*JiraTrackerSite) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: `A Jira Cloud site that P0 uses as an issue tracker, and that a ` + "`ticket`" + ` approval of a ` + "`p0_access_policy`" + ` searches for a matching issue.

P0 signs in to the site as an Atlassian service account, with the account's OAuth 2.0 client. Creating this resource has P0 check the client against the site, find the site's cloud ID, and store the client secret, encrypted, in P0's secrets store.

The client secret is write-only, so it is never in Terraform's plan or state. Terraform 1.11 or later is required. To rotate the secret, change ` + "`client_secret_wo`" + ` and increase ` + "`client_secret_wo_version`" + `.

A P0 organization has one tracker site. A site that already exists in P0, such as one added in the P0 app, isn't created again: the apply fails, and says to import it with ` + "`terraform import`" + `.

**Note:** This is a preview resource. Set ` + "`enable_preview_resources = true`" + ` in the provider block to use it.`,
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The site's host, such as `acme.atlassian.net`, in lowercase and with no `https://` or path.",
				Validators:          []validator.String{stringvalidator.RegexMatches(siteHostRegex, invalidSiteHost)},
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"client_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The client ID of the service account's OAuth 2.0 credential.",
				Validators:          []validator.String{stringvalidator.RegexMatches(clientIdRegex, invalidClientId)},
			},
			secretWriteOnlyAttr: schema.StringAttribute{
				Required:            true,
				WriteOnly:           true,
				Sensitive:           true,
				MarkdownDescription: "The client secret of the service account's OAuth 2.0 credential. Write-only: P0 stores it, and Terraform does not.",
				Validators:          []validator.String{stringvalidator.RegexMatches(trimmedRegex, paddedClientSecret)},
			},
			secretVersionAttr: schema.Int64Attribute{
				Optional:            true,
				MarkdownDescription: "Increase this to send a changed `client_secret_wo` to P0.",
			},
			"cloud_id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Atlassian's ID for the site, which P0 finds when it checks the site.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"state": common.StateAttribute,
		},
	}
}

func (r *JiraTrackerSite) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	data := internal.Configure(&req, resp)
	r.installer = &common.Install{
		Integration:        JiraTrackerKey,
		Component:          installresources.Site,
		ProviderData:       data,
		GetId:              siteId,
		GetItemJson:        siteItemJson,
		FromJson:           siteFromJson,
		ToJson:             func(data any) any { return siteToJson(data, nil) },
		DescribeCheckError: describeCheckError,
	}
}

func siteId(data any) *string {
	model, ok := data.(*siteModel)
	if !ok {
		return nil
	}
	id := model.Id.ValueString()
	return &id
}

func siteItemJson(json any) any {
	// A nil *siteJson in an any isn't nil, and would reach FromJson.
	inner, ok := json.(*siteApi)
	if !ok || inner.Item == nil {
		return nil
	}
	return inner.Item
}

func siteFromJson(_ context.Context, _ *diag.Diagnostics, id string, json any) any {
	jsonv, ok := json.(*siteJson)
	if !ok {
		return nil
	}
	return &siteModel{
		Id:                    types.StringValue(id),
		ClientId:              types.StringPointerValue(jsonv.ClientId),
		ClientSecretWo:        types.StringNull(),
		ClientSecretWoVersion: types.Int64Null(),
		CloudId:               types.StringPointerValue(jsonv.CloudId),
		State:                 types.StringPointerValue(jsonv.State),
	}
}

func siteToJson(data any, secret *string) any {
	datav, ok := data.(*siteModel)
	if !ok {
		return nil
	}
	json := siteRequestJson{ClientId: datav.ClientId.ValueStringPointer()}
	if secret != nil {
		json.ClientSecret = &clearTextJson{ClearText: *secret}
	}
	return &json
}

func describeCheckError(id string, err error) (string, string) {
	return "Jira site install check failed",
		fmt.Sprintf("P0 rejected the install check for the Jira site %q:\n\n%s", id, err)
}

// An installer that sends the client secret from the config, which is the
// only place a write-only value is.
func (r *JiraTrackerSite) withSecret(ctx context.Context, config *tfsdk.Config, diags *diag.Diagnostics) *common.Install {
	var secret types.String
	diags.Append(config.GetAttribute(ctx, path.Root(secretWriteOnlyAttr), &secret)...)
	if diags.HasError() {
		return nil
	}
	installer := *r.installer
	installer.ToJson = func(data any) any { return siteToJson(data, secret.ValueStringPointer()) }
	return &installer
}

func (r *JiraTrackerSite) refuseExisting(id string, diags *diag.Diagnostics) {
	resp, err := r.installer.ProviderData.Get(fmt.Sprintf("integrations/%s/config/%s/%s", JiraTrackerKey, installresources.Site, id), &struct{}{})
	switch {
	case resp != nil && resp.StatusCode == http.StatusNotFound:
	case err != nil:
		diags.AddError("Error communicating with P0", fmt.Sprintf("Could not check whether the Jira site %q exists, got error:\n%s", id, err))
	default:
		diags.AddError(
			"Jira site already exists in P0",
			fmt.Sprintf("P0 already has the Jira site %q, so Terraform won't create it. "+
				"To manage it here, import it with `terraform import <address> %s`.", id, id),
		)
	}
}

func (r *JiraTrackerSite) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data siteModel
	r.installer.EnsureConfig(ctx, &resp.Diagnostics, &req.Plan, &resp.State, &data)
	if resp.Diagnostics.HasError() {
		return
	}
	r.refuseExisting(data.Id.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	// Staging sends no fields: P0 stores the secret only once a configure checks it.
	r.installer.Stage(ctx, &resp.Diagnostics, &req.Plan, &resp.State, &siteApi{}, &data, &siteRequestJson{})
	if resp.Diagnostics.HasError() {
		return
	}

	installer := r.withSecret(ctx, &req.Config, &resp.Diagnostics)
	if installer == nil {
		return
	}
	installer.UpsertFromStage(ctx, &resp.Diagnostics, &req.Plan, &resp.State, &siteApi{}, &siteModel{})
	keepVersion(ctx, req.Plan.GetAttribute, &resp.State, &resp.Diagnostics)
}

func (r *JiraTrackerSite) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	r.installer.Read(ctx, &resp.Diagnostics, &resp.State, &siteApi{}, &siteModel{})
	if resp.Diagnostics.HasError() || resp.State.Raw.IsNull() {
		return
	}
	keepVersion(ctx, req.State.GetAttribute, &resp.State, &resp.Diagnostics)
}

// Plans an update for a site that P0 hasn't installed, so that the next apply
// finishes the install.
func (r *JiraTrackerSite) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	internal.RequirePreviewResources(r.installer.ProviderData, typeName, &resp.Diagnostics)
	if resp.Diagnostics.HasError() || req.State.Raw.IsNull() {
		return
	}

	var state types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("state"), &state)...)
	if resp.Diagnostics.HasError() || state.ValueString() == common.StateInstalled {
		return
	}
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("state"), types.StringUnknown())...)
}

func (r *JiraTrackerSite) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var state types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("state"), &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	installer := r.withSecret(ctx, &req.Config, &resp.Diagnostics)
	if installer == nil {
		return
	}
	switch state.ValueString() {
	case common.StateConfigure, common.StateInstalled:
		installer.UpsertFromConfigure(ctx, &resp.Diagnostics, &req.Plan, &resp.State, &siteApi{}, &siteModel{})
	default:
		installer.UpsertFromStage(ctx, &resp.Diagnostics, &req.Plan, &resp.State, &siteApi{}, &siteModel{})
	}
	keepVersion(ctx, req.Plan.GetAttribute, &resp.State, &resp.Diagnostics)
}

func (r *JiraTrackerSite) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	r.installer.Delete(ctx, &resp.Diagnostics, &req.State, &siteModel{})
}

func (r *JiraTrackerSite) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	internal.RequirePreviewResources(r.installer.ProviderData, typeName, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if !siteHostRegex.MatchString(req.ID) {
		resp.Diagnostics.AddAttributeError(path.Root("id"), "Invalid Jira site host", fmt.Sprintf("%s Got: %q", invalidSiteHost, req.ID))
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// P0 doesn't store the secret's version, so state keeps the one from `from`.
func keepVersion(ctx context.Context, from func(context.Context, path.Path, any) diag.Diagnostics, state *tfsdk.State, diags *diag.Diagnostics) {
	if diags.HasError() {
		return
	}
	var version types.Int64
	diags.Append(from(ctx, path.Root(secretVersionAttr), &version)...)
	if diags.HasError() {
		return
	}
	diags.Append(state.SetAttribute(ctx, path.Root(secretVersionAttr), version)...)
}
