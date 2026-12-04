# Stage a PostgreSQL (AWS RDS) installation.
# Prerequisite: the VPC must already have an Amazon RDS integration installed in P0 (see p0_aws_rds).
# Staging computes hosting.connector_arn, the connector Lambda P0 expects; deploy it with the P0
# app modules (p0-connector/aws, p0-db/aws) before finalizing. See the p0_postgres example for the full chain.
resource "p0_postgres_staged" "example" {
  id = "my-postgres-instance"
  hosting = {
    type         = "aws-rds"
    instance_arn = "arn:aws:rds:us-east-1:123456789012:db:my-postgres-instance"
    vpc_id       = "vpc-0123456789abcdef0"
  }
}

# Complete the install once the connector infrastructure is deployed.
resource "p0_postgres" "example" {
  id         = p0_postgres_staged.example.id
  port       = "5432"
  default_db = "postgres"
}

# Stage a PostgreSQL installation with vaulted credentials (preview). P0's connector
# signs in as the login stored in the AWS Secrets Manager secret
# p0/install/postgres/<vpc_id>/<id>/p0manager, in the instance's account and region.
# The connector deploys as p0-pg-vaulted-<vpc_id>, named by hosting.connector_arn.
resource "p0_postgres_staged" "vaulted" {
  id = "my-vaulted-postgres-instance"
  hosting = {
    type           = "aws-rds-vaulted"
    instance_arn   = "arn:aws:rds:us-east-1:123456789012:db:my-vaulted-postgres-instance"
    vpc_id         = "vpc-0123456789abcdef0"
    manager_secret = "p0"
  }
}

resource "p0_postgres" "vaulted" {
  id         = p0_postgres_staged.vaulted.id
  port       = "5432"
  default_db = "postgres"
}
