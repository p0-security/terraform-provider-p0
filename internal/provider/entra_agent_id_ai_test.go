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
	agentIdDirectory        = "00000000-0000-0000-0000-00000000000a"
	agentIdSubscription     = "00000000-0000-0000-0000-00000000000b"
	agentIdStagedAddress    = "p0_entra_agent_id_ai_staged.example"
	agentIdServiceAccount   = "p0-sa@p0-prod.iam.gserviceaccount.com"
	agentIdServiceAccountId = "123456789012345678901"
)

const (
	agentIdConnectorClient         = "00000000-0000-0000-0000-00000000000c"
	agentIdConnectorIdentityClient = "00000000-0000-0000-0000-00000000000d"
	agentIdBlueprintApp            = "00000000-0000-0000-0000-000000000001"
	agentIdBlueprintObject         = "00000000-0000-0000-0000-000000000002"
	agentIdBlueprintPrincipal      = "00000000-0000-0000-0000-000000000003"
	agentIdSignInClient            = "00000000-0000-0000-0000-000000000004"
	agentIdFinalAddress            = "p0_entra_agent_id_ai.example"
	agentIdConnectorUri            = "https://p0-entra-agent-id-ai.example.eastus.azurecontainerapps.io"
)

var agentIdContainerApp = "/subscriptions/" + agentIdSubscription + "/resourceGroups/p0-entra-agent-id-ai/providers/Microsoft.App/containerApps/p0-entra-agent-id-ai"
var agentIdEnvironment = "/subscriptions/" + agentIdSubscription + "/resourceGroups/p0-entra-agent-id-ai/providers/Microsoft.App/managedEnvironments/p0-entra-agent-id-ai"

// The Terraform outputs the customer enters to complete the install.
type agentIdOutputs struct {
	connectorClient, blueprintApp, blueprintObject, blueprintPrincipal, signInClient string
}

var agentIdInstalledOutputs = agentIdOutputs{
	connectorClient:    agentIdConnectorClient,
	blueprintApp:       agentIdBlueprintApp,
	blueprintObject:    agentIdBlueprintObject,
	blueprintPrincipal: agentIdBlueprintPrincipal,
	signInClient:       agentIdSignInClient,
}

// The body the final resource sends for outputs.
func (o agentIdOutputs) body() map[string]any {
	return map[string]any{
		"connectorClientId":    o.connectorClient,
		"blueprintAppId":       o.blueprintApp,
		"blueprintObjectId":    o.blueprintObject,
		"blueprintPrincipalId": o.blueprintPrincipal,
		"signInClientId":       o.signInClient,
	}
}

func entraAgentIdAiStagedConfig(f *fakeP0) string {
	return providerConfig(f) + fmt.Sprintf(`
resource "p0_entra_agent_id_ai_staged" "example" {
  directory_id    = %q
  subscription_id = %q
  region          = "eastus"
}
`, agentIdDirectory, agentIdSubscription)
}

// The staged and final resources, as a customer's Terraform installs them.
func entraAgentIdAiConfig(f *fakeP0, outputs agentIdOutputs) string {
	return entraAgentIdAiStagedConfig(f) + fmt.Sprintf(`
resource "p0_entra_agent_id_ai" "example" {
  directory_id           = p0_entra_agent_id_ai_staged.example.directory_id
  connector_client_id    = %q
  blueprint_app_id       = %q
  blueprint_object_id    = %q
  blueprint_principal_id = %q
  sign_in_client_id      = %q
}
`, outputs.connectorClient, outputs.blueprintApp, outputs.blueprintObject, outputs.blueprintPrincipal, outputs.signInClient)
}

