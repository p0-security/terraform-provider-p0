package provider

import (
	"fmt"
	"net/http"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const (
	agentIdDirectory        = "00000000-0000-0000-0000-00000000000a"
	agentIdSubscription     = "00000000-0000-0000-0000-00000000000b"
	agentIdStagedAddress    = "p0_entra_agent_id_ai_staged.example"
	agentIdServiceAccount   = "p0-sa@p0-prod.iam.gserviceaccount.com"
	agentIdServiceAccountId = "123456789012345678901"
)

// The fields P0 accepts only when it creates the item (`step: "new"` in the app's
// packages/integrations/entra-agent-id-ai/shared/src/components.ts).
var agentIdNewStepFields = []string{"subscriptionId", "region"}

func entraAgentIdAiStagedConfig(f *fakeP0) string {
	return providerConfig(f) + fmt.Sprintf(`
resource "p0_entra_agent_id_ai_staged" "example" {
  directory_id    = %q
  subscription_id = %q
  region          = "eastus"
}
`, agentIdDirectory, agentIdSubscription)
}

// Answers as the app's entra-agent-id-ai installer does. The fake also refuses a
// change to a staged-only field after staging, as P0 does, and records every write.
func newEntraAgentIdAiFake(t *testing.T) (*fakeP0, *[]fakeStep) {
	f := newFakeP0(t)
	steps := &[]fakeStep{}
	f.normalize = func(key fakeItemKey, item map[string]any) {
		if key.integration != "entra-agent-id-ai" || key.component != "iam-write" {
			return
		}
		// The assembler picks the service account and derives the connector's resource IDs.
		if item["state"] == "stage" {
			subscription, _ := item["subscriptionId"].(string)
			group := "/subscriptions/" + subscription + "/resourceGroups/p0-entra-agent-id-ai/providers/Microsoft.App"
			item["serviceAccountEmail"] = agentIdServiceAccount
			item["serviceAccountId"] = agentIdServiceAccountId
			item["connectorName"] = "p0-entra-agent-id-ai"
			item["containerAppResourceId"] = group + "/containerApps/p0-entra-agent-id-ai"
			item["environmentId"] = group + "/managedEnvironments/p0-entra-agent-id-ai"
		}
	}
	f.refuse = func(step fakeStep, _ map[fakeItemKey]map[string]any) (int, string) {
		*steps = append(*steps, step)
		if step.nextState == "stage" {
			return 0, ""
		}
		for _, field := range agentIdNewStepFields {
			if value, ok := step.body[field]; ok && value != step.previous[field] {
				return http.StatusBadRequest, fmt.Sprintf("'%s' can only be altered on initial installation. Create a new installation to change this field.", field)
			}
		}
		return 0, ""
	}
	return f, steps
}

// The bodies of the recorded writes that moved an item to nextState.
func agentIdBodies(steps []fakeStep, nextState string) []map[string]any {
	bodies := []map[string]any{}
	for _, step := range steps {
		if step.nextState == nextState {
			bodies = append(bodies, step.body)
		}
	}
	return bodies
}

func TestEntraAgentIdAiStaged(t *testing.T) {
	f, steps := newEntraAgentIdAiFake(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: func(*terraform.State) error {
			if item := f.item("entra-agent-id-ai", "iam-write", agentIdDirectory); item != nil {
				return fmt.Errorf("the item was not removed from P0: %v", item)
			}
			return nil
		},
		Steps: []resource.TestStep{
			// The framework re-plans after the step and fails on a non-empty plan, so this
			// also checks that the fields P0 generates leave no diff.
			{
				Config: entraAgentIdAiStagedConfig(f),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(agentIdStagedAddress, "state", "stage"),
					resource.TestCheckResourceAttr(agentIdStagedAddress, "service_account_email", agentIdServiceAccount),
					resource.TestCheckResourceAttr(agentIdStagedAddress, "service_account_id", agentIdServiceAccountId),
					resource.TestCheckResourceAttr(agentIdStagedAddress, "connector_name", "p0-entra-agent-id-ai"),
					func(*terraform.State) error {
						// The staged resource sends its inputs alone: P0 sets every other field.
						stages := agentIdBodies(*steps, "stage")
						want := map[string]any{"subscriptionId": agentIdSubscription, "region": "eastus"}
						if len(stages) != 1 || !reflect.DeepEqual(stages[0], want) {
							return fmt.Errorf("unexpected stage bodies: %v", stages)
						}
						return nil
					},
				),
			},
			{
				ResourceName:                         agentIdStagedAddress,
				ImportState:                          true,
				ImportStateId:                        agentIdDirectory,
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "directory_id",
			},
		},
	})
}

