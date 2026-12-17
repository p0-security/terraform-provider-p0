# Installs P0's Microsoft SharePoint (AI) connector on Azure Container Apps,
# beside Microsoft Entra Agent ID (AI), in the same configuration. Full chain:
# p0_entra_agent_id_ai (see its example, which declares the providers) ->
# p0_sharepoint_ai_connector_staged -> the connector's Container App, managed
# identity and app registration, and the blueprint's consent ->
# p0_sharepoint_ai_connector.
#
# Whoever applies this needs these roles. In Microsoft Entra ID: Application
# Developer (or a directory that lets users register applications), Agent ID
# Administrator, Cloud Application Administrator and Privileged Role
# Administrator. On the subscription: Contributor plus Role Based Access
# Control Administrator, or Owner.

resource "p0_sharepoint_ai_connector_staged" "example" {
  directory_id = p0_entra_agent_id_ai.example.directory_id
}

locals {
  sharepoint = {
    directory_id = p0_sharepoint_ai_connector_staged.example.directory_id
    # P0 reads the connector's Container App in the Microsoft Entra Agent ID
    # (AI) connector's resource group.
    resource_group_name = p0_entra_agent_id_ai.example.connector_name
    connector_name      = p0_sharepoint_ai_connector_staged.example.connector_name
    location            = p0_entra_agent_id_ai_staged.example.region
  }
}

# The connector's own identity, which holds the Microsoft Graph app roles
# below. P0 calls the connector through the app registration further down
# instead.
resource "azurerm_user_assigned_identity" "p0_sharepoint_ai_connector" {
  name                = local.sharepoint.connector_name
  location            = local.sharepoint.location
  resource_group_name = local.sharepoint.resource_group_name
}

data "azuread_service_principal" "p0_sharepoint_ai_msgraph" {
  client_id = "00000003-0000-0000-c000-000000000000"
}

# Sites.FullControl.All can change the permissions of any site in the
# directory. The connector writes them only for agent identities from the
# blueprint, which Application.Read.All lets it check.
resource "azuread_app_role_assignment" "p0_sharepoint_ai_connector_graph" {
  for_each = toset([
    "Application.Read.All",
    "Sites.FullControl.All",
  ])

  app_role_id         = data.azuread_service_principal.p0_sharepoint_ai_msgraph.app_role_ids[each.value]
  principal_object_id = azurerm_user_assigned_identity.p0_sharepoint_ai_connector.principal_id
  resource_object_id  = data.azuread_service_principal.p0_sharepoint_ai_msgraph.object_id
}

# Consent for every user to the blueprint's delegated Microsoft Graph scope,
# which its agent identities act with for the requester. Sites.Selected
# reaches only the sites P0 grants an agent identity a permission on. Agent
# identities get no app role: without a requester behind it, no token reaches
# a site.
resource "msgraph_resource" "p0_sharepoint_ai_graph_consent" {
  url = "oauth2PermissionGrants"
  body = {
    clientId    = p0_entra_agent_id_ai.example.blueprint_principal_id
    consentType = "AllPrincipals"
    resourceId  = data.azuread_service_principal.p0_sharepoint_ai_msgraph.object_id
    scope       = "Sites.Selected"
  }

  retry = {
    error_message_regex = ["Object with id .* not found", "does not exist", "NotFound"]
  }
}

# Entra has been seen to accept a write and then lose it, so the consent is
# read back and checked on every apply.
data "msgraph_resource" "p0_sharepoint_ai_graph_consent_read_back" {
  url = "oauth2PermissionGrants/${msgraph_resource.p0_sharepoint_ai_graph_consent.id}"

  response_export_values = {
    client_id    = "clientId"
    consent_type = "consentType"
    resource_id  = "resourceId"
    scope        = "scope"
  }

  retry = {
    error_message_regex = ["Object with id .* not found", "does not exist", "NotFound"]
  }

  lifecycle {
    postcondition {
      # Graph keeps the scopes as one space-separated string.
      condition = (
        try(self.output.client_id, null) == p0_entra_agent_id_ai.example.blueprint_principal_id &&
        try(self.output.consent_type, null) == "AllPrincipals" &&
        try(self.output.resource_id, null) == data.azuread_service_principal.p0_sharepoint_ai_msgraph.object_id &&
        length(setsubtract(["Sites.Selected"], split(" ", try(self.output.scope, "")))) == 0
      )
      error_message = "The blueprint lost its Microsoft Graph consent. Run terraform apply -replace=msgraph_resource.p0_sharepoint_ai_graph_consent."
    }
  }
}

