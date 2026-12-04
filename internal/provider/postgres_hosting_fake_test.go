// Copyright (c) 2026 P0 Security, Inc
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// In the style of redshift_ai_fake_test.go, for the hosting of PostgreSQL and
// PostgreSQL (AI) installs.

// Each hosting option's fields, as the app's postgres and postgres-ai
// components.ts define them. The fake drops any other field, so a field the
// provider misnames reads back empty.
var postgresHostingSchema = map[string][]string{
	"aws-rds":         {"type", "connectorArn", "instanceArn", "resourceId", "vpcId"},
	"aws-rds-vaulted": {"type", "connectorArn", "instanceArn", "resourceId", "vpcId", "managerSecret"},
}

// The iam-write item's fields, besides state and label.
var postgresItemFields = []string{"hostname", "port", "defaultDb", "hosting"}

const (
	postgresTestInstanceArn = "arn:aws:rds:us-east-1:123456789012:db:my-postgres-instance"
	postgresTestVpcId       = "vpc-0123456789abcdef0"
	postgresTestHostname    = "my-postgres-instance.abc123.us-east-1.rds.amazonaws.com"
)

// postgresFake fakes P0's install API for postgres and postgres-ai iam-write
// items. It sets the connector ARN as the app's hosting assemblers do, and the
// hostname once P0 would verify the item. It records the body of each PUT, so
// a test can check what the provider sends.
type postgresFake struct {
	*fakeP0
	mu   sync.Mutex
	puts map[fakeItemKey][]map[string]any
}

func newPostgresFake(t *testing.T) *postgresFake {
	f := &postgresFake{fakeP0: newFakeP0(t), puts: map[fakeItemKey][]map[string]any{}}
	f.fakeP0.refuse = func(step fakeStep, _ map[fakeItemKey]map[string]any) (int, string) {
		if step.nextState == "stage" {
			f.mu.Lock()
			f.puts[step.key] = append(f.puts[step.key], step.body)
			f.mu.Unlock()
		}
		return 0, ""
	}
	f.normalize = func(key fakeItemKey, item map[string]any) {
		if !slices.Contains([]string{"postgres", "postgres-ai"}, key.integration) || key.component != "iam-write" {
			t.Errorf("unexpected item %v in the fake PostgreSQL install", key)
			return
		}
		for field := range item {
			if field != "state" && field != "label" && !slices.Contains(postgresItemFields, field) {
				delete(item, field)
			}
		}
		if hosting, ok := item["hosting"].(map[string]any); ok {
			hostingType, _ := hosting["type"].(string)
			fields, ok := postgresHostingSchema[hostingType]
			if !ok {
				t.Errorf("unexpected hosting type %q", hostingType)
				return
			}
			for field := range hosting {
				if !slices.Contains(fields, field) {
					delete(hosting, field)
				}
			}
			hosting["connectorArn"] = postgresConnectorArn(hostingType)
		}
		if item["state"] != "stage" {
			item["hostname"] = postgresTestHostname
		}
	}
	return f
}

// The connector ARN the app's assembler gives each hosting type.
func postgresConnectorArn(hostingType string) string {
	name := "p0-pg-" + postgresTestVpcId
	if hostingType == "aws-rds-vaulted" {
		name = "p0-pg-vaulted-" + postgresTestVpcId
	}
	return "arn:aws:lambda:us-east-1:123456789012:function:" + name
}

