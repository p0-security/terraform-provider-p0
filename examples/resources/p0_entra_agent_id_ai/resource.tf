# Installs Microsoft Entra Agent ID (AI) in one apply. Full chain:
# p0_entra_agent_id_ai_staged -> the connector's Container App, managed
# identity and app registration, the agent identity blueprint and the sign-in
# client -> p0_entra_agent_id_ai.
#
# Whoever applies this needs these roles. In Microsoft Entra ID: Application
# Developer (or a directory that lets users register applications), Agent ID
# Administrator, Cloud Application Administrator and Privileged Role
# Administrator. On the subscription: Contributor plus Role Based Access
# Control Administrator, or Owner.

terraform {
  required_providers {
    p0 = {
      source = "p0-security/p0"
    }
    azapi = {
      source  = "Azure/azapi"
      version = "~> 2"
    }
    azuread = {
      source  = "hashicorp/azuread"
      version = "~> 3"
    }
    azurerm = {
      source  = "hashicorp/azurerm"
      version = "~> 4"
    }
    msgraph = {
      source  = "microsoft/msgraph"
      version = "~> 0.6"
    }
  }
}

# Every agent identity needs a sponsor, and so does the blueprint. Left unset,
# the sponsor is whoever applies this Terraform. Set it to a Microsoft 365 or
# dynamic group's object ID to have the group sponsor the blueprint instead.
variable "p0_entra_agent_id_ai_sponsor_group_id" {
  type    = string
  default = null
}

locals {
  entra_agent_id_ai = {
    directory_id    = "11111111-1111-1111-1111-111111111111"
    subscription_id = "22222222-2222-2222-2222-222222222222"
    region          = "eastus"
    # The issuer of each P0 gateway that signs in as the blueprint and the
    # sign-in client: its domain_hosting.oauth_endpoint, or its url when that
    # isn't set. Entra matches it exactly against the token's iss.
    gateway_issuers = ["https://gateway.example.com"]
  }
}

provider "azurerm" {
  tenant_id       = local.entra_agent_id_ai.directory_id
  subscription_id = local.entra_agent_id_ai.subscription_id
  features {}
}

provider "azuread" {
  tenant_id = local.entra_agent_id_ai.directory_id
}

provider "azapi" {
  tenant_id       = local.entra_agent_id_ai.directory_id
  subscription_id = local.entra_agent_id_ai.subscription_id
}

# Only for the agent identity blueprint, which azuread doesn't model.
provider "msgraph" {
  tenant_id = local.entra_agent_id_ai.directory_id
}

resource "p0_entra_agent_id_ai_staged" "example" {
  directory_id    = local.entra_agent_id_ai.directory_id
  subscription_id = local.entra_agent_id_ai.subscription_id
  region          = local.entra_agent_id_ai.region
}

# P0 finds the connector by connector_name: the resource group, Container
# Apps environment and Container App all take it.
resource "azurerm_resource_group" "p0_entra_agent_id_ai_connector" {
  name     = p0_entra_agent_id_ai_staged.example.connector_name
  location = local.entra_agent_id_ai.region
}

resource "azurerm_log_analytics_workspace" "p0_entra_agent_id_ai_connector" {
  name                = p0_entra_agent_id_ai_staged.example.connector_name
  location            = azurerm_resource_group.p0_entra_agent_id_ai_connector.location
  resource_group_name = azurerm_resource_group.p0_entra_agent_id_ai_connector.name
  sku                 = "PerGB2018"
  retention_in_days   = 30
}

# The connectors of Microsoft product integrations in this directory are
# deployed in this environment too.
resource "azurerm_container_app_environment" "p0_entra_agent_id_ai_connector" {
  name                       = p0_entra_agent_id_ai_staged.example.connector_name
  location                   = azurerm_resource_group.p0_entra_agent_id_ai_connector.location
  resource_group_name        = azurerm_resource_group.p0_entra_agent_id_ai_connector.name
  log_analytics_workspace_id = azurerm_log_analytics_workspace.p0_entra_agent_id_ai_connector.id
}

# The connector's own identity. It owns the blueprint and signs in as it
# through the blueprint's federated credential below, so it holds no Graph
# role of its own.
resource "azurerm_user_assigned_identity" "p0_entra_agent_id_ai_connector" {
  name                = p0_entra_agent_id_ai_staged.example.connector_name
  location            = azurerm_resource_group.p0_entra_agent_id_ai_connector.location
  resource_group_name = azurerm_resource_group.p0_entra_agent_id_ai_connector.name
}

