# The state lives in S3 with native locking. The bucket must exist before the first
# `terraform init`; see README.md. To use another bucket without editing this file, run
#   terraform init -backend-config="bucket=<your bucket>"
terraform {
  backend "s3" {
    bucket       = "adxam-fd-service"
    key          = "terraform.tfstate"
    region       = "us-east-1"
    encrypt      = true
    use_lockfile = true
  }
}
