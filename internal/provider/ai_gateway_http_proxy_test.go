package provider

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const (
	aiGatewayHttpProxyAddress = "p0_ai_gateway_http_proxy.example"
	aiGatewayHttpProxyId      = "git"
)

// Refuses `gateway` after the stage, as P0 does for a "step: new" field.
func TestAiGatewayHttpProxy(t *testing.T) {
	f := newFakeP0(t)
	f.refuse = func(step fakeStep, _ map[fakeItemKey]map[string]any) (int, string) {
		if _, ok := step.body["gateway"]; ok && step.nextState != "stage" {
			return http.StatusBadRequest, "'gateway' can only be altered on initial installation."
		}
		return 0, ""
	}
	item := func() map[string]any {
		return f.item(aiGatewayIntegrationKey, "http-proxy", aiGatewayHttpProxyId)
	}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: func(*terraform.State) error {
			if stored := item(); stored != nil {
				return fmt.Errorf("the HTTP proxy was not removed from P0: %v", stored)
			}
			return nil
		},
		Steps: []resource.TestStep{
			{
				Config: providerConfig(f) + fmt.Sprintf(`
resource "p0_ai_gateway_http_proxy" "example" {
  id         = %q
  gateway    = "primary"
  definition = { type = "github" }
}
`, aiGatewayHttpProxyId),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(aiGatewayHttpProxyAddress, "gateway", "primary"),
					resource.TestCheckResourceAttr(aiGatewayHttpProxyAddress, "definition.type", "github"),
					func(*terraform.State) error {
						stored := item()
						definition, _ := stored["definition"].(map[string]any)
						if stored["gateway"] != "primary" || definition["type"] != "github" || stored["state"] != "installed" {
							return fmt.Errorf("P0 item = %v", stored)
						}
						return nil
					},
				),
			},
			{
				ResourceName:      aiGatewayHttpProxyAddress,
				ImportState:       true,
				ImportStateId:     aiGatewayHttpProxyId,
				ImportStateVerify: true,
			},
		},
	})
}
