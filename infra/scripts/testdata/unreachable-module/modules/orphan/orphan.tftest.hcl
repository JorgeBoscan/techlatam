run "sentinel_echoes_input" {
  command = plan

  assert {
    condition     = output.sentinel_value == "orphan-fixture"
    error_message = "orphan module must echo its input value unchanged."
  }
}
