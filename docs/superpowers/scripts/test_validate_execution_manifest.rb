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

  def test_validator_disables_compose_build_cache_for_replay
    source = File.read(File.expand_path("validate-execution-manifest.rb", __dir__))

    assert_includes source, "def replay_command(command)"
    assert_includes source, "build --no-cache"
  end

  def test_validator_normalizes_yaml_numeric_commit_anchors
    source = File.read(File.expand_path("validate-execution-manifest.rb", __dir__))

    assert_includes source, 'unit.fetch("active_from_commit").to_s'
    assert_includes source, 'unit.fetch("implementation_commit").to_s'
    assert_includes source, 'unit.fetch("red_commit").to_s'
    assert_includes source, 'unit.fetch("evidence_commit").to_s'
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
      always_allowed_files = ["docs/superpowers/execution-units.yaml", "docs/superpowers/agent-execution-manifest.yaml", "docs/evidence/<unit-id>.md", "docs/evidence/<phase-id>.md", "docs/evidence/results/<unit-id>.json", "shared.lock"]
      File.write(File.join(dir, "docs/superpowers/execution-units.yaml"), { "always_allowed_files" => always_allowed_files, "units" => [unit] }.to_yaml)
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

  def test_new_planned_unit_passes_real_validator
    with_fixture do |dir|
      ledger_path = File.join(dir, "docs/superpowers/execution-units.yaml")
      ledger = YAML.load_file(ledger_path)
      new_unit = Marshal.load(Marshal.dump(ledger["units"][0]))
      new_unit["id"] = "U002"
      new_unit["evidence"] = ["second_evidence"]
      ledger["units"] << new_unit
      File.write(ledger_path, ledger.to_yaml)
      manifest_path = File.join(dir, "docs/superpowers/agent-execution-manifest.yaml")
      manifest = YAML.load_file(manifest_path)
      manifest["tasks"][0]["required_evidence"] << "second_evidence"
      manifest["tasks"][0]["evidence_from_units"]["second_evidence"] = "U002"
      File.write(manifest_path, manifest.to_yaml)
      commit_all(dir, "add planned unit")
      out, err, status = run_validator(dir, base: "HEAD^")
      assert status.success?, "stdout: #{out}\nstderr: #{err}"
    end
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

  def build_complete_release_fixture(dir, evidence_product_change: false, evidence_shared_change: false, red_path: "red-test.txt", prepare: nil, red_command: "test -f fixture.txt || { echo fixture missing; exit 1; }", green_command: "test -f fixture.txt", red_assertion: "fixture missing", short_active_anchor: false, short_evidence_anchor: false, legacy_reviewer_reference: false)
    system("git", "-C", dir, "branch", "-m", "feature/aura-product-fixture")
    if red_path != "red-test.txt" || prepare || red_command != "test -f fixture.txt || { echo fixture missing; exit 1; }" || green_command != "test -f fixture.txt"
      ledger_path = File.join(dir, "docs/superpowers/execution-units.yaml")
      ledger = YAML.load_file(ledger_path)
      ledger["units"][0]["red_files"] = [File.dirname(red_path)] if red_path != "red-test.txt"
      ledger["units"][0]["prepare"] = prepare if prepare
      ledger["units"][0]["red_command"] = red_command
      ledger["units"][0]["green"] = green_command
      File.write(ledger_path, ledger.to_yaml)
      commit_all(dir, "configure fixture replay contract")
    end
    activate_fixture(dir)
    if short_active_anchor
      ledger_path = File.join(dir, "docs/superpowers/execution-units.yaml")
      ledger = YAML.load_file(ledger_path)
      active_commit = `git -C #{dir} rev-parse HEAD`.strip
      ledger["units"][0]["active_from_commit"] = active_commit[0, 7]
      File.write(ledger_path, ledger.to_yaml)
    end
    validation_base = commit_all(dir, "activate")

    FileUtils.mkdir_p(File.dirname(File.join(dir, red_path)))
    File.write(File.join(dir, red_path), "failing test marker")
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
      复核者：`reviewer@example.invalid`
      结论：PASS
      - [x] fixture_evidence
    MD
    File.write(File.join(dir, "docs/evidence/U001.md"), evidence)
    File.write(File.join(dir, "fixture.txt"), "changed during evidence") if evidence_product_change
    File.write(File.join(dir, "shared.lock"), "shared dependency state") if evidence_shared_change
    File.write(File.join(dir, "docs/evidence/results/U001.json"), JSON.generate({ unit_id: "U001", red_command: red_command, red_exit_code: 1, red_assertion: red_assertion, green_command: green_command, command_sha256: Digest::SHA256.hexdigest(green_command), tested_commit: implementation, exit_code: 0, executed_at_utc: "2026-07-15T00:00:00Z", executor_id: "fixture@example.invalid", reviewer_id: "reviewer@example.invalid", reviewer_command: green_command, reviewer_result: "PASS", reviewer_commit: implementation }))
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
    result["reviewer_commit"] = if legacy_reviewer_reference
                                  "#{review_commit[0, 7]}#{'0' * 33}"
                                else
                                  review_commit
                                end
    File.write(result_path, JSON.generate(result))
    evidence_commit = commit_all(dir, "evidence anchor")
    ledger = YAML.load_file(ledger_path)
    ledger["units"][0]["evidence_commit"] = short_evidence_anchor ? evidence_commit[0, 7] : evidence_commit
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

  def test_complete_release_fixture_runs_prepare_before_all_replays
    with_fixture do |dir|
      prepare = "mkdir -p .replay-state && printf prepared > .replay-state/ready"
      red_command = "test -f .replay-state/ready && test -f fixture.txt || { echo fixture missing; exit 1; }"
      green_command = "test -f .replay-state/ready && test -f fixture.txt"
      fixture = build_complete_release_fixture(dir, prepare: prepare, red_command: red_command, green_command: green_command)
      out, err, status = run_validator(dir, release: true, base: fixture.fetch(:validation_base))
      assert status.success?, "stdout: #{out}\nstderr: #{err}"
    end
  end

  def test_complete_release_fixture_accepts_semicolon_separated_red_assertions
    with_fixture do |dir|
      red_command = "printf 'first\\nsecond\\n' >&2; exit 1"
      fixture = build_complete_release_fixture(dir, red_command: red_command, red_assertion: "first; second")
      out, err, status = run_validator(dir, release: true, base: fixture.fetch(:validation_base))
      assert status.success?, "stdout: #{out}\nstderr: #{err}"
    end
  end

  def test_complete_release_fixture_accepts_short_evidence_anchor
    with_fixture do |dir|
      fixture = build_complete_release_fixture(dir, short_evidence_anchor: true)
      out, err, status = run_validator(dir, release: true, base: fixture.fetch(:validation_base))
      assert status.success?, "stdout: #{out}\nstderr: #{err}"
    end
  end

  def test_complete_release_fixture_accepts_short_active_anchor
    with_fixture do |dir|
      fixture = build_complete_release_fixture(dir, short_active_anchor: true)
      out, err, status = run_validator(dir, release: true, base: fixture.fetch(:validation_base))
      assert status.success?, "stdout: #{out}\nstderr: #{err}"
    end
  end

  def test_complete_release_fixture_accepts_legacy_reviewer_prefix
    with_fixture do |dir|
      fixture = build_complete_release_fixture(dir, legacy_reviewer_reference: true)
      out, err, status = run_validator(dir, release: true, base: fixture.fetch(:validation_base))
      assert status.success?, "stdout: #{out}\nstderr: #{err}"
    end
  end

  def test_complete_release_fixture_rejects_failed_prepare
    with_fixture do |dir|
      fixture = build_complete_release_fixture(dir, prepare: "echo prepare failed >&2; exit 7")
      _out, err, status = run_validator(dir, release: true, base: fixture.fetch(:validation_base))
      refute status.success?
      assert_includes err, "dependency preparation failed"
    end
  end

  def test_complete_release_fixture_allows_red_files_directory_entries
    with_fixture do |dir|
      fixture = build_complete_release_fixture(dir, red_path: "red-tests/nested/failure.txt")
      out, err, status = run_validator(dir, release: true, base: fixture.fetch(:validation_base))
      assert status.success?, "stdout: #{out}\nstderr: #{err}"
    end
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

  def test_active_fixture_rejects_expanding_shared_file_whitelist
    with_fixture do |dir|
      system("git", "-C", dir, "branch", "-m", "feature/aura-product-fixture")
      activate_fixture(dir)
      commit_all(dir, "activate")
      ledger_path = File.join(dir, "docs/superpowers/execution-units.yaml")
      ledger = YAML.load_file(ledger_path)
      ledger["always_allowed_files"] << "outside.txt"
      File.write(ledger_path, ledger.to_yaml)
      File.write(File.join(dir, "outside.txt"), "undeclared product change")
      commit_all(dir, "expand whitelist and change product")
      _out, err, status = run_validator(dir, base: "HEAD~2")
      refute status.success?
      assert_includes err, "changes frozen always_allowed_files"
    end
  end

  def test_active_fixture_allows_restoring_frozen_contract_to_activation_snapshot
    with_fixture do |dir|
      system("git", "-C", dir, "branch", "-m", "feature/aura-product-fixture")
      planned_baseline = `git -C #{dir} rev-parse HEAD`.strip
      activate_fixture(dir)
      commit_all(dir, "activate")
      ledger_path = File.join(dir, "docs/superpowers/execution-units.yaml")
      ledger = YAML.load_file(ledger_path)
      ledger["units"][0]["files"] << "drift.txt"
      File.write(ledger_path, ledger.to_yaml)
      commit_all(dir, "accidental contract drift")
      ledger = YAML.load_file(ledger_path)
      ledger["units"][0]["files"].delete("drift.txt")
      File.write(ledger_path, ledger.to_yaml)
      commit_all(dir, "restore activation contract")
      out, err, status = run_validator(dir, base: planned_baseline)
      assert status.success?, "stdout: #{out}\nstderr: #{err}"
    end
  end

  def test_active_fixture_rejects_missing_baseline_ledger
    with_fixture do |dir|
      system("git", "-C", dir, "branch", "-m", "feature/aura-product-fixture")
      activate_fixture(dir)
      commit_all(dir, "activate")
      _out, err, status = run_validator(dir, base: "missing-baseline")
      refute status.success?
      assert_includes err, "execution validation baseline manifest unavailable"
    end
  end

  def test_complete_release_fixture_rejects_missing_baseline_ledger
    with_fixture do |dir|
      build_complete_release_fixture(dir)
      _out, err, status = run_validator(dir, release: true, base: "missing-baseline")
      refute status.success?
      assert_includes err, "execution validation baseline manifest unavailable"
    end
  end

  def test_planned_downgrade_cannot_hide_missing_baseline
    with_fixture do |dir|
      system("git", "-C", dir, "branch", "-m", "feature/aura-product-fixture")
      activate_fixture(dir)
      commit_all(dir, "activate")
      ledger_path = File.join(dir, "docs/superpowers/execution-units.yaml")
      ledger = YAML.load_file(ledger_path)
      ledger["units"][0]["status"] = "planned"
      ledger["always_allowed_files"] << "outside.txt"
      File.write(ledger_path, ledger.to_yaml)
      manifest_path = File.join(dir, "docs/superpowers/agent-execution-manifest.yaml")
      manifest = YAML.load_file(manifest_path)
      manifest["tasks"][0]["status"] = "planned"
      File.write(manifest_path, manifest.to_yaml)
      File.write(File.join(dir, "outside.txt"), "undeclared product change")
      commit_all(dir, "hide execution and expand whitelist")
      _out, err, status = run_validator(dir, base: "missing-baseline")
      refute status.success?
      assert_includes err, "validation baseline manifest unavailable"
    end
  end

  def test_planned_downgrade_is_rejected_even_with_ledgerless_selected_baseline
    with_fixture do |dir|
      system("git", "-C", dir, "branch", "-m", "feature/aura-product-fixture")
      activate_fixture(dir)
      commit_all(dir, "activate")
      ledger_path = File.join(dir, "docs/superpowers/execution-units.yaml")
      ledger = YAML.load_file(ledger_path)
      ledger["units"][0]["status"] = "planned"
      ledger["always_allowed_files"] << "outside.txt"
      File.write(ledger_path, ledger.to_yaml)
      manifest_path = File.join(dir, "docs/superpowers/agent-execution-manifest.yaml")
      manifest = YAML.load_file(manifest_path)
      manifest["tasks"][0]["status"] = "planned"
      File.write(manifest_path, manifest.to_yaml)
      File.write(File.join(dir, "outside.txt"), "undeclared product change")
      commit_all(dir, "hide execution and expand whitelist")
      ledgerless_tree = `git -C #{dir} rev-parse HEAD^{tree}`.strip
      index_file = File.join(dir, "ledgerless-index")
      system({ "GIT_INDEX_FILE" => index_file }, "git", "-C", dir, "read-tree", ledgerless_tree)
      system({ "GIT_INDEX_FILE" => index_file }, "git", "-C", dir, "rm", "--cached", "-q", "docs/superpowers/execution-units.yaml")
      ledgerless_tree = `GIT_INDEX_FILE=#{index_file} git -C #{dir} write-tree`.strip
      ledgerless_commit = IO.popen(["git", "-C", dir, "commit-tree", ledgerless_tree], "r+") do |io|
        io.write("ledgerless baseline\n")
        io.close_write
        io.read.strip
      end
      _out, err, status = run_validator(dir, base: ledgerless_commit)
      refute status.success?
      assert_includes err, "illegal task status transition active -> planned"
    end
  end

  def test_planned_downgrade_cannot_select_older_planned_baseline
    with_fixture do |dir|
      system("git", "-C", dir, "branch", "-m", "feature/aura-product-fixture")
      planned_baseline = `git -C #{dir} rev-parse HEAD`.strip
      activate_fixture(dir)
      commit_all(dir, "activate")
      ledger_path = File.join(dir, "docs/superpowers/execution-units.yaml")
      ledger = YAML.load_file(ledger_path)
      ledger["units"][0]["status"] = "planned"
      ledger["always_allowed_files"] << "outside.txt"
      File.write(ledger_path, ledger.to_yaml)
      manifest_path = File.join(dir, "docs/superpowers/agent-execution-manifest.yaml")
      manifest = YAML.load_file(manifest_path)
      manifest["tasks"][0]["status"] = "planned"
      File.write(manifest_path, manifest.to_yaml)
      File.write(File.join(dir, "outside.txt"), "undeclared product change")
      commit_all(dir, "hide execution using older planned baseline")
      _out, err, status = run_validator(dir, base: planned_baseline)
      refute status.success?
      assert_includes err, "illegal task status transition active -> planned"
    end
  end

  def test_removing_active_task_and_unit_is_rejected
    with_fixture do |dir|
      system("git", "-C", dir, "branch", "-m", "feature/aura-product-fixture")
      planned_baseline = `git -C #{dir} rev-parse HEAD`.strip
      activate_fixture(dir)
      commit_all(dir, "activate")
      ledger_path = File.join(dir, "docs/superpowers/execution-units.yaml")
      ledger = YAML.load_file(ledger_path)
      ledger["units"] = []
      File.write(ledger_path, ledger.to_yaml)
      manifest_path = File.join(dir, "docs/superpowers/agent-execution-manifest.yaml")
      manifest = YAML.load_file(manifest_path)
      manifest["tasks"] = []
      File.write(manifest_path, manifest.to_yaml)
      commit_all(dir, "remove active task and unit")
      _out, err, status = run_validator(dir, base: planned_baseline)
      refute status.success?
      assert_includes err, "removes existing task T00"
    end
  end

  def test_active_from_commit_cannot_move_past_undeclared_change
    with_fixture do |dir|
      system("git", "-C", dir, "branch", "-m", "feature/aura-product-fixture")
      planned_baseline = `git -C #{dir} rev-parse HEAD`.strip
      activate_fixture(dir)
      commit_all(dir, "activate")
      File.write(File.join(dir, "outside.txt"), "undeclared product change")
      outside_commit = commit_all(dir, "undeclared product change")
      ledger_path = File.join(dir, "docs/superpowers/execution-units.yaml")
      ledger = YAML.load_file(ledger_path)
      ledger["units"][0]["active_from_commit"] = outside_commit
      File.write(ledger_path, ledger.to_yaml)
      commit_all(dir, "move activation anchor")
      _out, err, status = run_validator(dir, base: planned_baseline)
      refute status.success?
      assert_includes err, "changes frozen commit anchor active_from_commit"
    end
  end

  def test_complete_release_fixture_allows_declared_shared_file_changes
    with_fixture do |dir|
      fixture = build_complete_release_fixture(dir, evidence_shared_change: true)
      out, err, status = run_validator(dir, release: true, base: fixture.fetch(:validation_base))
      assert status.success?, "stdout: #{out}\nstderr: #{err}"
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
      assert_includes err, "changes frozen commit anchor implementation_commit"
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
        env = { "PATH" => "#{bin_dir}:#{ENV.fetch("PATH")}", "REAL_GIT" => ENV.fetch("PATH").split(File::PATH_SEPARATOR).map { |path| File.join(path, "git") }.find { |path| File.executable?(path) } }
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
        env = { "PATH" => "#{bin_dir}:#{ENV.fetch("PATH")}", "REAL_GIT" => ENV.fetch("PATH").split(File::PATH_SEPARATOR).map { |path| File.join(path, "git") }.find { |path| File.executable?(path) } }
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
