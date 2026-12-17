package provider

import (
	"fmt"
	"net/http"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
)

const (
	sharePointDirectory     = "00000000-0000-0000-0000-00000000000a"
	sharePointSubscription  = "00000000-0000-0000-0000-00000000000b"
	sharePointStagedAddress = "p0_sharepoint_ai_connector_staged.example"
	sharePointConnectorName = "p0-sharepoint-ai"
)

const (
	sharePointConnectorClient = "00000000-0000-0000-0000-0000000000a1"
	sharePointFinalAddress    = "p0_sharepoint_ai_connector.example"
	sharePointConnectorUri    = "https://p0-sharepoint-ai.example.eastus.azurecontainerapps.io"
)

var sharePointContainerApp = "/subscriptions/" + sharePointSubscription + "/resourceGroups/p0-entra-agent-id-ai/providers/Microsoft.App/containerApps/" + sharePointConnectorName

func sharePointStagedConfig(f *fakeP0) string {
	return providerConfig(f) + fmt.Sprintf(`
resource "p0_sharepoint_ai_connector_staged" "example" {
  directory_id = %q
}
`, sharePointDirectory)
}

// The staged and final SharePoint connector resources, as a customer's Terraform
// installs them.
func sharePointConfig(f *fakeP0, connectorClientId string) string {
	return sharePointStagedConfig(f) + fmt.Sprintf(`
resource "p0_sharepoint_ai_connector" "example" {
  directory_id        = p0_sharepoint_ai_connector_staged.example.directory_id
  connector_client_id = %q
}
`, connectorClientId)
}

// Answers as the app's sharepoint-ai installer does. The item has no service account:
// P0 calls the connector as the creator's. The fake starts with Microsoft Entra Agent
// ID (AI) installed for the directory, and records every SharePoint write.
func newSharePointFake(t *testing.T) (*fakeP0, *[]fakeStep) {
	f := newFakeP0(t)
	steps := &[]fakeStep{}
	f.items[fakeItemKey{"entra-agent-id-ai", "iam-write", sharePointDirectory}] = map[string]any{"state": "installed"}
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
		// The configurer reads the connector's URL.
		if item["state"] == "installed" {
			item["connectorServiceUri"] = sharePointConnectorUri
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

func TestSharePointAiConnector(t *testing.T) {
	f, steps := newSharePointFake(t)
	connectorBody := map[string]any{"connectorClientId": sharePointConnectorClient}
	newClient := "00000000-0000-0000-0000-0000000000a2"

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
				Config: sharePointConfig(f, sharePointConnectorClient),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(sharePointFinalAddress, "state", "installed"),
					resource.TestCheckResourceAttr(sharePointFinalAddress, "connector_client_id", sharePointConnectorClient),
					resource.TestCheckResourceAttr(sharePointFinalAddress, "connector_name", sharePointConnectorName),
					resource.TestCheckResourceAttr(sharePointFinalAddress, "container_app_resource_id", sharePointContainerApp),
					resource.TestCheckResourceAttr(sharePointFinalAddress, "connector_service_uri", sharePointConnectorUri),
					func(*terraform.State) error {
						// After the staged resource's write, every write carries the client ID
						// alone.
						stages := sharePointBodies(*steps, "stage")
						if len(stages) != 2 || !reflect.DeepEqual(stages[1], connectorBody) {
							return fmt.Errorf("unexpected stage bodies: %v", stages)
						}
						for _, state := range []string{"configure", "installed"} {
							if bodies := sharePointBodies(*steps, state); len(bodies) != 1 || !reflect.DeepEqual(bodies[0], connectorBody) {
								return fmt.Errorf("unexpected bodies moving the item to %s: %v", state, bodies)
							}
						}
						return nil
					},
				),
			},
			{
				ResourceName:                         sharePointFinalAddress,
				ImportState:                          true,
				ImportStateId:                        sharePointDirectory,
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "directory_id",
			},
			// A new client ID updates the installed item with the configure step alone.
			{
				PreConfig: func() { *steps = nil },
				Config:    sharePointConfig(f, newClient),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(sharePointFinalAddress, "connector_client_id", newClient),
					resource.TestCheckResourceAttr(sharePointFinalAddress, "state", "installed"),
					func(*terraform.State) error {
						only := *steps
						if len(only) != 1 || only[0].key.integration != "sharepoint-ai" || only[0].nextState != "installed" || !reflect.DeepEqual(only[0].body, map[string]any{"connectorClientId": newClient}) {
							return fmt.Errorf("expected one configure step with the new client ID, got %v", only)
						}
						return nil
					},
				),
			},
		},
	})
}

// Destroying only the final resource returns its item to "stage", so the staged
// resource still owns it.
func TestSharePointAiConnectorRollback(t *testing.T) {
	f, _ := newSharePointFake(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: sharePointConfig(f, sharePointConnectorClient),
			},
			{
				Config: sharePointStagedConfig(f),
				Check: func(*terraform.State) error {
					item := f.item("sharepoint-ai", "connector", sharePointDirectory)
					if item == nil || item["state"] != "stage" || item["connectorName"] != sharePointConnectorName {
						return fmt.Errorf("P0 item was not returned to stage: %v", item)
					}
					return nil
				},
			},
		},
	})
}

