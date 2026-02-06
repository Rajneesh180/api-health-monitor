resource "aws_sqs_queue" "jobs" {
  name = "api-health-jobs"
}
