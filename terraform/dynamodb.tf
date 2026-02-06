resource "aws_dynamodb_table" "endpoints" {
  name         = "api-health-endpoints"
  billing_mode = "PAY_PER_REQUEST"
  hash_key     = "endpoint_id"

  attribute {
    name = "endpoint_id"
    type = "S"
  }
}
