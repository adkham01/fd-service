variable "capacity_provider" {
  description = "Name of the ECS capacity provider that runs the tasks."
  type        = string
}

variable "cluster_id" {
  description = "ARN of the ECS cluster."
  type        = string
}

variable "cluster_name" {
  description = "Name of the ECS cluster. It prefixes the names of everything this module creates."
  type        = string
}

variable "config" {
  description = "Plain environment variables for the container."
  type        = map(string)
  default     = {}
}

variable "cpu" {
  description = "CPU units reserved for the container (1024 is one vCPU)."
  type        = number
  default     = 256
}

variable "health_check_path" {
  description = "Path that the load balancer requests to check that the container is healthy."
  type        = string
  default     = "/"
}

variable "image_registry" {
  description = "Registry host that holds the image."
  type        = string
  default     = "public.ecr.aws"
}

variable "image_repository" {
  description = "Repository name of the image."
  type        = string
  default     = "nginx/nginx"
}

variable "image_tag" {
  description = "Tag of the image to run."
  type        = string
  default     = "alpine"
}

variable "listener_arn" {
  description = "Load balancer listener that gets a rule for this service."
  type        = string
}

variable "log_retention" {
  description = "Days to keep the container's logs."
  type        = number
  default     = 7
}

variable "memory" {
  description = "Memory in MiB for the container."
  type        = number
  default     = 512
}

variable "name" {
  description = "Name of the service and its container."
  type        = string
}

variable "paths" {
  description = "URL path patterns that the load balancer sends to this service."
  type        = list(string)
}

variable "port" {
  description = "Port that the container listens on."
  type        = number
  default     = 80
}

variable "secrets" {
  description = "Names of environment variables that hold secrets. Each becomes an SSM parameter, filled in by hand."
  type        = list(string)
  default     = []
}

variable "vpc_id" {
  description = "ID of the VPC."
  type        = string
}