data "msgraph_resource" "p0_entra_agent_id_ai_me" {
  count = var.p0_entra_agent_id_ai_sponsor_group_id == null ? 1 : 0
  url   = "me"

  response_export_values = {
    id = "id"
  }
}

locals {
  p0_entra_agent_id_ai_sponsor_ref = (
    var.p0_entra_agent_id_ai_sponsor_group_id == null
    ? "https://graph.microsoft.com/v1.0/users/${data.msgraph_resource.p0_entra_agent_id_ai_me[0].output.id}"
    : "https://graph.microsoft.com/v1.0/groups/${var.p0_entra_agent_id_ai_sponsor_group_id}"
  )
}

# The blueprint every grant's agent identity is created from.
resource "msgraph_resource" "p0_entra_agent_id_ai_blueprint" {
  url = "applications"
  body = {
    "@odata.type"         = "Microsoft.Graph.AgentIdentityBlueprint"
    displayName           = "P0 Microsoft Entra Agent ID (AI)"
    "sponsors@odata.bind" = [local.p0_entra_agent_id_ai_sponsor_ref]
    "owners@odata.bind" = [
      "https://graph.microsoft.com/v1.0/servicePrincipals/${azurerm_user_assigned_identity.p0_entra_agent_id_ai_connector.principal_id}",
    ]
  }

  response_export_values = {
    app_id = "appId"
  }

  retry = {
    error_message_regex = ["Object with id .* not found", "does not exist", "Request_ResourceNotFound"]
  }
}

locals {
  p0_entra_agent_id_ai_blueprint_app_id = msgraph_resource.p0_entra_agent_id_ai_blueprint.output.app_id
}

# The scope requesters sign in to the blueprint with, and the sign-in client
# pre-authorized on it, so no requester sees a consent prompt for it.
resource "msgraph_update_resource" "p0_entra_agent_id_ai_blueprint_api" {
  url = "applications/${msgraph_resource.p0_entra_agent_id_ai_blueprint.id}"
  body = {
    identifierUris = ["api://${local.p0_entra_agent_id_ai_blueprint_app_id}"]
    api = {
      requestedAccessTokenVersion = 2
      oauth2PermissionScopes = [
        {
          id                      = "4f1b9a3e-7c2d-4e5f-8a6b-0c9d8e7f6a5b"
          value                   = "access_agent"
          type                    = "User"
          isEnabled               = true
          adminConsentDisplayName = "Act through P0's agent identities"
          adminConsentDescription = "Lets P0's gateway act as an agent identity on behalf of the signed-in user."
          userConsentDisplayName  = "Act through P0's agent identities"
          userConsentDescription  = "Lets P0's gateway act as an agent identity on your behalf."
        },
      ]
      preAuthorizedApplications = [
        {
          appId                  = azuread_application.p0_entra_agent_id_ai_sign_in.client_id
          delegatedPermissionIds = ["4f1b9a3e-7c2d-4e5f-8a6b-0c9d8e7f6a5b"]
        },
      ]
    }
  }

  retry = {
    error_message_regex = ["Object with id .* not found", "does not exist", "Request_ResourceNotFound"]
  }
}

# Read back through the blueprint's type, which Graph answers only for a
# blueprint, and checked: Entra has been seen to accept a write and then lose
# it. Applying again rewrites what is missing.
data "msgraph_resource" "p0_entra_agent_id_ai_blueprint_read_back" {
  url = "applications/${msgraph_resource.p0_entra_agent_id_ai_blueprint.id}/microsoft.graph.agentIdentityBlueprint"

  response_export_values = {
    pre_authorized_app_ids = "api.preAuthorizedApplications[].appId"
    scope_ids              = "api.oauth2PermissionScopes[].id"
  }

  retry = {
    error_message_regex = ["Object with id .* not found", "does not exist", "Request_ResourceNotFound"]
  }

  depends_on = [msgraph_update_resource.p0_entra_agent_id_ai_blueprint_api]

  lifecycle {
    postcondition {
      condition = (
        contains(try(tolist(self.output.scope_ids), []), "4f1b9a3e-7c2d-4e5f-8a6b-0c9d8e7f6a5b") &&
        contains(try(tolist(self.output.pre_authorized_app_ids), []), azuread_application.p0_entra_agent_id_ai_sign_in.client_id)
      )
      error_message = "The blueprint lost its access_agent scope or the sign-in client's pre-authorization. Run terraform apply again."
    }
  }
}