// A final resource imported while P0 has the item at "stage" holds that state, so
// the next plan updates it, and that apply verifies and configures the item.
func TestSharePointAiConnectorFinishedFromStage(t *testing.T) {
	f, _ := newSharePointFake(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: sharePointStagedConfig(f)},
			{
				Config:             sharePointConfig(f, sharePointConnectorClient),
				ResourceName:       sharePointFinalAddress,
				ImportState:        true,
				ImportStateId:      sharePointDirectory,
				ImportStatePersist: true,
			},
			{
				Config: sharePointConfig(f, sharePointConnectorClient),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(sharePointFinalAddress, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(sharePointFinalAddress, "state", "installed"),
					resource.TestCheckResourceAttr(sharePointFinalAddress, "connector_service_uri", sharePointConnectorUri),
				),
			},
		},
	})
}

// An item P0 verified but didn't configure, such as one an apply left after its
// configure step failed, already holds the connector's client ID. Importing it plans
// an update that configures it, and the URL configure reads is unknown in that plan.
// Import blocks need Terraform 1.5.
func TestSharePointAiConnectorFinishedFromVerified(t *testing.T) {
	f, _ := newSharePointFake(t)
	imported := sharePointConfig(f, sharePointConnectorClient) + fmt.Sprintf(`
import {
  to = %s
  id = %q
}
`, sharePointFinalAddress, sharePointDirectory)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_5_0),
		},
		Steps: []resource.TestStep{
			{Config: sharePointStagedConfig(f)},
			{
				PreConfig: func() {
					f.update("sharepoint-ai", "connector", sharePointDirectory, func(item map[string]any) {
						item["connectorClientId"] = sharePointConnectorClient
						item["state"] = "configure"
					})
				},
				Config: imported,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(sharePointFinalAddress, plancheck.ResourceActionUpdate),
						plancheck.ExpectUnknownValue(sharePointFinalAddress, tfjsonpath.New("connector_service_uri")),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(sharePointFinalAddress, "state", "installed"),
					resource.TestCheckResourceAttr(sharePointFinalAddress, "connector_service_uri", sharePointConnectorUri),
				),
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

func TestSharePointAiConnectorValidation(t *testing.T) {
	f, _ := newSharePointFake(t)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:   sharePointConfig(f, strings.ToUpper("000000a1-0000-0000-0000-0000000000a1")),
				PlanOnly: true,
				// Terraform wraps the message, so any whitespace matches a space.
				ExpectError: regexp.MustCompile(`connector\s+client\s+ID\s+as\s+a\s+lowercase\s+GUID`),
			},
		},
	})
}

// An import ID goes into the URL path of the read that follows, so the provider
// refuses one that isn't a directory ID before reading.
func TestSharePointAiConnectorImportInvalidId(t *testing.T) {
	f, _ := newSharePointFake(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:        sharePointConfig(f, sharePointConnectorClient),
				ResourceName:  sharePointFinalAddress,
				ImportState:   true,
				ImportStateId: sharePointDirectory + "#x",
				ExpectError:   regexp.MustCompile(`directory\s+\(tenant\)\s+ID\s+as\s+a\s+lowercase\s+GUID`),
			},
		},
	})
}

// What TestAccSharePointAiConnector installs. P0 checks the install against a real
// connector, so these name a directory where Microsoft Entra Agent ID (AI) is
// installed and the SharePoint connector's Terraform, trusting that creator's service
// account, is applied.
var sharePointAccEnv = []string{
	"P0_SHAREPOINT_AI_DIRECTORY_ID",
	"P0_SHAREPOINT_AI_CONNECTOR_CLIENT_ID",
}

// Installs the SharePoint connector into a real P0 organization, then imports it
// back. The organization must be in an environment that offers the component, the
// Microsoft Entra Agent ID (AI) must be installed for the directory, and the connector
// must already be deployed and trust the creator's service account.
func TestAccSharePointAiConnector(t *testing.T) {
	missing := []string{}
	for _, name := range append([]string{"TF_ACC", "P0_ORG", "P0_API_TOKEN"}, sharePointAccEnv...) {
		if os.Getenv(name) == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		t.Skipf("Set %s to run the Microsoft SharePoint (AI) connector acceptance test", strings.Join(missing, ", "))
	}

	host := os.Getenv("P0_HOST")
	if host == "" {
		host = "https://api.p0.app"
	}
	config := fmt.Sprintf(`
provider "p0" {
  org  = %q
  host = %q
}

resource "p0_sharepoint_ai_connector_staged" "example" {
  directory_id = %q
}

resource "p0_sharepoint_ai_connector" "example" {
  directory_id        = p0_sharepoint_ai_connector_staged.example.directory_id
  connector_client_id = %q
}
`, os.Getenv("P0_ORG"), host,
		os.Getenv("P0_SHAREPOINT_AI_DIRECTORY_ID"),
		os.Getenv("P0_SHAREPOINT_AI_CONNECTOR_CLIENT_ID"))

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(sharePointFinalAddress, "state", "installed"),
					resource.TestMatchResourceAttr(sharePointFinalAddress, "connector_service_uri", regexp.MustCompile(`^https://`)),
				),
			},
			{
				ResourceName:                         sharePointFinalAddress,
				ImportState:                          true,
				ImportStateId:                        os.Getenv("P0_SHAREPOINT_AI_DIRECTORY_ID"),
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "directory_id",
			},
		},
	})
}
