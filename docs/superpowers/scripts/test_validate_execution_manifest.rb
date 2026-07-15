require "digest"
require "fileutils"
require "json"
require "minitest/autorun"
require "open3"
require "tmpdir"
require "yaml"

class ValidateExecutionManifestTest < Minitest::Test
  SCRIPT = File.expand_path("validate-yaml-unique-keys.rb", __dir__)

  def test_rejects_duplicate_yaml_key
    Dir.mktmpdir do |dir|
      path = File.join(dir, "duplicate.yaml")
      File.write(path, "root:\n  value: 1\n  value: 2\n")
      _out, _err, status = Open3.capture3("ruby", SCRIPT, path)
      refute status.success?
    end
  end

  def test_accepts_openapi_contract
    path = File.expand_path("../contracts/openapi.yaml", __dir__)
    _out, _err, status = Open3.capture3("ruby", SCRIPT, path)
    assert status.success?
  end

  def test_validator_enforces_active_phase_consistency
    source = File.read(File.expand_path("validate-execution-manifest.rb", __dir__))
    assert_includes source, "is active while phase"
    assert_includes source, "active unit belongs to another phase"
    refute_includes source, "without exactly one active execution unit"
  end
end

class WhitelistMatchingTest < Minitest::Test
  def test_file_entries_do_not_match_sibling_prefixes
    allowed = ["backend/foo.go"]
    assert_equal ["backend/foo.go.bak"], ["backend/foo.go.bak"].reject { |file| allowed.any? { |entry| file == entry || (entry.end_with?("/") && file.start_with?(entry)) } }
  end

  def test_directory_entries_match_children
    allowed = ["backend/internal/"]
    assert_empty ["backend/internal/foo.go"].reject { |file| allowed.any? { |entry| file == entry || (entry.end_with?("/") && file.start_with?(entry)) } }
  end
end

class ExecutionContractCoverageTest < Minitest::Test
  ROOT = File.expand_path("..", __dir__)

  def test_specification_assigns_delivery_critical_behaviors_to_execution_units
    openapi = File.read(File.join(ROOT, "contracts/openapi.yaml"))
    units = File.read(File.join(ROOT, "execution-units.yaml"))
    schema = File.read(File.join(ROOT, "contracts/schema-contract.sql"))
    observability = File.read(File.join(ROOT, "observability.md"))
    template = File.read(File.join(ROOT, "templates/evidence.md"))

    assert_includes openapi, "paid, in_production, shipped, delivered"
    assert_includes units, "RefundRejectsNonRefundableStates"
    assert_includes units, "ExpiryWorkerRunsEveryMinute"
    assert_includes units, "backend/cmd/worker/main.go"
    assert_includes units, "ValidJWTCreatesLocalUser|RepeatedJWTDoesNotDuplicateUser|ConcurrentFirstLogin"
    assert_includes schema, "audit_snapshot_is_safe"
    assert_includes observability, "90 天"
    assert_includes template, "当前 execution unit 的 `evidence`"
    assert_includes units, "AuditLogRedactsSensitiveFields"
    assert_includes units, "OrderNativeAssociationMismatchReturns403"
    assert_includes units, "audit-log-retention.sh"
    assert_includes units, "production-acceptance-test.sh"
    assert_includes units, "RefundSubmittedReconciliation"
    assert_includes schema, "inventory_mode inventory_mode NOT NULL"
    assert_includes schema, "stone_id bigint NOT NULL REFERENCES stones(id)"
    assert_includes schema, "is_uuid_v7"
    assert_includes units, "UUIDv4PublicIDRejected"
    assert_includes units, "RefundReconciliationWorkerRunsEveryMinute"
  end
end

class EvidenceReplayGateTest < Minitest::Test
  def test_validator_requires_machine_result_and_replays_green_command
    source = File.read(File.expand_path("validate-execution-manifest.rb", __dir__))

    assert_includes source, "validate_green_result!"
    assert_includes source, "docs/evidence/results"
    assert_includes source, "tested_commit"
    assert_includes source, "execution validation requires a clean worktree"
    assert_includes source, "current branch does not match"
    assert_includes source, "changes product files after implementation commit"
    assert_includes source, "replay_green_at_commit!"
    assert_includes source, 'worktree", "add", "--detach"'
    assert_includes source, "evidence commit must keep unit active"
  end
