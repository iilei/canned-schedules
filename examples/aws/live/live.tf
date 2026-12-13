# Used by mise run aws:live only: the run's id, on every resource that takes tags.
variable "test_id" {
  description = "The run's id, also the prefix of every name."
  type        = string
}

output "recorder_queue" {
  description = "The queue the recorder writes every call to."
  value       = aws_sqs_queue.recorder.url
}

output "recorder_url" {
  description = "The recorder's endpoint, to check that it refuses calls without the key."
  value       = local.redirect_endpoint
}
