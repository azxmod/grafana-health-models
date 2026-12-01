terraform {
  required_version = ">= 1.6.0"

  # Remote state in a storage account: terraform init -backend-config=backend.hcl
  backend "azurerm" {}

  required_providers {
    azapi = {
      source  = "Azure/azapi"
      version = "~> 2.0"
    }
    random = {
      source  = "hashicorp/random"
      version = "~> 3.0"
    }
  }
}

# Uses the az CLI login. subscription_id defaults to the az CLI's current subscription.
provider "azapi" {
  subscription_id = var.subscription_id
}