end

class ManifestValidatorBehaviorTest < Minitest::Test
  VALIDATOR = File.expand_path("validate-execution-manifest.rb", __dir__)
  UNIQUE_KEYS = File.expand_path("validate-yaml-unique-keys.rb", __dir__)

  def with_fixture
    Dir.mktmpdir do |dir|
      FileUtils.mkdir_p(File.join(dir, "docs/superpowers/scripts"))
      FileUtils.mkdir_p(File.join(dir, "docs/superpowers/contracts"))
      FileUtils.cp(VALIDATOR, File.join(dir, "docs/superpowers/scripts/validate-execution-manifest.rb"))
      fixture_validator = File.join(dir, "docs/superpowers/scripts/validate-execution-manifest.rb")
      source = File.read(fixture_validator)
      source.sub!(/required_release_gate_sources = \{.*?^\}/m, 'required_release_gate_sources = { "all_tasks_complete" => [] }')
      File.write(fixture_validator, source)
      FileUtils.cp(UNIQUE_KEYS, File.join(dir, "docs/superpowers/scripts/validate-yaml-unique-keys.rb"))
      FileUtils.mkdir_p(File.join(dir, "docs/superpowers/plans"))
      File.write(File.join(dir, "docs/superpowers/plans/fixture.md"), "### 阶段 T00：fixture\n")
      File.write(File.join(dir, "docs/superpowers/contracts/openapi.yaml"), "openapi: 3.1.0\ninfo: {title: fixture, version: 1.0.0}\npaths: {}\n")
      unit = { "id" => "U001", "phase" => "T00", "depends_on" => [], "status" => "planned", "files" => ["fixture.txt"], "red_files" => ["red-test.txt"], "red" => "fixture fails", "red_command" => "test -f fixture.txt || { echo fixture missing; exit 1; }", "implement" => "write fixture", "green" => "test -f fixture.txt", "evidence" => ["fixture_evidence"] }
      File.write(File.join(dir, "docs/superpowers/execution-units.yaml"), { "units" => [unit] }.to_yaml)
      task = { "id" => "T00", "title" => "fixture", "status" => "planned", "depends_on" => [], "plan_section" => "阶段 T00：fixture", "required_evidence" => ["fixture_evidence"], "evidence_from_units" => { "fixture_evidence" => "U001" } }
      manifest = { "branch_prefix" => "feature/aura-product", "plan" => "docs/superpowers/plans/fixture.md", "tasks" => [task], "release_gate" => { "all_tasks_complete" => [] } }
      File.write(File.join(dir, "docs/superpowers/agent-execution-manifest.yaml"), manifest.to_yaml)
      system("git", "-C", dir, "init", "-q")
      system("git", "-C", dir, "config", "user.email", "fixture@example.invalid")
      system("git", "-C", dir, "config", "user.name", "Fixture")
      system("git", "-C", dir, "add", ".")
      system("git", "-C", dir, "commit", "-qm", "baseline")
      yield dir
    end
  end

  def run_validator(dir, release: false, base: "HEAD", env: {})
    command = ["ruby", File.join(dir, "docs/superpowers/scripts/validate-execution-manifest.rb"), File.join(dir, "docs/superpowers/agent-execution-manifest.yaml")]
    command << "--release" if release
    Open3.capture3({ "AURA_VALIDATION_BASE" => base }.merge(env), *command, chdir: dir)
  end

  def activate_fixture(dir)
    ledger_path = File.join(dir, "docs/superpowers/execution-units.yaml")
    ledger = YAML.load_file(ledger_path)
    ledger["units"][0]["status"] = "active"
    ledger["units"][0]["active_from_commit"] = `git -C #{dir} rev-parse HEAD`.strip
    File.write(ledger_path, ledger.to_yaml)
    manifest_path = File.join(dir, "docs/superpowers/agent-execution-manifest.yaml")
    manifest = YAML.load_file(manifest_path)
    manifest["tasks"][0]["status"] = "active"
    File.write(manifest_path, manifest.to_yaml)
  end

  def test_planned_fixture_passes_real_validator
    with_fixture { |dir| assert run_validator(dir).last.success? }
  end

  def test_active_fixture_rejects_wrong_branch
    with_fixture do |dir|
      activate_fixture(dir)
      _out, err, status = run_validator(dir)
      refute status.success?
      assert_includes err, "current branch does not match"
    end
  end

  def commit_all(dir, message)
    system("git", "-C", dir, "add", ".")
    system("git", "-C", dir, "commit", "-qm", message)
    `git -C #{dir} rev-parse HEAD`.strip
  end

  def build_complete_release_fixture(dir, evidence_product_change: false)
    system("git", "-C", dir, "branch", "-m", "feature/aura-product-fixture")
    activate_fixture(dir)
    validation_base = commit_all(dir, "activate")

    File.write(File.join(dir, "red-test.txt"), "failing test marker")
    ledger_path = File.join(dir, "docs/superpowers/execution-units.yaml")
    ledger = YAML.load_file(ledger_path)
    ledger["units"][0]["red_commit"] = "PENDING"
    File.write(ledger_path, ledger.to_yaml)
    red_commit = commit_all(dir, "red test")

    File.write(File.join(dir, "fixture.txt"), "implemented")
    implementation = commit_all(dir, "implementation")

    FileUtils.mkdir_p(File.join(dir, "docs/evidence/results"))
    evidence = <<~MD
      ## Red
      退出码：1
      ## Green 与回归
      退出码：0
      ## 独立复核
      复核者：reviewer@example.invalid
      结论：PASS
      - [x] fixture_evidence
    MD
    File.write(File.join(dir, "docs/evidence/U001.md"), evidence)
    File.write(File.join(dir, "fixture.txt"), "changed during evidence") if evidence_product_change
    green_command = "test -f fixture.txt"
    File.write(File.join(dir, "docs/evidence/results/U001.json"), JSON.generate({ unit_id: "U001", red_command: "test -f fixture.txt || { echo fixture missing; exit 1; }", red_exit_code: 1, red_assertion: "fixture missing", green_command: green_command, command_sha256: Digest::SHA256.hexdigest(green_command), tested_commit: implementation, exit_code: 0, executed_at_utc: "2026-07-15T00:00:00Z", executor_id: "fixture@example.invalid", reviewer_id: "reviewer@example.invalid", reviewer_command: green_command, reviewer_result: "PASS", reviewer_commit: implementation }))
    ledger_path = File.join(dir, "docs/superpowers/execution-units.yaml")
    ledger = YAML.load_file(ledger_path)
    ledger["units"][0]["red_commit"] = red_commit
    ledger["units"][0]["implementation_commit"] = implementation
    ledger["units"][0]["evidence_commit"] = "PENDING"
    File.write(ledger_path, ledger.to_yaml)
    system("git", "-C", dir, "add", ".")
    system({ "GIT_AUTHOR_NAME" => "Reviewer", "GIT_AUTHOR_EMAIL" => "reviewer@example.invalid", "GIT_COMMITTER_NAME" => "Reviewer", "GIT_COMMITTER_EMAIL" => "reviewer@example.invalid" }, "git", "-C", dir, "commit", "-qm", "independent review")
    review_commit = `git -C #{dir} rev-parse HEAD`.strip
    result_path = File.join(dir, "docs/evidence/results/U001.json")
    result = JSON.parse(File.read(result_path))
    result["reviewer_commit"] = review_commit
    File.write(result_path, JSON.generate(result))
    evidence_commit = commit_all(dir, "evidence anchor")
    ledger = YAML.load_file(ledger_path)
    ledger["units"][0]["evidence_commit"] = evidence_commit
    ledger["units"][0]["status"] = "complete"
    File.write(ledger_path, ledger.to_yaml)
    manifest_path = File.join(dir, "docs/superpowers/agent-execution-manifest.yaml")
    manifest = YAML.load_file(manifest_path)
    manifest["tasks"][0]["status"] = "complete"
    manifest["release_gate"] = { "all_tasks_complete" => [] }
    File.write(manifest_path, manifest.to_yaml)
    File.write(File.join(dir, "docs/evidence/T00.md"), evidence + "fixture_evidence source U001\n")
    attestation_commit = commit_all(dir, "completion attestation")
    { validation_base: validation_base, implementation: implementation, evidence_commit: evidence_commit, attestation_commit: attestation_commit }
  end

  def test_complete_release_fixture_passes_real_validator
    with_fixture do |dir|
      fixture = build_complete_release_fixture(dir)
      before_worktrees = `git -C #{dir} worktree list --porcelain`
      out, err, status = run_validator(dir, release: true, base: fixture.fetch(:validation_base))
      after_worktrees = `git -C #{dir} worktree list --porcelain`
      assert status.success?, "stdout: #{out}\nstderr: #{err}"
      assert_equal before_worktrees, after_worktrees
    end
  end

  def test_release_rejects_replaced_required_gate_sources
    with_fixture do |dir|
      fixture = build_complete_release_fixture(dir)
      manifest_path = File.join(dir, "docs/superpowers/agent-execution-manifest.yaml")
      manifest = YAML.load_file(manifest_path)
      manifest["release_gate"] = { "all_tasks_complete" => [], "replacement" => ["U001:fixture_evidence"] }
      File.write(manifest_path, manifest.to_yaml)
      commit_all(dir, "replace required release sources")
      _out, err, status = run_validator(dir, release: true, base: fixture.fetch(:validation_base))
      refute status.success?
      assert_includes err, "release gate evidence sources differ from required contract"
    end
  end

  def test_complete_release_fixture_rejects_side_branch_attestation
    with_fixture do |dir|
      fixture = build_complete_release_fixture(dir)
      system("git", "-C", dir, "branch", "attestation-side", fixture.fetch(:attestation_commit))
      system("git", "-C", dir, "reset", "--soft", fixture.fetch(:evidence_commit))
      system("git", "-C", dir, "restore", "--staged", ".")
      system("git", "-C", dir, "restore", ".")
      File.write(File.join(dir, "outside.txt"), "mainline product change")
      commit_all(dir, "mainline product change")
      system("git", "-C", dir, "merge", "--no-ff", "attestation-side", "-m", "merge side attestation")
      _out, err, status = run_validator(dir, release: true, base: fixture.fetch(:validation_base))
      refute status.success?
      assert_includes err, "completion attestation changes non-state files"
    end
  end

  def test_complete_release_fixture_rejects_product_change_after_implementation
    with_fixture do |dir|
      fixture = build_complete_release_fixture(dir, evidence_product_change: true)
      _out, err, status = run_validator(dir, release: true, base: fixture.fetch(:validation_base))
      refute status.success?
      assert_includes err, "changes product files after implementation commit"
    end
  end

  def test_complete_release_fixture_rejects_implementation_before_activation
    with_fixture do |dir|
      fixture = build_complete_release_fixture(dir)
      ledger_path = File.join(dir, "docs/superpowers/execution-units.yaml")
      ledger = YAML.load_file(ledger_path)
      unrelated_tree = `git -C #{dir} rev-parse #{fixture.fetch(:validation_base)}^{tree}`.strip
      unrelated_commit = IO.popen({ "GIT_AUTHOR_NAME" => "Fixture", "GIT_AUTHOR_EMAIL" => "fixture@example.invalid", "GIT_COMMITTER_NAME" => "Fixture", "GIT_COMMITTER_EMAIL" => "fixture@example.invalid" }, ["git", "-C", dir, "commit-tree", unrelated_tree], "r+") do |io|
        io.write("unrelated implementation\n")
        io.close_write
        io.read.strip
      end
      ledger["units"][0]["implementation_commit"] = unrelated_commit
      File.write(ledger_path, ledger.to_yaml)
      commit_all(dir, "invalid implementation ancestry")
      _out, err, status = run_validator(dir, release: true, base: fixture.fetch(:validation_base))
      refute status.success?
      assert_includes err, "implementation_commit precedes active_from_commit"
    end
  end

  def test_complete_release_fixture_rejects_evidence_before_implementation
    with_fixture do |dir|
      fixture = build_complete_release_fixture(dir)
      ledger_path = File.join(dir, "docs/superpowers/execution-units.yaml")
      ledger = YAML.load_file(ledger_path)
      ledger["units"][0]["evidence_commit"] = fixture.fetch(:validation_base)
      File.write(ledger_path, ledger.to_yaml)
      commit_all(dir, "invalid evidence ancestry")
      _out, err, status = run_validator(dir, release: true, base: fixture.fetch(:validation_base))
      refute status.success?
      assert_includes err, "evidence_commit precedes implementation_commit"
    end
  end

  def test_complete_release_fixture_rejects_completion_commit_as_evidence_anchor
    with_fixture do |dir|
      fixture = build_complete_release_fixture(dir)
      ledger_path = File.join(dir, "docs/superpowers/execution-units.yaml")
      ledger = YAML.load_file(ledger_path)
      ledger["units"][0]["evidence_commit"] = fixture.fetch(:attestation_commit)
      File.write(ledger_path, ledger.to_yaml)
      commit_all(dir, "invalid evidence anchor")
      _out, err, status = run_validator(dir, release: true, base: fixture.fetch(:validation_base))
      refute status.success?
      assert_includes err, "evidence commit must keep unit active"
    end
  end

  def test_complete_release_fixture_rejects_empty_release_evidence_gate
    with_fixture do |dir|
      fixture = build_complete_release_fixture(dir)
      manifest_path = File.join(dir, "docs/superpowers/agent-execution-manifest.yaml")
      manifest = YAML.load_file(manifest_path)
      manifest["release_gate"]["fixture"] = []
      File.write(manifest_path, manifest.to_yaml)
      commit_all(dir, "invalid empty release gate")
      _out, err, status = run_validator(dir, release: true, base: fixture.fetch(:validation_base))
      refute status.success?
      assert_includes err, "release gate evidence sources differ from required contract"
    end
  end

  def test_complete_release_fixture_fails_when_worktree_remove_and_prune_fail_without_residue
    with_fixture do |dir|
      fixture = build_complete_release_fixture(dir)
      bin_dir = Dir.mktmpdir("aura-fake-git-")
      begin
        fake_git = File.join(bin_dir, "git")
        File.write(fake_git, <<~SH)
          #!/bin/sh
          if [ "$3" = "worktree" ] && { [ "$4" = "remove" ] || [ "$4" = "prune" ]; }; then
            echo "simulated cleanup failure" >&2
            exit 1
          fi
          exec "$REAL_GIT" "$@"
        SH
        FileUtils.chmod(0o755, fake_git)
        before_worktrees = `git -C #{dir} worktree list --porcelain`
        env = { "PATH" => "#{bin_dir}:#{ENV.fetch("PATH")}", "REAL_GIT" => `command -v git`.strip }
        _out, err, status = run_validator(dir, release: true, base: fixture.fetch(:validation_base), env: env)
        after_worktrees = `git -C #{dir} worktree list --porcelain`
        refute status.success?
        assert_includes err, "prune failed"
        assert_equal before_worktrees, after_worktrees
      ensure
        FileUtils.remove_entry(bin_dir)
      end
    end
  end

  def test_complete_release_fixture_fails_when_worktree_cleanup_fails
    with_fixture do |dir|
      fixture = build_complete_release_fixture(dir)
      bin_dir = Dir.mktmpdir("aura-fake-git-")
      begin
        fake_git = File.join(bin_dir, "git")
        File.write(fake_git, <<~SH)
          #!/bin/sh
          if [ "$3" = "worktree" ] && [ "$4" = "remove" ]; then
            echo "simulated cleanup failure" >&2
            exit 1
          fi
          exec "$REAL_GIT" "$@"
        SH
        FileUtils.chmod(0o755, fake_git)
        env = { "PATH" => "#{bin_dir}:#{ENV.fetch("PATH")}", "REAL_GIT" => `command -v git`.strip }
        before_worktrees = `git -C #{dir} worktree list --porcelain`
        _out, err, status = run_validator(dir, release: true, base: fixture.fetch(:validation_base), env: env)
        after_worktrees = `git -C #{dir} worktree list --porcelain`
        refute status.success?
        assert_includes err, "cannot remove replay worktree"
        assert_equal before_worktrees, after_worktrees
      ensure
        FileUtils.remove_entry(bin_dir)
      end
    end
  end
end
