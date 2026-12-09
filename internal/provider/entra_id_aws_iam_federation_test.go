package provider

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// copy of the attribute-source test in internal/provider/pingfederate_aws_iam_federation_test.go,
// renamed for Entra ID (AWS IAM Federation), with the tenant, SAML app and claims app IDs.

const (
	entraIdFederation   = "entra-id-aws-iam-federation"
	entraIdAppId        = "acme-aws"
	entraIdTenantId     = "58bc3f15-980d-4b4d-ae2c-fe8f72dc899b"
	entraIdSamlAppId    = "b3133b12-aa2e-4b7a-9211-fbcf03ebfece"
	entraIdClaimsAppId  = "1d31dd0d-db2d-4265-9544-c37ad40cd6aa"
	entraIdMetadataUrl  = "https://login.microsoftonline.com/" + entraIdTenantId + "/federationmetadata/2007-06/federationmetadata.xml?appid=" + entraIdSamlAppId
	entraIdAppAddress   = "p0_entra_id_aws_iam_federation_app.example"
	entraIdOtherAppGuid = "00000000-0000-0000-0000-000000000000"
)

// Behaves as P0's Entra ID (AWS IAM Federation) installer does: the metadata names the
// app's SAML metadata URL, and P0 refuses to add an app twice.
func newEntraIdFederationFake(t *testing.T) *fakeP0 {
	f := newFakeP0(t)
	f.metadata = func(fakeItemKey, map[string]any) map[string]any {
		return map[string]any{"samlMetadataUrl": entraIdMetadataUrl}
	}
	f.refuse = func(step fakeStep, _ map[fakeItemKey]map[string]any) (int, string) {
		if step.nextState == "stage" && step.previous != nil {
			return http.StatusConflict, "The item is already added."
		}
		return 0, ""
	}
	return f
}

func entraIdFederationConfig(f *fakeP0, claimsAppId string) string {
	return providerConfig(f) + fmt.Sprintf(`
resource "p0_entra_id_aws_iam_federation_app" "example" {
  id            = %q
  tenant_id     = %q
  saml_app_id   = %q
  claims_app_id = %q
}
`, entraIdAppId, entraIdTenantId, entraIdSamlAppId, claimsAppId)
}

// Adds, imports and replaces the app. The framework plans again after each step and
// fails on a difference, so this also checks that what P0 assigns leaves none.
func TestEntraIdAwsIamFederation(t *testing.T) {
	f := newEntraIdFederationFake(t)
	holds := func(claimsAppId string) resource.TestCheckFunc {
		return func(*terraform.State) error {
			item := f.item(entraIdFederation, "app", entraIdAppId)
			if item["tenantId"] != entraIdTenantId || item["samlAppId"] != entraIdSamlAppId || item["claimsAppId"] != claimsAppId {
				return fmt.Errorf("P0 item does not hold the configured app: %v", item)
			}
			return nil
		}
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: func(*terraform.State) error {
			if item := f.item(entraIdFederation, "app", entraIdAppId); item != nil {
				return fmt.Errorf("app is still in P0: %v", item)
			}
			return nil
		},
		Steps: []resource.TestStep{
			{
				Config: entraIdFederationConfig(f, entraIdClaimsAppId),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(entraIdAppAddress, "state", "installed"),
					resource.TestCheckResourceAttr(entraIdAppAddress, "saml_metadata_url", entraIdMetadataUrl),
					holds(entraIdClaimsAppId),
				),
			},
			{
				ResourceName:      entraIdAppAddress,
				ImportState:       true,
				ImportStateId:     entraIdAppId,
				ImportStateVerify: true,
			},
			// P0 refuses to change an added app, so a new claims app replaces it.
			{
				Config: entraIdFederationConfig(f, entraIdOtherAppGuid),
				Check:  holds(entraIdOtherAppGuid),
			},
		},
	})
}
