terraform {
  required_providers {
    google = {
      source  = "hashicorp/google"
      version = ">= 4.0.0"
    }

    google-beta = {
      source  = "hashicorp/google-beta"
      version = ">= 4.32.0"
    }
  }
}

provider "google" {

  project = "eqlogalytics"
  region  = "europe-west1"
  zone    = "europe-west1-c"
}

