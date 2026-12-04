variable "name" {
  description = "Name of the database instance and prefix of its SSM parameters."
  type        = string
}

variable "security_groups" {
  description = "Security groups to attach to the database."
  type        = list(string)
}

variable "vpc_name" {
  description = "Name of the VPC. The VPC module names its database subnet group after it."
  type        = string
}
