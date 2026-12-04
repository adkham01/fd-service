resource "random_password" "this" {
  length  = 32
  special = false
}

# The generated password is kept in SSM Parameter Store, encrypted, next to the other secrets.
resource "aws_ssm_parameter" "password" {
  name  = "/${var.name}/database/password"
  type  = "SecureString"
  value = random_password.this.result
}

module "this" {
  source  = "terraform-aws-modules/rds/aws"
  version = "6.12.0"

  allocated_storage                   = 50
  backup_retention_period             = 7
  create_db_option_group              = false
  create_db_parameter_group           = false
  create_db_subnet_group              = false
  create_monitoring_role              = false
  db_subnet_group_name                = var.vpc_name
  engine                              = "postgres"
  engine_version                      = "17"
  iam_database_authentication_enabled = false
  identifier                          = var.name
  instance_class                      = "db.t4g.micro"
  manage_master_user_password         = false
  max_allocated_storage               = 100
  option_group_name                   = "default:postgres-17"
  parameter_group_name                = "default.postgres17"
  password                            = random_password.this.result
  publicly_accessible                 = false
  skip_final_snapshot                 = true # staging: take a final snapshot before using this for real data
  username                            = replace(var.name, "-", "_")
  vpc_security_group_ids              = var.security_groups
}
