# Complete a PostgreSQL (AI) installation once the connector infrastructure is deployed.
resource "p0_postgres_ai_staged" "example" {
  id = "my-postgres-instance"
  hosting = {
    type         = "aws-rds"
    instance_arn = "arn:aws:rds:us-east-1:123456789012:db:my-postgres-instance"
    vpc_id       = "vpc-0123456789abcdef0"
  }
}

resource "p0_postgres_ai" "example" {
  id         = p0_postgres_ai_staged.example.id
  port       = "5432"
  default_db = "postgres"
}
