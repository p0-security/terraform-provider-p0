package provider

import (
	"fmt"
	"net/http"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const (
	sharePointDirectory     = "00000000-0000-0000-0000-00000000000a"
	sharePointSubscription  = "00000000-0000-0000-0000-00000000000b"
	sharePointStagedAddress = "p0_sharepoint_ai_connector_staged.example"
	sharePointConnectorName = "p0-sharepoint-ai"
)

var sharePointContainerApp = "/subscriptions/" + sharePointSubscription + "/resourceGroups/p0-entra-agent-id-ai/providers/Microsoft.App/containerApps/" + sharePointConnectorName

func sharePointStagedConfig(f *fakeP0) string {
	return providerConfig(f) + fmt.Sprintf(`
resource "p0_sharepoint_ai_connector_staged" "example" {
  directory_id = %q
}
`, sharePointDirectory)
}

// Answers as the app's sharepoint-ai installer does. The item has no service account:
// P0 calls the connector as the creator's. The fake starts with Microsoft Entra Agent
// ID (AI) installed for the directory, and records every SharePoint write.
func newSharePointFake(t *testing.T) (*fakeP0, *[]fakeStep) {
	f := newFakeP0(t)
	steps := &[]fakeStep{}
	f.items[fakeItemKey{"entra-agent-id-ai", "iam-write", sharePointDirectory}] = map[string]any{
		"state":          "installed",
		"subscriptionId": sharePointSubscription,
	}
	f.normalize = func(key fakeItemKey, item map[string]any) {
		if key.integration != "sharepoint-ai" || key.component != "connector" {
			return
		}
		// The assembler derives the connector's Container App in the creator's resource
		// group.
		if item["state"] == "stage" {
			item["connectorName"] = sharePointConnectorName
			item["containerAppResourceId"] = sharePointContainerApp
		}
	}
	f.refuse = func(step fakeStep, items map[fakeItemKey]map[string]any) (int, string) {
		// The assembler refuses a directory without an installed creator.
		if step.key.integration == "sharepoint-ai" && step.nextState == "stage" {
			entraAgentIdAi := items[fakeItemKey{"entra-agent-id-ai", "iam-write", step.key.id}]
			if entraAgentIdAi == nil || entraAgentIdAi["state"] != "installed" {
				return http.StatusUnprocessableEntity, fmt.Sprintf("P0 is not installed for 'Microsoft Entra Agent ID (AI)' use 'iam-write' on '%s'. Please ask your P0 admin to install this integration component before continuing.", step.key.id)
			}
		}
		if step.key.integration == "sharepoint-ai" {
			*steps = append(*steps, step)
		}
		return 0, ""
	}
	return f, steps
}

// The bodies of the recorded SharePoint writes that moved an item to nextState.
func sharePointBodies(steps []fakeStep, nextState string) []map[string]any {
	bodies := []map[string]any{}
	for _, step := range steps {
		if step.key.integration == "sharepoint-ai" && step.nextState == nextState {
			bodies = append(bodies, step.body)
		}
	}
	return bodies
}

func TestSharePointAiConnectorStaged(t *testing.T) {
	f, steps := newSharePointFake(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: func(*terraform.State) error {
			if item := f.item("sharepoint-ai", "connector", sharePointDirectory); item != nil {
				return fmt.Errorf("the item was not removed from P0: %v", item)
			}
			return nil
		},
		Steps: []resource.TestStep{
			// The framework re-plans after the step and fails on a non-empty plan, so this
			// also checks that the fields P0 generates leave no diff.
			{
				Config: sharePointStagedConfig(f),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(sharePointStagedAddress, "state", "stage"),
					resource.TestCheckResourceAttr(sharePointStagedAddress, "connector_name", sharePointConnectorName),
					resource.TestCheckResourceAttr(sharePointStagedAddress, "container_app_resource_id", sharePointContainerApp),
					func(*terraform.State) error {
						// The staged resource sends nothing: P0 derives every field.
						stages := sharePointBodies(*steps, "stage")
						if len(stages) != 1 || !reflect.DeepEqual(stages[0], map[string]any{}) {
							return fmt.Errorf("unexpected stage bodies: %v", stages)
						}
						return nil
					},
				),
			},
			{
				ResourceName:                         sharePointStagedAddress,
				ImportState:                          true,
				ImportStateId:                        sharePointDirectory,
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "directory_id",
			},
		},
	})
}

// P0 refuses to stage the connector for a directory without an installed Microsoft
// Entra Agent ID (AI), and the provider shows P0's message.
func TestSharePointAiConnectorWithoutCreator(t *testing.T) {
	f, _ := newSharePointFake(t)
	f.update("entra-agent-id-ai", "iam-write", sharePointDirectory, func(item map[string]any) { item["state"] = "stage" })

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providerConfig(f) + fmt.Sprintf(`
resource "p0_sharepoint_ai_connector_staged" "example" {
  directory_id = %q
}
`, sharePointDirectory),
				// Terraform wraps the message, so any whitespace matches a space.
				ExpectError: regexp.MustCompile(`P0\s+is\s+not\s+installed\s+for\s+'Microsoft\s+Entra\s+Agent\s+ID\s+\(AI\)'`),
			},
		},
	})
}

// P0 offers the component only in development environments, and answers every write
// elsewhere with a bare 404.
func TestSharePointAiConnectorNotOffered(t *testing.T) {
	f, _ := newSharePointFake(t)
	f.refuse = func(fakeStep, map[fakeItemKey]map[string]any) (int, string) {
		return http.StatusNotFound, "Not found"
	}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providerConfig(f) + fmt.Sprintf(`
resource "p0_sharepoint_ai_connector_staged" "example" {
  directory_id = %q
}
`, sharePointDirectory),
				ExpectError: regexp.MustCompile(`Microsoft SharePoint \(AI\) isn't available to this P0 organization`),
			},
		},
	})
}

// An import ID goes into the URL path of the read that follows, so the provider
// refuses one that isn't a directory ID before reading.
func TestSharePointAiConnectorStagedImportInvalidId(t *testing.T) {
	f, _ := newSharePointFake(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:        sharePointStagedConfig(f),
				ResourceName:  sharePointStagedAddress,
				ImportState:   true,
				ImportStateId: sharePointDirectory + "#x",
				ExpectError:   regexp.MustCompile(`directory\s+\(tenant\)\s+ID\s+as\s+a\s+lowercase\s+GUID`),
			},
		},
	})
}

func TestSharePointAiConnectorStagedValidation(t *testing.T) {
	for _, tc := range []struct {
		name, directory string
	}{
		{"uppercase directory", strings.ToUpper("0000000a-0000-0000-0000-00000000000a")},
		{"directory not a guid", "contoso.onmicrosoft.com"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, _ := newSharePointFake(t)
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Steps: []resource.TestStep{
					{
						Config: providerConfig(f) + fmt.Sprintf(`
resource "p0_sharepoint_ai_connector_staged" "example" {
  directory_id = %q
}
`, tc.directory),
						PlanOnly: true,
						// Terraform wraps the message, so any whitespace matches a space.
						ExpectError: regexp.MustCompile(`directory\s+\(tenant\)\s+ID\s+as\s+a\s+lowercase\s+GUID`),
					},
				},
			})
		})
	}
}
