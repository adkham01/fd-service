# The container registry that CI pushes images to and ECS pulls them from.
resource "aws_ecr_repository" "goals_hub" {
  name                 = "goals-hub"
  image_tag_mutability = "MUTABLE" # CI moves the environment tags, such as "staging", to new images
  force_delete         = true      # lets `terraform destroy` remove a repository that still holds images

  image_scanning_configuration {
    scan_on_push = true
  }
}

resource "aws_ecr_lifecycle_policy" "goals_hub" {
  repository = aws_ecr_repository.goals_hub.name

  policy = jsonencode({
    rules = [
      {
        rulePriority = 1
        description  = "Keep the 30 newest images"
        selection = {
          tagStatus   = "any"
          countType   = "imageCountMoreThan"
          countNumber = 30
        }
        action = { type = "expire" }
      },
    ]
  })
}
