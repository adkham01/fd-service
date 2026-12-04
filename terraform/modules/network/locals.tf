locals {
  # Extra address bits for each kind of subnet: a /16 VPC plus 6 bits gives /22 subnets for the
  # databases, plus 3 bits gives /19 private subnets, plus 5 bits gives /21 public subnets.
  subnets = {
    database = 6
    private  = 3
    public   = 5
  }
}
