locals {
  availability_zones = slice(data.aws_availability_zones.available.names, 0, 3)
  container_name     = "goals-hub"
  port               = 8080
}

module "network" {
  source = "../network"

  availability_zones = local.availability_zones
  bastion_ingress    = var.bastion_ingress
  cidr               = "10.0.0.0/16"
  name               = var.name
}

module "database" {
  source = "../database"

  name            = var.name
  security_groups = [module.network.database_security_group]
  vpc_name        = module.network.vpc_name
}

module "cluster" {
  source = "../cluster"

  name            = var.name
  security_groups = [module.network.private_security_group]
  subnets         = module.network.private_subnets
  vpc_id          = module.network.vpc_id

  capacity_providers = {
    "spot" = {
      instance_type = "t3a.medium"
      market_type   = "spot"
    }
  }
}

module "service" {
  source = "../service"

  capacity_provider = module.cluster.capacity_provider_names["spot"]
  cluster_id        = module.cluster.cluster_arn
  cluster_name      = var.name
  health_check_path = "/healthz"
  image_registry    = "${data.aws_caller_identity.this.account_id}.dkr.ecr.${data.aws_region.this.region}.amazonaws.com"
  image_repository  = var.image_repository
  image_tag         = var.name
  listener_arn      = module.cluster.listener_arn
  name              = local.container_name
  paths             = ["/*"]
  port              = local.port
  vpc_id            = module.network.vpc_id

  config = {
    GOOGLE_REDIRECT_URL = "https://${module.cluster.distribution_domain}/auth/google/callback"
    LOG_FORMAT          = "json"
    PORT                = tostring(local.port)
  }

  # Created empty in SSM Parameter Store under /<environment>/service/<name>: set the real values
  # once, as described in terraform/README.md. Terraform never overwrites them afterwards.
  secrets = [
    "GOOGLE_CLIENT_ID",
    "GOOGLE_CLIENT_SECRET",
    "POSTGRES_URL",
    "SESSION_SECRET",
  ]

  # The capacity provider must be attached to the cluster before a service can use it.
  depends_on = [module.cluster]
}