resource "msgraph_resource" "p0_entra_agent_id_ai_blueprint_principal" {
  url = "servicePrincipals"
  body = {
    "@odata.type" = "Microsoft.Graph.AgentIdentityBlueprintPrincipal"
    appId         = local.p0_entra_agent_id_ai_blueprint_app_id
  }

  retry = {
    error_message_regex = ["Object with id .* not found", "does not exist", "Request_ResourceNotFound"]
  }
}

data "msgraph_resource" "p0_entra_agent_id_ai_blueprint_principal_read_back" {
  url = "servicePrincipals/${msgraph_resource.p0_entra_agent_id_ai_blueprint_principal.id}/microsoft.graph.agentIdentityBlueprintPrincipal"

  retry = {
    error_message_regex = ["Object with id .* not found", "does not exist", "Request_ResourceNotFound"]
  }
}

# Each gateway signs in as the blueprint with its own token. The subject names
# this blueprint, so a gateway's token for one install can't sign in as
# another's.
resource "msgraph_resource" "p0_entra_agent_id_ai_blueprint_gateway" {
  for_each = toset(local.entra_agent_id_ai.gateway_issuers)

  url = "applications/${msgraph_resource.p0_entra_agent_id_ai_blueprint.id}/federatedIdentityCredentials"
  body = {
    name      = "p0-gateway-${substr(sha256(each.value), 0, 16)}"
    issuer    = each.value
    subject   = "agent-id-blueprint/${local.p0_entra_agent_id_ai_blueprint_app_id}"
    audiences = ["api://AzureADTokenExchange"]
  }

  retry = {
    error_message_regex = ["Object with id .* not found", "does not exist", "Request_ResourceNotFound"]
  }
}

# The connector signs in as the blueprint with its managed identity's token.
resource "msgraph_resource" "p0_entra_agent_id_ai_blueprint_connector" {
  url = "applications/${msgraph_resource.p0_entra_agent_id_ai_blueprint.id}/federatedIdentityCredentials"
  body = {
    name      = "p0-connector"
    issuer    = "https://login.microsoftonline.com/${local.entra_agent_id_ai.directory_id}/v2.0"
    subject   = azurerm_user_assigned_identity.p0_entra_agent_id_ai_connector.principal_id
    audiences = ["api://AzureADTokenExchange"]
  }

  retry = {
    error_message_regex = ["Object with id .* not found", "does not exist", "Request_ResourceNotFound"]
  }
}

data "azuread_service_principal" "p0_entra_agent_id_ai_msgraph" {
  client_id = "00000003-0000-0000-c000-000000000000"
}

# The blueprint creates and deletes the agent identities it manages, lists
# them, and looks up each grant's sponsor. Agent identities themselves get no
# app role.
resource "azuread_app_role_assignment" "p0_entra_agent_id_ai_blueprint_graph" {
  for_each = toset([
    "AgentIdentity.CreateAsManager",
    # TODO(INT-1912): drop if the live test shows CreateAsManager can list
    # agent identities.
    "AgentIdentity.Read.All",
    "User.Read.All",
  ])

  app_role_id         = data.azuread_service_principal.p0_entra_agent_id_ai_msgraph.app_role_ids[each.value]
  principal_object_id = msgraph_resource.p0_entra_agent_id_ai_blueprint_principal.id
  resource_object_id  = data.azuread_service_principal.p0_entra_agent_id_ai_msgraph.object_id

  depends_on = [data.msgraph_resource.p0_entra_agent_id_ai_blueprint_principal_read_back]
}

data "azuread_client_config" "current" {}

# Requesters sign in to P0's gateway with this app, so that the gateway acts
# for the person using the agent rather than whoever installed it.
resource "azuread_application" "p0_entra_agent_id_ai_sign_in" {
  display_name     = "P0 Microsoft Entra Agent ID (AI) sign-in"
  sign_in_audience = "AzureADMyOrg"
  owners           = [data.azuread_client_config.current.object_id]

  web {
    redirect_uris = [for issuer in local.entra_agent_id_ai.gateway_issuers : "${trimsuffix(issuer, "/")}/authorize/mcp-callback"]
  }

  optional_claims {
    id_token {
      name = "upn"
    }
  }

  required_resource_access {
    resource_app_id = "00000003-0000-0000-c000-000000000000"

    dynamic "resource_access" {
      for_each = toset(["offline_access", "openid", "profile"])
      content {
        id   = data.azuread_service_principal.p0_entra_agent_id_ai_msgraph.oauth2_permission_scope_ids[resource_access.value]
        type = "Scope"
      }
    }
  }
}

