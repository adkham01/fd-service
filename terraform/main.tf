module "staging" {
  source = "./modules/environment"

  bastion_ingress  = var.bastion_ingress
  image_repository = aws_ecr_repository.goals_hub.name
  name             = "staging"
}
