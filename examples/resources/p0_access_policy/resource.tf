# Certain policy settings require preinstalled integrations in the P0 app. For these examples, the following must be installed in your P0 app prior to running this terraform: 
# the Okta group (via an installed Okta directory listing integration, see p0_okta_directory_listing)
# the "aws" integration (see p0_aws_iam_write)
# and the PagerDuty integration (connected in-app, not via Terraform).
resource "p0_access_policy" "example" {
  name = "okta-aws-developers-oncall"
  requestor = {
    type   = "group"
    effect = "keep"
    groups = [{
      directory = "okta"
      id        = "00abcdefghijklmno697"
      label     = "AWS Developers"
    }]
  }
  resource = {
    type    = "integration"
    service = "aws"
    filters = {
      "tag" = {
        effect  = "keep"
        key     = "p0_grantable"
        pattern = "1|true"
      }
    }
  }
  approval = [{
    type        = "auto"
    integration = "pagerduty"
    options = {
      require_reason = true
    }
  }]
}

# Example to demonstrate request policy routing based on the requested access duration. If a smaller requested duration is requested the request is automatically approved, if larger the request needs manual approval. 
resource "p0_access_policy" "policy_max_duration" {
  name = "demonstrate-max-duration"
  requestor = {
    type = "any"
  }
  resource = {
    type = "any"
  }
  approval = [{
    // automatically approved if requested access duration is <= 1 hour
    type = "persistent"
    max_duration = {
      time : 1
      unit : "h"
    }
    }, {
    // request needs manual approval if requested time does not match the persistent maxDuration listed above
    type = "p0"
  }]
}

# Agentic requestor: matches agent sessions rather than a human directly.
# This example matches only the "my-agent-client" gateway client agent, as long as
# no human user is present (a headless agent session), and denies access.
resource "p0_access_policy" "agentic_headless" {
  name = "mcp-agent-headless"
  requestor = {
    type = "agentic"
    agent = {
      type      = "agent-client"
      client_id = "my-agent-client"
    }
    user = {
      type = "none"
    }
  }
  resource = {
    type    = "integration"
    service = "aws"
    filters = {
      "tag" = {
        effect  = "keep"
        key     = "p0_grantable"
        pattern = "1|true"
      }
    }
  }
  approval = [{
    type = "deny"
  }]
}

# Agentic requestor: matches an agent federated by an identity provider,
# owned by a member of a directory group.
resource "p0_access_policy" "agentic_federated" {
  name = "federated-agent-owner-group"
  requestor = {
    type = "agentic"
    agent = {
      type            = "provider"
      provider_id     = "okta-idp"
      subject_pattern = "^svc-.*$"
    }
    user = {
      type   = "group"
      effect = "keep"
      groups = [{
        directory = "okta"
        id        = "00abcdefghijklmno697"
        label     = "AWS Developers"
      }]
    }
  }
  resource = {
    type    = "integration"
    service = "aws"
  }
  approval = [{
    type        = "auto"
    integration = "pagerduty"
    options = {
      require_reason = true
    }
  }]
}

# Agentic requestor, agent-to-agent: matches the "orchestrator" gateway client
# agent acting on behalf of an agent federated by an identity provider.
resource "p0_access_policy" "agentic_agent_to_agent" {
  name = "orchestrator-for-federated-agent"
  requestor = {
    type = "agentic"
    agent = {
      type      = "agent-client"
      client_id = "orchestrator"
    }
    user = {
      type = "agent"
      agent = {
        type        = "provider"
        provider_id = "okta-idp"
      }
    }
  }
  resource = {
    type    = "integration"
    service = "aws"
  }
  approval = [{
    type = "p0"
  }]
}

# Approves a Postgres role request when the requestor is the assignee of an
# open issue in the Jira project SEC whose "Database role" select field equals
# the requested role. Other requests go to P0's security reviewers.
resource "p0_access_policy" "jira_ticket" {
  name = "jira-ticket"
  requestor = {
    type = "any"
  }
  resource = {
    type    = "integration"
    service = "pg"
  }
  approval = [{
    type        = "ticket"
    integration = "jira-tracker"
    namespace   = "SEC"
    fields = [{
      request = "name"
      ticket  = "Database role"
    }]
    }, {
    type = "p0"
  }]
}

# The owner of an agent approves its requests for AWS SSM (AI) commands. Anything
# else goes to P0's security reviewers.
resource "p0_access_policy" "agent_owner_ssm" {
  name = "agent-owner-ssm"
  requestor = {
    type = "agentic"
    agent = {
      type      = "agent-client"
      client_id = "my-agent-client"
    }
  }
  resource = {
    type    = "integration"
    service = "aws-ssm-ai"
  }
  approval = [{
    type = "agent-owner"
    }, {
    type = "p0"
  }]
}
