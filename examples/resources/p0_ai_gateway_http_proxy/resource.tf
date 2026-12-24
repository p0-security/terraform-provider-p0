# The gateway must be installed first. See the p0_ai_gateway example.
resource "p0_ai_gateway_http_proxy" "git" {
  id      = "git"
  gateway = p0_ai_gateway.example.id

  definition = {
    type = "github"
  }
}