// P0 refuses to change the staged inputs after staging, and P0 keys the install by the
// directory, so a new value replaces the staged install.
func TestEntraAgentIdAiStagedForceNew(t *testing.T) {
	newSubscription := "00000000-0000-0000-0000-0000000000bb"
	newDirectory := "00000000-0000-0000-0000-0000000000aa"
	for _, tc := range []struct {
		name, old, new, directory, field, value string
	}{
		{"region", `region          = "eastus"`, `region          = "westus"`, agentIdDirectory, "region", "westus"},
		{"subscription", fmt.Sprintf("subscription_id = %q", agentIdSubscription), fmt.Sprintf("subscription_id = %q", newSubscription), agentIdDirectory, "subscriptionId", newSubscription},
		{"directory", fmt.Sprintf("directory_id    = %q", agentIdDirectory), fmt.Sprintf("directory_id    = %q", newDirectory), newDirectory, "subscriptionId", agentIdSubscription},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, _ := newEntraAgentIdAiFake(t)
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Steps: []resource.TestStep{
					{Config: entraAgentIdAiStagedConfig(f)},
					{
						Config: strings.Replace(entraAgentIdAiStagedConfig(f), tc.old, tc.new, 1),
						ConfigPlanChecks: resource.ConfigPlanChecks{
							PreApply: []plancheck.PlanCheck{
								plancheck.ExpectResourceAction(agentIdStagedAddress, plancheck.ResourceActionReplace),
							},
						},
						Check: func(*terraform.State) error {
							item := f.item("entra-agent-id-ai", "iam-write", tc.directory)
							if item == nil || item[tc.field] != tc.value || item["state"] != "stage" {
								return fmt.Errorf("P0 item was not staged again with the new %s: %v", tc.name, item)
							}
							if tc.directory != agentIdDirectory {
								if old := f.item("entra-agent-id-ai", "iam-write", agentIdDirectory); old != nil {
									return fmt.Errorf("the old directory's item was not removed from P0: %v", old)
								}
							}
							return nil
						},
					},
				},
			})
		})
	}
}

// P0 offers the component only in development environments, and answers every write
// elsewhere with a bare 404.
func TestEntraAgentIdAiNotOffered(t *testing.T) {
	f, _ := newEntraAgentIdAiFake(t)
	f.refuse = func(fakeStep, map[fakeItemKey]map[string]any) (int, string) {
		return http.StatusNotFound, "Not found"
	}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      entraAgentIdAiStagedConfig(f),
				ExpectError: regexp.MustCompile(`isn't available to this P0 organization`),
			},
		},
	})
}

// An import ID goes into the URL path of the read that follows, so the provider
// refuses one that isn't a directory ID before reading.
func TestEntraAgentIdAiStagedImportInvalidId(t *testing.T) {
	f, _ := newEntraAgentIdAiFake(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:        entraAgentIdAiStagedConfig(f),
				ResourceName:  agentIdStagedAddress,
				ImportState:   true,
				ImportStateId: agentIdDirectory + "#x",
				ExpectError:   regexp.MustCompile(`directory\s+\(tenant\)\s+ID\s+as\s+a\s+lowercase\s+GUID`),
			},
		},
	})
}

func TestEntraAgentIdAiStagedValidation(t *testing.T) {
	for _, tc := range []struct {
		name, directory, subscription, region, error string
	}{
		{"uppercase directory", strings.ToUpper("0000000a-0000-0000-0000-00000000000a"), agentIdSubscription, "eastus", "directory \\(tenant\\) ID as a lowercase GUID"},
		{"subscription not a guid", agentIdDirectory, "my-subscription", "eastus", "subscription ID as a lowercase GUID"},
		{"region with a hyphen", agentIdDirectory, agentIdSubscription, "east-us", "Azure region name"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, _ := newEntraAgentIdAiFake(t)
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Steps: []resource.TestStep{
					{
						Config: providerConfig(f) + fmt.Sprintf(`
resource "p0_entra_agent_id_ai_staged" "example" {
  directory_id    = %q
  subscription_id = %q
  region          = %q
}
`, tc.directory, tc.subscription, tc.region),
						PlanOnly: true,
						// Terraform wraps the message, so any whitespace matches a space.
						ExpectError: regexp.MustCompile(strings.ReplaceAll(tc.error, " ", `\s+`)),
					},
				},
			})
		})
	}
}
