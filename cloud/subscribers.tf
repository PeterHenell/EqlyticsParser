resource "google_pubsub_topic" "example" {
  name = "example-topic"
}

resource "google_pubsub_subscription" "streamlines" {
  name  = "streamlines-subscription"
  topic = google_pubsub_topic.rawlines.name

  ack_deadline_seconds = 20

  push_config {
    push_endpoint = "https://example.com/push"

    attributes = {
      x-goog-version = "v1"
    }
  }
}

resource "google_pubsub_subscription" "bqinsert" {
  provider = google-beta
  project  = "eqlogalytics"
  name     = "bqinsert-subscription"
  topic    = google_pubsub_topic.parsedjson.name

  bigquery_config {
    table = "${google_bigquery_table.test.project}:${google_bigquery_table.test.dataset_id}.${google_bigquery_table.test.table_id}"
    write_metadata = false
    drop_unknown_fields = false
  }

  depends_on = [google_project_iam_member.viewer, google_project_iam_member.editor]
}

data "google_project" "project" {
}

resource "google_project_iam_member" "viewer" {
  project = data.google_project.project.project_id
  role    = "roles/bigquery.metadataViewer"
  member  = "serviceAccount:service-${data.google_project.project.number}@gcp-sa-pubsub.iam.gserviceaccount.com"
}

resource "google_project_iam_member" "editor" {
  project = data.google_project.project.project_id
  role    = "roles/bigquery.dataEditor"
  member  = "serviceAccount:service-${data.google_project.project.number}@gcp-sa-pubsub.iam.gserviceaccount.com"
}

resource "google_bigquery_dataset" "landing" {
  dataset_id    = "landing"
  friendly_name = "landing"
  location      = "europe-west1"
}

resource "google_bigquery_table" "raw" {
  friendly_name       = "raw"
  deletion_protection = false
  table_id            = "raw"
  dataset_id          = google_bigquery_dataset.landing.dataset_id

  schema = <<EOF
[
  
    {
        "name": "ActingActor",
        "type": "STRING",
        "mode": "NULLABLE"
    },
    {
        "name": "Amount",
        "type": "INT64",
        "mode": "NULLABLE"
    },{
        "name": "Action",
        "type": "STRING",
        "mode": "NULLABLE"
    },{
        "name": "Type",
        "type": "STRING",
        "mode": "NULLABLE"
    },{
        "name": "ActionSequence",
        "type": "INT64",
        "mode": "NULLABLE"
    },{
        "name": "CombatId",
        "type": "STRING",
        "mode": "NULLABLE"
    },{
        "name": "EventOccuredAt",
        "type": "TIMESTAMP",
        "mode": "NULLABLE"
    },{
        "name": "Extra",
        "type": "STRING",
        "mode": "NULLABLE"
    },{
        "name": "ParseMatchType",
        "type": "STRING",
        "mode": "NULLABLE"
    },{
        "name": "Skill",
        "type": "STRING",
        "mode": "NULLABLE"
    },{
        "name": "TargetActor",
        "type": "STRING",
        "mode": "NULLABLE"
    },
    {
        "name": "UnrealizedAmount",
        "type": "INT64",
        "mode": "NULLABLE"
    },
    {
        "name": "What",
        "type": "STRING",
        "mode": "NULLABLE"
    }
]
EOF
}

resource "google_bigquery_table" "test" {
  deletion_protection = false
  table_id   = "example_table"
  dataset_id = google_bigquery_dataset.landing.dataset_id

  schema = <<EOF
[
  {
    "name": "data",
    "type": "STRING",
    "mode": "NULLABLE",
    "description": "The data"
  }
]
EOF
}