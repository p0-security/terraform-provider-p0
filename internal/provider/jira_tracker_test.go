package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
)

const (
	jiraTrackerSite    = "acme.atlassian.net"
	jiraTrackerCloudId = "0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0"
)

// Write-only attributes need Terraform 1.11.
var jiraTrackerVersionChecks = []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_11_0)}

// Behaves as P0's jira-tracker site installer does: configure finds the cloud ID,
// and P0 stores the client secret encrypted, so it never answers it. bodies gets
// each step's request body, by step.
func newJiraTrackerFake(t *testing.T) (*fakeP0, map[string][]map[string]any) {
	f := newFakeP0(t)
	bodies := map[string][]map[string]any{}
	f.refuse = func(step fakeStep, _ map[fakeItemKey]map[string]any) (int, string) {
		bodies[step.nextState] = append(bodies[step.nextState], step.body)
		return 0, ""
	}
	f.normalize = func(key fakeItemKey, item map[string]any) {
		delete(item, "clientSecret")
		if item["state"] == "installed" {
			item["cloudId"] = jiraTrackerCloudId
		}
	}
	return f, bodies
}

func jiraTrackerConfig(f *fakeP0, preview bool, secret string, version int) string {
	return fmt.Sprintf(`
provider "p0" {
  org                      = %q
  host                     = %q
  api_token                = "test-token"
  enable_preview_resources = %t
}

resource "p0_jira_tracker_site" "example" {
  id                       = %q
  client_id                = "client-1"
  client_secret_wo         = %q
  client_secret_wo_version = %d
}
`, fakeOrg, f.server.URL, preview, jiraTrackerSite, secret, version)
}

func secretSent(body map[string]any) any {
	secret, _ := body["clientSecret"].(map[string]any)
	return secret["clearText"]
}

func TestJiraTrackerSite(t *testing.T) {
	f, bodies := newJiraTrackerFake(t)
	const address = "p0_jira_tracker_site.example"

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		TerraformVersionChecks:   jiraTrackerVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: jiraTrackerConfig(f, true, "secret-1", 1),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(address, "state", "installed"),
					resource.TestCheckResourceAttr(address, "cloud_id", jiraTrackerCloudId),
					resource.TestCheckResourceAttr(address, "client_id", "client-1"),
					resource.TestCheckResourceAttr(address, "client_secret_wo_version", "1"),
					resource.TestCheckNoResourceAttr(address, "client_secret_wo"),
					func(*terraform.State) error {
						if _, ok := bodies["stage"][0]["clientSecret"]; ok {
							return fmt.Errorf("staging sent the client secret: %v", bodies["stage"][0])
						}
						for _, step := range []string{"configure", "installed"} {
							if got := secretSent(bodies[step][0]); got != "secret-1" {
								return fmt.Errorf("the %s step sent client secret %v; want secret-1", step, got)
							}
						}
						return nil
					},
				),
			},
			{
				Config: jiraTrackerConfig(f, true, "secret-2", 2),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate)},
				},
				Check: func(*terraform.State) error {
					sent := bodies["installed"]
					if got := secretSent(sent[len(sent)-1]); got != "secret-2" {
						return fmt.Errorf("rotating sent client secret %v; want secret-2", got)
					}
					return nil
				},
			},
			{
				ResourceName:                         address,
				ImportState:                          true,
				ImportStateId:                        jiraTrackerSite,
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "id",
				ImportStateVerifyIgnore:              []string{"client_secret_wo_version"},
			},
		},
	})
}

func TestJiraTrackerSiteNeedsPreview(t *testing.T) {
	f, _ := newJiraTrackerFake(t)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		TerraformVersionChecks:   jiraTrackerVersionChecks,
		Steps: []resource.TestStep{{
			Config:      jiraTrackerConfig(f, false, "secret-1", 1),
			ExpectError: regexp.MustCompile(`enable_preview_resources`),
		}},
	})
}

func TestJiraTrackerSiteRefusesExisting(t *testing.T) {
	f, _ := newJiraTrackerFake(t)
	f.integrations["jira-tracker"] = true
	f.items[fakeItemKey{"jira-tracker", "site", jiraTrackerSite}] = map[string]any{"state": "installed"}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		TerraformVersionChecks:   jiraTrackerVersionChecks,
		Steps: []resource.TestStep{{
			Config:      jiraTrackerConfig(f, true, "secret-1", 1),
			ExpectError: regexp.MustCompile(`terraform import`),
		}},
	})
}
