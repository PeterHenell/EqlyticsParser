data "archive_file" "source" {
  type        = "zip"
  source_dir  = "./filesplitter"
  output_path = "/tmp/function.zip"
}

# Add source code zip to the Cloud Function's bucket
resource "google_storage_bucket_object" "zip" {
  source       = data.archive_file.source.output_path
  content_type = "application/zip"

  # Append to the MD5 checksum of the files's content
  # to force the zip to be updated as soon as a change occurs
  name   = "src-${data.archive_file.source.output_md5}.zip"
  bucket = google_storage_bucket.function_bucket.name
}


resource "google_cloudfunctions_function" "newfiletriggerfunction" {
  name        = "newfiletriggerfunction"
  description = "Trigger for new files in rawlog bucket"
  runtime     = "python39"

  available_memory_mb = 128

  # Must match the function name in the cloud function `main.py` source code
  entry_point = "streaming"

  source_archive_bucket = google_storage_bucket.function_bucket.name
  source_archive_object = google_storage_bucket_object.zip.name

  event_trigger {
    event_type = "google.storage.object.finalize"
    resource   = google_storage_bucket.rawlogs.name
  }
}