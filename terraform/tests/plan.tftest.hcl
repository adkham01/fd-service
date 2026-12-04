# Plans the whole configuration against a mocked AWS provider. It needs no credentials and
# creates nothing, but it evaluates every expression and wires up every module, so a wrong
# reference, index or JSON decode fails here instead of during a real apply.
#
#   terraform init -backend=false && terraform test

mock_provider "aws" {
  mock_data "aws_availability_zones" {
    defaults = {
      names = ["us-east-1a", "us-east-1b", "us-east-1c", "us-east-1d"]
    }
  }

  mock_data "aws_caller_identity" {
    defaults = {
      account_id = "123456789012"
    }
  }

  mock_data "aws_region" {
    defaults = {
      name   = "us-east-1"
      region = "us-east-1"
    }
  }

  mock_data "aws_ssm_parameter" {
    defaults = {
      insecure_value = "{\"image_id\":\"ami-0123456789abcdef0\"}"
      value          = "{\"image_id\":\"ami-0123456789abcdef0\"}"
    }
  }

  mock_data "aws_iam_policy_document" {
    defaults = {
      json = "{\"Version\":\"2012-10-17\",\"Statement\":[]}"
    }
  }

  mock_data "aws_partition" {
    defaults = {
      partition  = "aws"
      dns_suffix = "amazonaws.com"
    }
  }
}

mock_provider "random" {}

mock_provider "tls" {}

variables {
  bastion_ingress = ["203.0.113.7/32"]
}

run "plan_staging" {
  command = plan

  assert {
    condition     = aws_ecr_repository.goals_hub.name == "goals-hub"
    error_message = "The container registry should be named goals-hub."
  }

  assert {
    condition     = output.container_name == "goals-hub"
    error_message = "The container name is part of the deploy script's contract."
  }

  assert {
    condition     = aws_ecr_repository.goals_hub.image_scanning_configuration[0].scan_on_push
    error_message = "Images should be scanned when they are pushed."
  }
}