resource "azuread_service_principal" "p0_entra_agent_id_ai_sign_in" {
  client_id = azuread_application.p0_entra_agent_id_ai_sign_in.client_id
  owners    = [data.azuread_client_config.current.object_id]
}

# Each gateway authenticates as the sign-in client with its own token instead
# of a secret.
resource "azuread_application_federated_identity_credential" "p0_entra_agent_id_ai_sign_in_gateway" {
  for_each = toset(local.entra_agent_id_ai.gateway_issuers)

  application_id = azuread_application.p0_entra_agent_id_ai_sign_in.id
  display_name   = "p0-gateway-${substr(sha256(each.value), 0, 16)}"
  issuer         = each.value
  subject        = "delegated-client/${azuread_application.p0_entra_agent_id_ai_sign_in.client_id}"
  audiences      = ["api://AzureADTokenExchange"]
}

# For every user, so that no requester sees a consent prompt when they sign in.
resource "azuread_service_principal_delegated_permission_grant" "p0_entra_agent_id_ai_sign_in" {
  service_principal_object_id          = azuread_service_principal.p0_entra_agent_id_ai_sign_in.object_id
  resource_service_principal_object_id = data.azuread_service_principal.p0_entra_agent_id_ai_msgraph.object_id
  claim_values                         = ["offline_access", "openid", "profile"]
}

resource "azurerm_container_app" "p0_entra_agent_id_ai_connector" {
  name                         = p0_entra_agent_id_ai_staged.example.connector_name
  container_app_environment_id = azurerm_container_app_environment.p0_entra_agent_id_ai_connector.id
  resource_group_name          = azurerm_resource_group.p0_entra_agent_id_ai_connector.name
  revision_mode                = "Single"

  identity {
    type         = "UserAssigned"
    identity_ids = [azurerm_user_assigned_identity.p0_entra_agent_id_ai_connector.id]
  }

  ingress {
    external_enabled = true
    target_port      = 8080
    traffic_weight {
      latest_revision = true
      percentage      = 100
    }
  }

  template {
    min_replicas = 1
    max_replicas = 1

    container {
      name = "connector"
      # P0's connector image, pinned by its tag and digest.
      # TODO(INT-1907): the published tag and digest, from the app's
      # CONNECTOR_IMAGE once INT-1906 pins it.
      image  = "docker.io/p0security/p0-connector-entra-agent-id-ai-azure:sha-0000000@sha256:0000000000000000000000000000000000000000000000000000000000000000"
      cpu    = 0.25
      memory = "0.5Gi"

      env {
        name  = "AZURE_CLIENT_ID"
        value = azurerm_user_assigned_identity.p0_entra_agent_id_ai_connector.client_id
      }

      env {
        name  = "P0_INVOKER_TENANT_ID"
        value = local.entra_agent_id_ai.directory_id
      }

      env {
        name  = "P0_INVOKER_CLIENT_ID"
        value = azuread_application.p0_entra_agent_id_ai_connector.client_id
      }

      # The blueprint the connector signs in as, and the only one whose agent
      # identities it deletes.
      env {
        name  = "P0_AGENT_IDENTITY_BLUEPRINT_APP_ID"
        value = local.p0_entra_agent_id_ai_blueprint_app_id
      }
    }
  }
}

# The app registration P0 calls the connector as.
resource "azuread_application" "p0_entra_agent_id_ai_connector" {
  display_name     = "P0 Microsoft Entra Agent ID (AI) connector"
  sign_in_audience = "AzureADMyOrg"
  owners           = [data.azuread_client_config.current.object_id]

  api {
    requested_access_token_version = 2
  }

  lifecycle {
    ignore_changes = [identifier_uris]
  }
}

resource "azuread_application_identifier_uri" "p0_entra_agent_id_ai_connector" {
  application_id = azuread_application.p0_entra_agent_id_ai_connector.id
  identifier_uri = "api://${azuread_application.p0_entra_agent_id_ai_connector.client_id}"
}

