#!/usr/bin/env ruby

require "minitest/autorun"
require "yaml"

ROOT = File.expand_path("..", __dir__)

class U029ContractTest < Minitest::Test
  def test_ci_workflow_and_validators_exist
    %w[
      .github/workflows/ci.yml
      scripts/validate-ci-workflow.sh
      scripts/validate-runbooks.sh
      scripts/run-integration-tests.sh
      scripts/authorization-audit.sh
    ].each do |relative_path|
      assert File.file?(File.join(ROOT, relative_path)), "missing #{relative_path}"
    end
  end

  def test_ci_workflow_declares_required_jobs
    workflow = YAML.load_file(File.join(ROOT, ".github/workflows/ci.yml"))
    jobs = workflow.fetch("jobs")
    %w[validate backend web].each do |job|
      assert jobs.key?(job), "missing CI job #{job}"
    end
  end

  def test_runbooks_have_required_sections
    required = {
      "deploy.md" => %w[目标 前置条件 发布步骤 验证],
      "rollback.md" => %w[触发条件 回滚步骤 验证],
      "restore.md" => %w[触发条件 恢复步骤 验证],
      "incident.md" => %w[分级 排查 升级 复盘],
    }
    required.each do |filename, headings|
      source = File.read(File.join(ROOT, "docs/runbooks", filename))
      headings.each { |heading| assert_includes source, heading, filename }
    end
  end
end
