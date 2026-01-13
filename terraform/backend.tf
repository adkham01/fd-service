terraform {
  backend "s3" {
    bucket = "adxam-fd-service"
    key    = "terraform.tfstate"
    region = "us-east-1"
  }
}