# Agent identities can't be consented to themselves, so they inherit the
# blueprint's scopes. Graph answers this POST with no ID, so it is an action
# rather than a tracked resource, and the read-back below checks it.
resource "msgraph_resource_action" "p0_sharepoint_ai_graph_inheritable" {
  resource_url = "applications/${p0_entra_agent_id_ai.example.blueprint_object_id}/microsoft.graph.agentIdentityBlueprint/inheritablePermissions"
  method       = "POST"
  body = {
    resourceAppId = "00000003-0000-0000-c000-000000000000"
    inheritableScopes = {
      "@odata.type" = "microsoft.graph.enumeratedScopes"
      scopes        = ["Sites.Selected"]
    }
  }

  retry = {
    error_message_regex = ["Object with id .* not found", "does not exist", "NotFound"]
  }

  depends_on = [msgraph_resource.p0_sharepoint_ai_graph_consent]
}

# Entra has been seen to accept the entry above and then lose it, so it is
# read back and checked on every apply.
data "msgraph_resource" "p0_sharepoint_ai_graph_inheritable_read_back" {
  url = "applications/${p0_entra_agent_id_ai.example.blueprint_object_id}/microsoft.graph.agentIdentityBlueprint/inheritablePermissions/00000003-0000-0000-c000-000000000000"

  response_export_values = {
    scopes = "inheritableScopes.scopes"
  }

  retry = {
    error_message_regex = ["Object with id .* not found", "does not exist", "NotFound"]
  }

  depends_on = [msgraph_resource_action.p0_sharepoint_ai_graph_inheritable]

  lifecycle {
    postcondition {
      condition     = length(setsubtract(["Sites.Selected"], try(tolist(self.output.scopes), []))) == 0
      error_message = "The blueprint lost its inheritable Microsoft Graph scopes. Run terraform apply -replace=msgraph_resource_action.p0_sharepoint_ai_graph_inheritable."
    }
  }
}

# Runs in the Microsoft Entra Agent ID (AI) connector's Container Apps
# environment.
resource "azurerm_container_app" "p0_sharepoint_ai_connector" {
  name                         = local.sharepoint.connector_name
  container_app_environment_id = p0_entra_agent_id_ai.example.environment_id
  resource_group_name          = local.sharepoint.resource_group_name
  revision_mode                = "Single"

  identity {
    type         = "UserAssigned"
    identity_ids = [azurerm_user_assigned_identity.p0_sharepoint_ai_connector.id]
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
      # TODO(INT-1911): the published tag and digest, from the app's
      # CONNECTOR_IMAGE once INT-1910 pins it.
      image  = "docker.io/p0security/p0-connector-sharepoint-ai-azure:sha-0000000@sha256:0000000000000000000000000000000000000000000000000000000000000000"
      cpu    = 0.25
      memory = "0.5Gi"

      env {
        name  = "AZURE_CLIENT_ID"
        value = azurerm_user_assigned_identity.p0_sharepoint_ai_connector.client_id
      }

      env {
        name  = "P0_INVOKER_TENANT_ID"
        value = local.sharepoint.directory_id
      }

      env {
        name  = "P0_INVOKER_CLIENT_ID"
        value = azuread_application.p0_sharepoint_ai_connector.client_id
      }

      # The connector grants only agent identities from this blueprint: the
      # ones Microsoft Entra Agent ID (AI) made for a grant.
      env {
        name  = "P0_AGENT_IDENTITY_BLUEPRINT_APP_ID"
        value = p0_entra_agent_id_ai.example.blueprint_app_id
      }
    }
  }
}

