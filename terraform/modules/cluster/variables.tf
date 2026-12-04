variable "capacity_providers" {
  description = "The groups of EC2 instances that run the tasks, keyed by name."
  type = map(object({
    instance_type = string
    market_type   = string # "spot" for Spot instances, anything else for on-demand
  }))
  default = {}
}

variable "name" {
  description = "Name of the ECS cluster. It is also used to name the load balancer, roles and key pair."
  type        = string
}

variable "security_groups" {
  description = "Security groups for the load balancer and the instances."
  type        = list(string)
}

variable "subnets" {
  description = "Private subnets for the instances and the internal load balancer."
  type        = list(string)
}

variable "vpc_id" {
  description = "ID of the VPC."
  type        = string
}