// Answers as the app's entra-agent-id-ai installer does, and records every write.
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
		// The configurer reads the connector's URL and identity from its Container App.
		if item["state"] == "installed" {
			item["connectorServiceUri"] = agentIdConnectorUri
			item["connectorIdentityClientId"] = agentIdConnectorIdentityClient
		}
	}
	f.refuse = func(step fakeStep, _ map[fakeItemKey]map[string]any) (int, string) {
		*steps = append(*steps, step)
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

func TestEntraAgentIdAi(t *testing.T) {
	f, steps := newEntraAgentIdAiFake(t)
	outputsBody := agentIdInstalledOutputs.body()
	newOutputs := agentIdInstalledOutputs
	newOutputs.blueprintApp = "00000000-0000-0000-0000-0000000000ee"
	newOutputs.signInClient = "00000000-0000-0000-0000-0000000000ff"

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
				Config: entraAgentIdAiConfig(f, agentIdInstalledOutputs),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(agentIdFinalAddress, "state", "installed"),
					resource.TestCheckResourceAttr(agentIdFinalAddress, "connector_client_id", agentIdConnectorClient),
					resource.TestCheckResourceAttr(agentIdFinalAddress, "blueprint_app_id", agentIdBlueprintApp),
					resource.TestCheckResourceAttr(agentIdFinalAddress, "blueprint_object_id", agentIdBlueprintObject),
					resource.TestCheckResourceAttr(agentIdFinalAddress, "blueprint_principal_id", agentIdBlueprintPrincipal),
					resource.TestCheckResourceAttr(agentIdFinalAddress, "sign_in_client_id", agentIdSignInClient),
					resource.TestCheckResourceAttr(agentIdFinalAddress, "service_account_email", agentIdServiceAccount),
					resource.TestCheckResourceAttr(agentIdFinalAddress, "service_account_id", agentIdServiceAccountId),
					resource.TestCheckResourceAttr(agentIdFinalAddress, "connector_name", "p0-entra-agent-id-ai"),
					resource.TestCheckResourceAttr(agentIdFinalAddress, "container_app_resource_id", agentIdContainerApp),
					resource.TestCheckResourceAttr(agentIdFinalAddress, "environment_id", agentIdEnvironment),
					resource.TestCheckResourceAttr(agentIdFinalAddress, "connector_service_uri", agentIdConnectorUri),
					resource.TestCheckResourceAttr(agentIdFinalAddress, "connector_identity_client_id", agentIdConnectorIdentityClient),
					func(*terraform.State) error {
						item := f.item("entra-agent-id-ai", "iam-write", agentIdDirectory)
						if item["subscriptionId"] != agentIdSubscription || item["region"] != "eastus" {
							return fmt.Errorf("P0 item does not hold the staged inputs: %v", item)
						}
						// After the staged resource's write, every write carries the Terraform
						// outputs alone.
						stages := agentIdBodies(*steps, "stage")
						if len(stages) != 2 || !reflect.DeepEqual(stages[1], outputsBody) {
							return fmt.Errorf("unexpected stage bodies: %v", stages)
						}
						for _, state := range []string{"configure", "installed"} {
							if bodies := agentIdBodies(*steps, state); len(bodies) != 1 || !reflect.DeepEqual(bodies[0], outputsBody) {
								return fmt.Errorf("unexpected bodies moving the item to %s: %v", state, bodies)
							}
						}
						return nil
					},
				),
			},
			{
				ResourceName:                         agentIdFinalAddress,
				ImportState:                          true,
				ImportStateId:                        agentIdDirectory,
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "directory_id",
			},
			// New outputs update the installed item with the configure step alone.
			{
				PreConfig: func() { *steps = nil },
				Config:    entraAgentIdAiConfig(f, newOutputs),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(agentIdFinalAddress, "blueprint_app_id", newOutputs.blueprintApp),
					resource.TestCheckResourceAttr(agentIdFinalAddress, "sign_in_client_id", newOutputs.signInClient),
					resource.TestCheckResourceAttr(agentIdFinalAddress, "state", "installed"),
					func(*terraform.State) error {
						only := *steps
						if len(only) != 1 || only[0].nextState != "installed" || !reflect.DeepEqual(only[0].body, newOutputs.body()) {
							return fmt.Errorf("expected one configure step with the new outputs, got %v", only)
						}
						return nil
					},
				),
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

// Replacing the staged resource stages its item again, while the final resource
// still holds "installed". The next plan updates the final resource, and that
// apply verifies and configures the item again.
func TestEntraAgentIdAiFinishedAfterStagedReplaced(t *testing.T) {
	f, _ := newEntraAgentIdAiFake(t)
	moved := strings.Replace(entraAgentIdAiConfig(f, agentIdInstalledOutputs), `region          = "eastus"`, `region          = "westus"`, 1)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: entraAgentIdAiConfig(f, agentIdInstalledOutputs)},
			{
				Config:             moved,
				ExpectNonEmptyPlan: true,
			},
			{
				Config: moved,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(agentIdFinalAddress, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(agentIdFinalAddress, "state", "installed"),
					func(*terraform.State) error {
						item := f.item("entra-agent-id-ai", "iam-write", agentIdDirectory)
						if item == nil || item["state"] != "installed" || item["region"] != "westus" {
							return fmt.Errorf("P0 item was not installed again in the new region: %v", item)
						}
						return nil
					},
				),
			},
		},
	})
}

