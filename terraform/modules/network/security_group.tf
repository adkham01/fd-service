module "security_group_bastion" {
  source  = "terraform-aws-modules/security-group/aws"
  version = "5.3.1"

  description        = "Security group for the bastion host"
  egress_cidr_blocks = ["0.0.0.0/0"]
  name               = "${var.name}-bastion"
  vpc_id             = module.vpc.vpc_id

  ingress_with_cidr_blocks = [
    for cidr in var.bastion_ingress : {
      cidr_blocks = cidr
      rule        = "ssh-tcp"
    }
  ]

  ingress_with_self = [
    {
      rule = "all-all"
    },
  ]

  egress_with_cidr_blocks = [
    {
      rule = "all-all"
    }
  ]
}

module "security_group_db" {
  source  = "terraform-aws-modules/security-group/aws"
  version = "5.3.1"

  description        = "Security group for the database subnets"
  egress_cidr_blocks = ["0.0.0.0/0"]
  name               = "${var.name}-db"
  vpc_id             = module.vpc.vpc_id

  ingress_with_self = [
    {
      rule = "all-all"
    }
  ]

  egress_with_cidr_blocks = [
    {
      rule = "all-all"
    }
  ]
}

module "security_group_private" {
  source  = "terraform-aws-modules/security-group/aws"
  version = "5.3.1"

  description        = "Security group for the private subnets"
  egress_cidr_blocks = ["0.0.0.0/0"]
  name               = "${var.name}-private"
  vpc_id             = module.vpc.vpc_id

  ingress_with_self = [
    {
      rule = "all-all"
    }
  ]

  egress_with_cidr_blocks = [
    {
      rule = "all-all"
    }
  ]
}

# The application servers (private security group) may talk to PostgreSQL, and nothing else may.
resource "aws_vpc_security_group_ingress_rule" "db_allow_private" {
  description                  = "Allow the private subnets to reach PostgreSQL"
  from_port                    = 5432
  ip_protocol                  = "tcp"
  referenced_security_group_id = module.security_group_private.security_group_id
  security_group_id            = module.security_group_db.security_group_id
  to_port                      = 5432
}
