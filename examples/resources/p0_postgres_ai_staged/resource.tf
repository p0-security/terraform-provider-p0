# Stage a PostgreSQL (AI) installation (AWS RDS).
# Prerequisite: the VPC must already have an Amazon RDS integration installed in P0 (see p0_aws_rds).
# Staging computes hosting.connector_arn, the connector Lambda P0 expects. A PostgreSQL and a
# PostgreSQL (AI) installation in the same VPC share it. Deploy it before finalizing, as in
# the p0_postgres example.
resource "p0_postgres_ai_staged" "example" {
  id = "my-postgres-instance"
  hosting = {
    type         = "aws-rds"
    instance_arn = "arn:aws:rds:us-east-1:123456789012:db:my-postgres-instance"
    vpc_id       = "vpc-0123456789abcdef0"
  }
}

# Or stage it with vaulted credentials (preview). The connector signs in as the login stored
# in the AWS Secrets Manager secret p0/install/postgres/<vpc_id>/<id>/p0manager.
resource "p0_postgres_ai_staged" "vaulted" {
  id = "my-vaulted-postgres-instance"
  hosting = {
    type           = "aws-rds-vaulted"
    instance_arn   = "arn:aws:rds:us-east-1:123456789012:db:my-vaulted-postgres-instance"
    vpc_id         = "vpc-0123456789abcdef0"
    manager_secret = "p0"
  }
}
