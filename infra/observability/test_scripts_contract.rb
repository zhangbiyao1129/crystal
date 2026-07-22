#!/usr/bin/env ruby

require "minitest/autorun"
require "yaml"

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
    %w[postgres migrate api worker frontend caddy].each do |service|
      assert_match(/^  #{service}:/, source)
    end
    assert_match(/condition: service_completed_successfully/, source)
    assert_match(/readyz/, source)
  end

  def test_frontend_is_built_from_the_root_web_app
    compose = YAML.load_file(File.join(ROOT, "infra/compose/docker-compose.prod.yml"))
    frontend = compose.fetch("services").fetch("frontend")
    dockerignore = File.read(File.join(ROOT, ".dockerignore"))

    assert_equal "frontend.Dockerfile", frontend.fetch("build").fetch("dockerfile")
    assert_equal ["${AURA_FRONTEND_PORT:-3000}:3000"], frontend.fetch("ports")
    assert_equal "service_healthy", frontend.fetch("depends_on").fetch("api").fetch("condition")
    assert_equal "edge", frontend.fetch("networks").first
    refute_match(/^\.openai$/, dockerignore)
    refute_match(/^\*\*\/build$/, dockerignore)
  end

  def test_runtime_services_override_the_api_entrypoint
    compose = YAML.load_file(File.join(ROOT, "infra/compose/docker-compose.prod.yml"))
    services = compose.fetch("services")

    assert_equal ["/worker"], services.fetch("worker")["entrypoint"]
    refute services.fetch("worker").key?("command")

    assert_equal ["/bootstrap-admin"], services.fetch("bootstrap-admin")["entrypoint"]
    refute services.fetch("bootstrap-admin").key?("command")

    assert_equal ["/bootstrap-shipping-rate"], services.fetch("bootstrap-shipping-rate")["entrypoint"]
    refute services.fetch("bootstrap-shipping-rate").key?("command")

  end

  def test_migration_service_tracks_applied_versions_and_baselines_existing_schema
    compose = YAML.load_file(File.join(ROOT, "infra/compose/docker-compose.prod.yml"))
    migration_command = compose.fetch("services").fetch("migrate").fetch("command").join("\n")

    assert_includes migration_command, "schema_migrations"
    assert_includes migration_command, "BEGIN;"
    assert_includes migration_command, "COMMIT;"
    assert_includes migration_command, "ON CONFLICT (version) DO NOTHING"
    assert_includes migration_command, "native_acceptance_attestations"
  end

  def test_caddy_staging_exposes_http_and_https_sites
    caddyfile = File.read(File.join(ROOT, "infra/caddy/Caddyfile"))
    compose = File.read(File.join(ROOT, "infra/compose/docker-compose.prod.yml"))

    assert_includes caddyfile, "http://{$AURA_PUBLIC_HOSTNAME}"
    assert_includes caddyfile, "https://{$AURA_HTTPS_HOSTNAME}"
    assert_includes caddyfile, "tls internal"
    assert_includes compose, "AURA_HTTPS_HOSTNAME: ${AURA_HTTPS_HOSTNAME:-:443}"
  end
end
