terraform {
  # Partial config: bucket is supplied at init time via -backend-config so the
  # name stays out of this public repo. See README for setup.
  backend "s3" {
    key          = "mailbox/dev/terraform.tfstate"
    region       = "us-west-2"
    encrypt      = true
    use_lockfile = true
  }

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "6.75.0"
    }
  }

  # The S3 backend's use_lockfile needs OpenTofu 1.10. CI pins the exact
  # version in the OpenTofu workflow.
  required_version = ">= 1.10"
}