// An item P0 verified but didn't configure, such as one an apply left after its
// configure step failed, already holds the outputs. Importing it plans an update
// that configures it, and the fields configure sets are unknown in that plan.
// Import blocks need Terraform 1.5.
func TestEntraAgentIdAiFinishedFromVerified(t *testing.T) {
	f, steps := newEntraAgentIdAiFake(t)
	imported := entraAgentIdAiConfig(f, agentIdInstalledOutputs) + fmt.Sprintf(`
import {
  to = %s
  id = %q
}
`, agentIdFinalAddress, agentIdDirectory)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_5_0),
		},
		Steps: []resource.TestStep{
			{Config: entraAgentIdAiStagedConfig(f)},
			{
				PreConfig: func() {
					f.update("entra-agent-id-ai", "iam-write", agentIdDirectory, func(item map[string]any) {
						for field, value := range agentIdInstalledOutputs.body() {
							item[field] = value
						}
						item["state"] = "configure"
					})
					*steps = nil
				},
				Config: imported,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(agentIdFinalAddress, plancheck.ResourceActionUpdate),
						plancheck.ExpectUnknownValue(agentIdFinalAddress, tfjsonpath.New("connector_service_uri")),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(agentIdFinalAddress, "state", "installed"),
					resource.TestCheckResourceAttr(agentIdFinalAddress, "connector_service_uri", agentIdConnectorUri),
					resource.TestCheckResourceAttr(agentIdFinalAddress, "connector_identity_client_id", agentIdConnectorIdentityClient),
					func(*terraform.State) error {
						if only := *steps; len(only) != 1 || only[0].nextState != "installed" {
							return fmt.Errorf("expected the configure step alone, got %v", only)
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
func TestEntraAgentIdAiRollback(t *testing.T) {
	f, _ := newEntraAgentIdAiFake(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: entraAgentIdAiConfig(f, agentIdInstalledOutputs),
			},
			{
				Config: entraAgentIdAiStagedConfig(f),
				Check: func(*terraform.State) error {
					item := f.item("entra-agent-id-ai", "iam-write", agentIdDirectory)
					if item == nil || item["state"] != "stage" || item["subscriptionId"] != agentIdSubscription {
						return fmt.Errorf("P0 item was not returned to stage: %v", item)
					}
					return nil
				},
			},
		},
	})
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

func TestEntraAgentIdAiValidation(t *testing.T) {
	upper := strings.ToUpper("0000000c-0000-0000-0000-00000000000c")
	for _, tc := range []struct {
		name  string
		set   func(*agentIdOutputs)
		error string
	}{
		{"uppercase connector client", func(o *agentIdOutputs) { o.connectorClient = upper }, "connector client ID as a lowercase GUID"},
		{"uppercase blueprint app", func(o *agentIdOutputs) { o.blueprintApp = upper }, "blueprint app ID as a lowercase GUID"},
		{"blueprint object not a guid", func(o *agentIdOutputs) { o.blueprintObject = "blueprint" }, "blueprint object ID as a lowercase GUID"},
		{"empty blueprint principal", func(o *agentIdOutputs) { o.blueprintPrincipal = "" }, "blueprint principal ID as a lowercase GUID"},
		{"uppercase sign-in client", func(o *agentIdOutputs) { o.signInClient = upper }, "sign-in client ID as a lowercase GUID"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, _ := newEntraAgentIdAiFake(t)
			outputs := agentIdInstalledOutputs
			tc.set(&outputs)
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Steps: []resource.TestStep{
					{
						Config:   entraAgentIdAiConfig(f, outputs),
						PlanOnly: true,
						// Terraform wraps the message, so any whitespace matches a space.
						ExpectError: regexp.MustCompile(strings.ReplaceAll(tc.error, " ", `\s+`)),
					},
				},
			})
		})
	}
}

