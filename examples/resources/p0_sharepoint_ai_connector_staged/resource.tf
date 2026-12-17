# Staging names the connector's Container App. P0 calls the connector as the
# Microsoft Entra Agent ID (AI) service account, so this requires
# p0_entra_agent_id_ai on the same directory. See the
# p0_sharepoint_ai_connector example for the full chain.
resource "p0_sharepoint_ai_connector_staged" "example" {
  directory_id = p0_entra_agent_id_ai.example.directory_id
}
