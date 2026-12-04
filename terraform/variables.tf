variable "region" {
  description = "AWS region for every resource. The state bucket in backend.tf is in us-east-1."
  type        = string
  default     = "us-east-1"
}

variable "bastion_ingress" {
  description = "CIDR blocks that may SSH to the bastion host, such as [\"203.0.113.7/32\"]. Empty means nobody can."
  type        = list(string)
  default     = []
}
