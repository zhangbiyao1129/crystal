#!/usr/bin/env ruby

require "minitest/autorun"

ROOT = File.expand_path("../..", __dir__)

class U028ScriptsContractTest < Minitest::Test
  SCRIPTS = %w[
    infra/backup/backup.sh
    infra/backup/restore-test.sh
    infra/observability/audit-log-retention.sh
    infra/observability/audit-log-retention-test.sh
    infra/observability/production-acceptance-test.sh
    infra/observability/fault-injection-test.sh
  ].freeze

  def test_required_scripts_are_deterministic_bash
    SCRIPTS.each do |relative_path|
      path = File.join(ROOT, relative_path)
      assert File.file?(path), "missing #{relative_path}"
      source = File.read(path)
      assert_match(/\A#!\/usr\/bin\/env bash\nset -euo pipefail\n/, source, relative_path)
      assert_match(/trap/, source, relative_path)
      refute_match(/echo\s+.*(?:PASSWORD|TOKEN|SECRET|IDENTITY|KEY)/i, source, relative_path)
    end
  end

  def test_production_compose_contains_isolated_api_worker_and_migration_services
    source = File.read(File.join(ROOT, "infra/compose/docker-compose.prod.yml"))
    %w[postgres migrate api worker caddy].each do |service|
      assert_match(/^  #{service}:/, source)
    end
    assert_match(/condition: service_completed_successfully/, source)
    assert_match(/readyz/, source)
  end
end
