package installpostgres

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	AwsRdsHosting        = "aws-rds"
	AwsRdsVaultedHosting = "aws-rds-vaulted"
	// The only manager secret P0 accepts: one at a path P0 names.
	P0ManagerSecret = "p0"
)

type managerSecretJson struct {
	Type string `json:"type"`
}

// The staged hosting of a postgres or postgres-ai iam-write item.
type HostingJson struct {
	Type          string             `json:"type"`
	InstanceArn   string             `json:"instanceArn"`
	ConnectorArn  *string            `json:"connectorArn"`
	VpcId         string             `json:"vpcId"`
	ManagerSecret *managerSecretJson `json:"managerSecret,omitempty"`
}

type HostingModel struct {
	Type          string       `tfsdk:"type"`
	InstanceArn   string       `tfsdk:"instance_arn"`
	ConnectorArn  types.String `tfsdk:"connector_arn"`
	VpcId         string       `tfsdk:"vpc_id"`
	ManagerSecret types.String `tfsdk:"manager_secret"`
}

func HostingAttribute() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Required:            true,
		MarkdownDescription: `How this instance (or cluster) is hosted`,
		Attributes: map[string]schema.Attribute{
			"type": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The hosting environment: `" + AwsRdsHosting + "`, or `" + AwsRdsVaultedHosting + "` (preview) for a connector that signs in with a login stored in AWS Secrets Manager",
				Validators: []validator.String{
					stringvalidator.OneOf(AwsRdsHosting, AwsRdsVaultedHosting),
				},
				// P0 refuses to change the hosting type after staging.
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"connector_arn": schema.StringAttribute{
				MarkdownDescription: `The AWS Lambda connector ARN`,
				Computed:            true,
			},
			"instance_arn": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: `The AWS RDS instance or cluster ARN`,
				Validators: []validator.String{
					stringvalidator.RegexMatches(AwsRdsArnRegex, "Must be a valid AWS RDS instance ARN"),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"vpc_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The AWS VPC ID where the RDS instance is located. With `" + AwsRdsHosting + "` hosting, it must reference an existing aws-rds integration.",
				Validators: []validator.String{
					stringvalidator.RegexMatches(AwsVpcIdRegex, "Must be a valid AWS VPC ID"),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"manager_secret": schema.StringAttribute{
				MarkdownDescription: "Only for `" + AwsRdsVaultedHosting + "` hosting. The AWS Secrets Manager secret that holds the login P0's connector manages access with. The only option, and the default, is `" + P0ManagerSecret + "`: a secret at `p0/install/postgres/<vpc_id>/<id>/p0manager`, in the instance's AWS account and region.",
				Optional:            true,
				Computed:            true,
				Validators: []validator.String{
					stringvalidator.OneOf(P0ManagerSecret),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					stringplanmodifier.RequiresReplace(),
				},
			},
		},
	}
}

// Refuses a manager secret on hosting that has none. A value that Terraform
// only knows at apply time is checked when it validates again before applying.
func ValidateHosting(ctx context.Context, config tfsdk.Config, diags *diag.Diagnostics) {
	var hostingType, managerSecret types.String
	diags.Append(config.GetAttribute(ctx, path.Root("hosting").AtName("type"), &hostingType)...)
	diags.Append(config.GetAttribute(ctx, path.Root("hosting").AtName("manager_secret"), &managerSecret)...)
	if diags.HasError() || hostingType.IsUnknown() || managerSecret.IsNull() {
		return
	}
	if hostingType.ValueString() != AwsRdsVaultedHosting {
		diags.AddAttributeError(
			path.Root("hosting").AtName("manager_secret"),
			"Invalid manager_secret",
			"Set hosting.manager_secret only with hosting.type \""+AwsRdsVaultedHosting+"\".",
		)
	}
}

func HostingFromJson(json *HostingJson) *HostingModel {
	if json == nil {
		return nil
	}
	model := &HostingModel{
		Type:          json.Type,
		ConnectorArn:  types.StringPointerValue(json.ConnectorArn),
		InstanceArn:   json.InstanceArn,
		VpcId:         json.VpcId,
		ManagerSecret: types.StringNull(),
	}
	if json.ManagerSecret != nil {
		model.ManagerSecret = types.StringValue(json.ManagerSecret.Type)
	}
	return model
}

// Vaulted hosting always names its manager secret, so an unset manager_secret
// sends P0's default. Other hosting sends none.
func HostingToJson(model *HostingModel) *HostingJson {
	json := &HostingJson{
		Type:         model.Type,
		ConnectorArn: model.ConnectorArn.ValueStringPointer(),
		InstanceArn:  model.InstanceArn,
		VpcId:        model.VpcId,
	}
	if model.Type == AwsRdsVaultedHosting {
		secret := P0ManagerSecret
		if !model.ManagerSecret.IsNull() && !model.ManagerSecret.IsUnknown() {
			secret = model.ManagerSecret.ValueString()
		}
		json.ManagerSecret = &managerSecretJson{Type: secret}
	}
	return json
}
