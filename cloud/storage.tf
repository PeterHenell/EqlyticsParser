resource "google_storage_bucket" "function_bucket" {
  name     = "eqlogalytics-code"
  location = "europe-west1"
}

resource "google_storage_bucket" "rawlogs" {
  name          = "eqlograw"
  location      = "europe-west1"
  storage_class = "STANDARD"
}
