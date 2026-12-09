# Adds the Entra ID enterprise application acme-aws, whose Entra ID reads each
# user's AWS roles from P0 at sign-in. It needs no connector and no secret.
#
# Set up Entra ID with these values:
#
# - A custom authentication extension for TokenIssuanceStart, with the target
#   URL https://api.p0.app/integrations/entra-id-aws-iam-federation/<org>/apps/acme-aws/claims
#   and the claims awsRoles and sessionName. It authenticates with the app
#   registration claims_app_id, which needs admin consent.
# - The enterprise application saml_app_id uses the extension as its custom
#   claims provider, and maps awsRoles to
#   https://aws.amazon.com/SAML/Attributes/Role and sessionName to
#   https://aws.amazon.com/SAML/Attributes/RoleSessionName.
resource "p0_entra_id_aws_iam_federation_app" "example" {
  id            = "acme-aws"
  tenant_id     = "00000000-0000-0000-0000-000000000000"
  saml_app_id   = "11111111-1111-1111-1111-111111111111"
  claims_app_id = "22222222-2222-2222-2222-222222222222"
}
