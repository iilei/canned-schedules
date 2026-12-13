# Used by mise run aws:live only: tag everything with the run's id, so a sweep finds what a failed teardown left.
provider "aws" {
  default_tags {
    tags = { canned-schedules-test-id = var.test_id }
  }
}
