# Each secret is an SSM SecureString parameter, created with a placeholder. The real value is
# set by hand (see terraform/README.md) and Terraform never overwrites it afterwards.
module "parameter_secure" {
  for_each = toset(var.secrets)

  source  = "terraform-aws-modules/ssm-parameter/aws"
  version = "1.1.2"

  ignore_value_changes = true
  name                 = "/${var.cluster_name}/service/${lower(replace(each.key, "_", "-"))}"
  secure_type          = true
  value                = "example"
}

resource "aws_cloudwatch_log_group" "this" {
  name              = local.fullname
  retention_in_days = var.log_retention
}

# The execution role is what ECS uses to start the task: pull the image, read the secrets and
# write the logs. The task role is what the application itself runs as; it needs no permissions.
resource "aws_iam_role" "execution" {
  assume_role_policy = data.aws_iam_policy_document.execution_assume_role.json
  name               = "${local.fullname}-execution"
}

resource "aws_iam_policy" "execution_policy" {
  count = length(var.secrets) > 0 ? 1 : 0

  name   = "${local.fullname}-execution"
  policy = data.aws_iam_policy_document.execution_policy.json
}

resource "aws_iam_role_policy_attachment" "execution_policy" {
  count = length(var.secrets) > 0 ? 1 : 0

  role       = aws_iam_role.execution.name
  policy_arn = aws_iam_policy.execution_policy[0].arn
}

resource "aws_iam_role_policy_attachment" "execution_ecr" {
  policy_arn = "arn:aws:iam::aws:policy/AmazonEC2ContainerRegistryReadOnly"
  role       = aws_iam_role.execution.name
}

resource "aws_iam_role" "task" {
  assume_role_policy = data.aws_iam_policy_document.task_assume_role.json
  name               = "${local.fullname}-task"
}

resource "aws_ecs_task_definition" "this" {
  execution_role_arn       = aws_iam_role.execution.arn
  family                   = local.fullname
  network_mode             = "bridge"
  requires_compatibilities = ["EC2"]
  task_role_arn            = aws_iam_role.task.arn

  container_definitions = jsonencode([
    {
      cpu                    = var.cpu
      essential              = true
      image                  = "${var.image_registry}/${var.image_repository}:${var.image_tag}"
      memory                 = var.memory
      name                   = var.name
      portMappings           = [{ containerPort = var.port, protocol = "tcp" }]
      readonlyRootFilesystem = true

      environment = [
        for item_name, item in var.config : {
          name  = upper(replace(item_name, "-", "_"))
          value = item
        }
      ]

      secrets = [
        for item in var.secrets : {
          name      = upper(replace(item, "-", "_"))
          valueFrom = module.parameter_secure[item].ssm_parameter_arn
        }
      ]

      logConfiguration = {
        logDriver = "awslogs"
        options = {
          "awslogs-group"         = aws_cloudwatch_log_group.this.name
          "awslogs-region"        = data.aws_region.this.region
          "awslogs-stream-prefix" = "svc"
        }
      }
    },
  ])
}

resource "aws_iam_role" "service" {
  assume_role_policy = data.aws_iam_policy_document.service_assume_role.json
  name               = "${local.fullname}-service"
}

resource "aws_iam_role_policy_attachment" "service" {
  policy_arn = "arn:aws:iam::aws:policy/service-role/AmazonEC2ContainerServiceRole"
  role       = aws_iam_role.service.name
}

resource "aws_lb_target_group" "service" {
  deregistration_delay              = 60
  load_balancing_cross_zone_enabled = true
  port                              = var.port
  protocol                          = "HTTP"
  vpc_id                            = var.vpc_id

  # The application's /healthz answers 200 only when it can reach the database.
  health_check {
    healthy_threshold   = 2
    interval            = 30
    matcher             = "200"
    path                = var.health_check_path
    timeout             = 5
    unhealthy_threshold = 3
  }
}

resource "aws_lb_listener_rule" "service" {
  listener_arn = var.listener_arn

  action {
    target_group_arn = aws_lb_target_group.service.arn
    type             = "forward"
  }

  condition {
    path_pattern {
      values = var.paths
    }
  }
}

resource "aws_ecs_service" "this" {
  cluster                           = var.cluster_id
  desired_count                     = 1
  health_check_grace_period_seconds = 30
  iam_role                          = aws_iam_role.service.arn
  name                              = local.fullname
  task_definition                   = aws_ecs_task_definition.this.arn

  capacity_provider_strategy {
    base              = 1
    capacity_provider = var.capacity_provider
    weight            = 100
  }

  load_balancer {
    container_name   = var.name
    container_port   = var.port
    target_group_arn = aws_lb_target_group.service.arn
  }

  depends_on = [
    aws_iam_role_policy_attachment.service,
    aws_lb_listener_rule.service,
  ]
}