// The body of the PUT that staged the item: the first one.
func (f *postgresFake) stagedBody(t *testing.T, integration, id string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	puts := f.puts[fakeItemKey{integration, "iam-write", id}]
	if len(puts) == 0 {
		t.Fatalf("the provider never staged %s/%s", integration, id)
	}
	body, err := json.Marshal(puts[0])
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// A staged install and the install that completes it. managerSecret is left
// out of the configuration when empty.
func postgresConfig(f *postgresFake, resourceType, hostingType, managerSecret string) string {
	secret := ""
	if managerSecret != "" {
		secret = fmt.Sprintf("\n    manager_secret = %q", managerSecret)
	}
	return providerConfig(f.fakeP0) + fmt.Sprintf(`
resource "%[1]s_staged" "test" {
  id = "my-postgres-instance"
  hosting = {
    type         = %[2]q
    instance_arn = %[3]q
    vpc_id       = %[4]q%[5]s
  }
}

resource "%[1]s" "test" {
  id         = %[1]s_staged.test.id
  port       = "5432"
  default_db = "postgres"
}
`, resourceType, hostingType, postgresTestInstanceArn, postgresTestVpcId, secret)
}

func TestPostgresStagedHosting(t *testing.T) {
	const (
		// What the provider sent for aws-rds before it accepted aws-rds-vaulted.
		awsRdsBody  = `{"hosting":{"connectorArn":"","instanceArn":"` + postgresTestInstanceArn + `","type":"aws-rds","vpcId":"` + postgresTestVpcId + `"},"state":null}`
		vaultedBody = `{"hosting":{"connectorArn":"","instanceArn":"` + postgresTestInstanceArn + `","managerSecret":{"type":"p0"},"type":"aws-rds-vaulted","vpcId":"` + postgresTestVpcId + `"},"state":null}`
	)
	cases := []struct {
		integration, resourceType, hostingType, managerSecret string
		wantBody, wantManagerSecret                           string
	}{
		{"postgres", "p0_postgres", "aws-rds", "", awsRdsBody, ""},
		{"postgres", "p0_postgres", "aws-rds-vaulted", "", vaultedBody, "p0"},
		{"postgres", "p0_postgres", "aws-rds-vaulted", "p0", vaultedBody, "p0"},
		{"postgres-ai", "p0_postgres_ai", "aws-rds", "", awsRdsBody, ""},
		{"postgres-ai", "p0_postgres_ai", "aws-rds-vaulted", "", vaultedBody, "p0"},
		{"postgres-ai", "p0_postgres_ai", "aws-rds-vaulted", "p0", vaultedBody, "p0"},
	}
	for _, c := range cases {
		name := c.resourceType + "/" + c.hostingType
		if c.managerSecret != "" {
			name += "/manager_secret"
		}
		t.Run(name, func(t *testing.T) {
			f := newPostgresFake(t)
			staged := c.resourceType + "_staged.test"
			managerSecretCheck := resource.TestCheckNoResourceAttr(staged, "hosting.manager_secret")
			if c.wantManagerSecret != "" {
				managerSecretCheck = resource.TestCheckResourceAttr(staged, "hosting.manager_secret", c.wantManagerSecret)
			}
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Steps: []resource.TestStep{{
					Config: postgresConfig(f, c.resourceType, c.hostingType, c.managerSecret),
					Check: resource.ComposeAggregateTestCheckFunc(
						func(*terraform.State) error {
							if got := f.stagedBody(t, c.integration, "my-postgres-instance"); got != c.wantBody {
								return fmt.Errorf("staged body:\n got %s\nwant %s", got, c.wantBody)
							}
							return nil
						},
						resource.TestCheckResourceAttr(staged, "hosting.type", c.hostingType),
						resource.TestCheckResourceAttr(staged, "hosting.connector_arn", postgresConnectorArn(c.hostingType)),
						managerSecretCheck,
						resource.TestCheckResourceAttr(c.resourceType+".test", "state", "installed"),
						resource.TestCheckResourceAttr(c.resourceType+".test", "hostname", postgresTestHostname),
					),
				}},
			})
		})
	}
}

func TestPostgresStagedManagerSecretInvalid(t *testing.T) {
	cases := []struct {
		name, hostingType, managerSecret string
		wantError                        *regexp.Regexp
	}{
		{"only for vaulted hosting", "aws-rds", "p0", regexp.MustCompile(`manager_secret[\s\S]*aws-rds-vaulted`)},
		{"only p0", "aws-rds-vaulted", "aws", regexp.MustCompile(`value must be one of`)},
	}
	for _, resourceType := range []string{"p0_postgres", "p0_postgres_ai"} {
		for _, c := range cases {
			t.Run(resourceType+"/"+c.name, func(t *testing.T) {
				f := newPostgresFake(t)
				resource.UnitTest(t, resource.TestCase{
					ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
					Steps: []resource.TestStep{{
						Config:      postgresConfig(f, resourceType, c.hostingType, c.managerSecret),
						PlanOnly:    true,
						ExpectError: c.wantError,
					}},
				})
				if len(f.puts) != 0 {
					t.Errorf("the provider called P0 for a configuration it should refuse: %v", f.puts)
				}
			})
		}
	}
}
