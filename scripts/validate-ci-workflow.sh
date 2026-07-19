#!/usr/bin/env bash
set -euo pipefail

if [[ $# -ne 1 ]]; then
  printf 'usage: %s <workflow-file>\n' "$0" >&2
  exit 64
fi

workflow="$1"
[[ -f "$workflow" ]] || {
  printf 'workflow not found: %s\n' "$workflow" >&2
  exit 64
}

ruby -ryaml -e '
  path = ARGV.fetch(0)
  workflow = YAML.load_file(path)
  jobs = workflow.fetch("jobs")
  required_jobs = %w[validate backend web mobile]
  missing_jobs = required_jobs.reject { |name| jobs.key?(name) }
  abort("missing jobs: #{missing_jobs.join(",")}") unless missing_jobs.empty?

  source = File.read(path)
  required_commands = [
    "git diff --check",
    "scripts/validate-runbooks.sh",
    "scripts/authorization-audit.sh",
    "ruby infra/backup/test_backup_script.rb",
    "ruby infra/observability/test_scripts_contract.rb",
    "go test ./... -count=1",
    "go vet ./...",
    "scripts/run-integration-tests.sh",
    "npm test",
    "npm run lint",
  ]
  missing_commands = required_commands.reject { |command| source.include?(command) }
  abort("missing commands: #{missing_commands.join(",")}") unless missing_commands.empty?
  abort("pull_request_target is forbidden") if source.include?("pull_request_target")
  abort("workflow must use read-only contents permission") unless source.include?("contents: read")
  puts "CI workflow valid"
' "$workflow"