data "azuread_client_config" "p0_sharepoint_ai_connector" {}

# The app registration P0 calls the connector as.
resource "azuread_application" "p0_sharepoint_ai_connector" {
  display_name     = "P0 SharePoint connector"
  sign_in_audience = "AzureADMyOrg"
  owners           = [data.azuread_client_config.p0_sharepoint_ai_connector.object_id]

  api {
    requested_access_token_version = 2
  }

  lifecycle {
    ignore_changes = [identifier_uris]
  }
}

resource "azuread_application_identifier_uri" "p0_sharepoint_ai_connector" {
  application_id = azuread_application.p0_sharepoint_ai_connector.id
  identifier_uri = "api://${azuread_application.p0_sharepoint_ai_connector.client_id}"
}

resource "azuread_service_principal" "p0_sharepoint_ai_connector" {
  client_id = azuread_application.p0_sharepoint_ai_connector.client_id
  owners    = [data.azuread_client_config.p0_sharepoint_ai_connector.object_id]
}

# P0 calls every Microsoft product connector in the directory as the Microsoft
# Entra Agent ID (AI) service account, with its token instead of a secret.
resource "azuread_application_federated_identity_credential" "p0_sharepoint_ai_invoker" {
  application_id = azuread_application.p0_sharepoint_ai_connector.id
  display_name   = "p0-invoker"
  issuer         = "https://accounts.google.com"
  subject        = p0_entra_agent_id_ai_staged.example.service_account_id
  audiences      = ["api://AzureADTokenExchange"]
}

# P0 reads the Container App, as the app registration, to get the connector's
# URL.
resource "azurerm_role_assignment" "p0_sharepoint_ai_reader" {
  scope                = azurerm_container_app.p0_sharepoint_ai_connector.id
  role_definition_name = "Reader"
  principal_id         = azuread_service_principal.p0_sharepoint_ai_connector.object_id
  principal_type       = "ServicePrincipal"
}

# Easy Auth admits only tokens from this directory for the connector's app
# registration.
resource "azapi_resource" "p0_sharepoint_ai_connector_auth" {
  type      = "Microsoft.App/containerApps/authConfigs@2024-03-01"
  name      = "current"
  parent_id = azurerm_container_app.p0_sharepoint_ai_connector.id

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
            clientId     = azuread_application.p0_sharepoint_ai_connector.client_id
            openIdIssuer = "https://login.microsoftonline.com/${local.sharepoint.directory_id}/v2.0"
          }
          validation = {
            allowedAudiences = [azuread_application.p0_sharepoint_ai_connector.client_id]
            defaultAuthorizationPolicy = {
              allowedApplications = [azuread_application.p0_sharepoint_ai_connector.client_id]
            }
          }
        }
      }
    }
  }
}

# Completes the install. Creating it reads the Container App and checks that
# P0 can reach the connector, which can take a few minutes while the federated
# identity credential starts working.
resource "p0_sharepoint_ai_connector" "example" {
  directory_id        = p0_sharepoint_ai_connector_staged.example.directory_id
  connector_client_id = azuread_application.p0_sharepoint_ai_connector.client_id

  depends_on = [
    azuread_application_federated_identity_credential.p0_sharepoint_ai_invoker,
    azuread_application_identifier_uri.p0_sharepoint_ai_connector,
    azurerm_role_assignment.p0_sharepoint_ai_reader,
    azapi_resource.p0_sharepoint_ai_connector_auth,
    azuread_app_role_assignment.p0_sharepoint_ai_connector_graph,
    data.msgraph_resource.p0_sharepoint_ai_graph_consent_read_back,
    data.msgraph_resource.p0_sharepoint_ai_graph_inheritable_read_back,
  ]
}