// An import ID goes into the URL path of the read that follows, so the provider
// refuses one that isn't a directory ID before reading.
func TestEntraAgentIdAiImportInvalidId(t *testing.T) {
	f, _ := newEntraAgentIdAiFake(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:        entraAgentIdAiConfig(f, agentIdInstalledOutputs),
				ResourceName:  agentIdFinalAddress,
				ImportState:   true,
				ImportStateId: agentIdDirectory + "#x",
				ExpectError:   regexp.MustCompile(`directory\s+\(tenant\)\s+ID\s+as\s+a\s+lowercase\s+GUID`),
			},
		},
	})
}

// What TestAccEntraAgentIdAi installs. P0 checks the install against a real
// connector, so these name a directory where the install's Terraform, rendered for the
// service account P0 picks for it, is applied, and its outputs.
var entraAgentIdAiAccEnv = []string{
	"P0_ENTRA_AGENT_ID_AI_DIRECTORY_ID",
	"P0_ENTRA_AGENT_ID_AI_SUBSCRIPTION_ID",
	"P0_ENTRA_AGENT_ID_AI_REGION",
	"P0_ENTRA_AGENT_ID_AI_CONNECTOR_CLIENT_ID",
	"P0_ENTRA_AGENT_ID_AI_BLUEPRINT_APP_ID",
	"P0_ENTRA_AGENT_ID_AI_BLUEPRINT_OBJECT_ID",
	"P0_ENTRA_AGENT_ID_AI_BLUEPRINT_PRINCIPAL_ID",
	"P0_ENTRA_AGENT_ID_AI_SIGN_IN_CLIENT_ID",
}

// Installs Microsoft Entra Agent ID (AI) into a real P0 organization, then imports it
// back. The organization must be in an environment that offers the component, and the
// install's Terraform must already be applied and trust the service account P0 picks
// for the directory.
func TestAccEntraAgentIdAi(t *testing.T) {
	missing := []string{}
	for _, name := range append([]string{"TF_ACC", "P0_ORG", "P0_API_TOKEN"}, entraAgentIdAiAccEnv...) {
		if os.Getenv(name) == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		t.Skipf("Set %s to run the Microsoft Entra Agent ID (AI) acceptance test", strings.Join(missing, ", "))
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

resource "p0_entra_agent_id_ai_staged" "example" {
  directory_id    = %q
  subscription_id = %q
  region          = %q
}

resource "p0_entra_agent_id_ai" "example" {
  directory_id           = p0_entra_agent_id_ai_staged.example.directory_id
  connector_client_id    = %q
  blueprint_app_id       = %q
  blueprint_object_id    = %q
  blueprint_principal_id = %q
  sign_in_client_id      = %q
}
`, os.Getenv("P0_ORG"), host,
		os.Getenv("P0_ENTRA_AGENT_ID_AI_DIRECTORY_ID"),
		os.Getenv("P0_ENTRA_AGENT_ID_AI_SUBSCRIPTION_ID"),
		os.Getenv("P0_ENTRA_AGENT_ID_AI_REGION"),
		os.Getenv("P0_ENTRA_AGENT_ID_AI_CONNECTOR_CLIENT_ID"),
		os.Getenv("P0_ENTRA_AGENT_ID_AI_BLUEPRINT_APP_ID"),
		os.Getenv("P0_ENTRA_AGENT_ID_AI_BLUEPRINT_OBJECT_ID"),
		os.Getenv("P0_ENTRA_AGENT_ID_AI_BLUEPRINT_PRINCIPAL_ID"),
		os.Getenv("P0_ENTRA_AGENT_ID_AI_SIGN_IN_CLIENT_ID"))

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(agentIdFinalAddress, "state", "installed"),
					resource.TestMatchResourceAttr(agentIdFinalAddress, "connector_service_uri", regexp.MustCompile(`^https://`)),
					resource.TestMatchResourceAttr(agentIdFinalAddress, "connector_identity_client_id", regexp.MustCompile(`^[0-9a-f-]{36}$`)),
				),
			},
			{
				ResourceName:                         agentIdFinalAddress,
				ImportState:                          true,
				ImportStateId:                        os.Getenv("P0_ENTRA_AGENT_ID_AI_DIRECTORY_ID"),
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "directory_id",
			},
		},
	})
}
