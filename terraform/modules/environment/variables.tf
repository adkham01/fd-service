variable "bastion_ingress" {
  description = "CIDR blocks that may SSH to the bastion host."
  type        = list(string)
  default     = []
}

variable "image_repository" {
  description = "Name of the ECR repository that holds the application image."
  type        = string
}

variable "name" {
  description = "Name of the cloud environment, such as staging. It is also the image tag the service runs."
  type        = string
}
