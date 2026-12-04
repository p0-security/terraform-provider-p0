provider "p0" {
  enable_preview_resources = true
}

variable "jira_client_secret" {
  type      = string
  sensitive = true
  ephemeral = true
}

resource "p0_jira_tracker_site" "example" {
  id                       = "acme.atlassian.net"
  client_id                = "aBcDeFgHiJkLmNoPqRsTuVwXyZ012345"
  client_secret_wo         = var.jira_client_secret
  client_secret_wo_version = 1
}
