variable "availability_zones" {
  description = "Availability Zones to spread the subnets over."
  type        = list(string)
}

variable "bastion_ingress" {
  description = "CIDR blocks that may SSH to the bastion host."
  type        = list(string)
  default     = []
}

variable "cidr" {
  description = "CIDR block of the VPC."
  type        = string
}

variable "name" {
  description = "Name of the network."
  type        = string
}