resource "azuread_service_principal" "p0_entra_agent_id_ai_connector" {
  client_id = azuread_application.p0_entra_agent_id_ai_connector.client_id
  owners    = [data.azuread_client_config.current.object_id]
}

# P0 signs in as the app registration with its service account's token
# instead of a secret.
resource "azuread_application_federated_identity_credential" "p0_entra_agent_id_ai_invoker" {
  application_id = azuread_application.p0_entra_agent_id_ai_connector.id
  display_name   = "p0-invoker"
  issuer         = "https://accounts.google.com"
  subject        = p0_entra_agent_id_ai_staged.example.service_account_id
  audiences      = ["api://AzureADTokenExchange"]
}

# P0 reads the Container App, as the app registration, to get the connector's
# URL and identity.
resource "azurerm_role_assignment" "p0_entra_agent_id_ai_reader" {
  scope                = azurerm_container_app.p0_entra_agent_id_ai_connector.id
  role_definition_name = "Reader"
  principal_id         = azuread_service_principal.p0_entra_agent_id_ai_connector.object_id
  principal_type       = "ServicePrincipal"
}

# Easy Auth admits only tokens from this directory for the connector's app
# registration.
resource "azapi_resource" "p0_entra_agent_id_ai_connector_auth" {
  type      = "Microsoft.App/containerApps/authConfigs@2024-03-01"
  name      = "current"
  parent_id = azurerm_container_app.p0_entra_agent_id_ai_connector.id

  body = {
    properties = {
      platform = {
        enabled = true
      }
      globalValidation = {
        unauthenticatedClientAction = "Return401"
      }
      identityProviders = {
        azureActiveDirectory = {
          enabled = true
          registration = {
            clientId     = azuread_application.p0_entra_agent_id_ai_connector.client_id
            openIdIssuer = "https://login.microsoftonline.com/${local.entra_agent_id_ai.directory_id}/v2.0"
          }
          validation = {
            allowedAudiences = [azuread_application.p0_entra_agent_id_ai_connector.client_id]
            defaultAuthorizationPolicy = {
              allowedApplications = [azuread_application.p0_entra_agent_id_ai_connector.client_id]
            }
          }
        }
      }
    }
  }
}

# Completes the install. Creating it reads the Container App, checks that the
# connector runs as the blueprint and that P0 can reach it, which can take a
# few minutes while the federated identity credentials start working.
resource "p0_entra_agent_id_ai" "example" {
  directory_id           = p0_entra_agent_id_ai_staged.example.directory_id
  connector_client_id    = azuread_application.p0_entra_agent_id_ai_connector.client_id
  blueprint_app_id       = local.p0_entra_agent_id_ai_blueprint_app_id
  blueprint_object_id    = msgraph_resource.p0_entra_agent_id_ai_blueprint.id
  blueprint_principal_id = msgraph_resource.p0_entra_agent_id_ai_blueprint_principal.id
  sign_in_client_id      = azuread_application.p0_entra_agent_id_ai_sign_in.client_id

  depends_on = [
    azuread_application_federated_identity_credential.p0_entra_agent_id_ai_invoker,
    azuread_application_identifier_uri.p0_entra_agent_id_ai_connector,
    azurerm_role_assignment.p0_entra_agent_id_ai_reader,
    azapi_resource.p0_entra_agent_id_ai_connector_auth,
    azuread_app_role_assignment.p0_entra_agent_id_ai_blueprint_graph,
    msgraph_resource.p0_entra_agent_id_ai_blueprint_connector,
    msgraph_resource.p0_entra_agent_id_ai_blueprint_gateway,
    data.msgraph_resource.p0_entra_agent_id_ai_blueprint_read_back,
    azuread_application_federated_identity_credential.p0_entra_agent_id_ai_sign_in_gateway,
    azuread_service_principal_delegated_permission_grant.p0_entra_agent_id_ai_sign_in,
  ]
}

# Microsoft product integrations in this directory chain to the install by its
# directory_id. Their connectors run in its environment and grant to agent
# identities from its blueprint.
output "entra_agent_id_ai_environment_id" {
  value = p0_entra_agent_id_ai.example.environment_id
}

output "entra_agent_id_ai_blueprint_principal_id" {
  value = p0_entra_agent_id_ai.example.blueprint_principal_id
}
