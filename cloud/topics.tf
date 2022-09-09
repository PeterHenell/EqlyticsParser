
resource "google_pubsub_topic" "rawlines" {
  name = "rawlines-topic"


  message_storage_policy {
    allowed_persistence_regions = [
      "europe-west1",
    ]
  }
}

resource "google_pubsub_topic" "parsedjson" {
  name = "parsedjson-topic"

  message_storage_policy {
    allowed_persistence_regions = [
      "europe-west1",
    ]
  }
}