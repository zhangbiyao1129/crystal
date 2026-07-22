#!/usr/bin/env ruby
require "digest"
require "fileutils"
require "json"
require "open3"
require "pathname"
require "tempfile"
require "tmpdir"
require "yaml"

manifest_path = Pathname.new(ARGV.fetch(0)).realpath
repo = manifest_path.dirname.join("..", "..").cleanpath
unique_keys = repo.join("docs/superpowers/scripts/validate-yaml-unique-keys.rb")
raise "strict YAML key validator missing: #{unique_keys}" unless unique_keys.file?
raise "duplicate YAML key detected" unless system("ruby", unique_keys.to_s, manifest_path.to_s, manifest_path.dirname.join("execution-units.yaml").to_s, repo.join("docs/superpowers/contracts/openapi.yaml").to_s)
manifest = YAML.load_file(manifest_path)
required_release_gate_sources = {
  "all_tasks_complete" => [],
  "openapi_generated_client_clean" => ["U010:contract_reproducibility"],
  "go_test_all_passes" => ["U029:go_test_all_passes"],
  "integration_tests_pass" => ["U029:integration_tests_pass"],
  "stripe_success_failure_duplicate_out_of_order_verified" => ["U019:payment_success", "U019:payment_failure", "U019:webhook_duplicate", "U020:webhook_out_of_order"],
  "ios_and_android_real_device_evidence" => ["U026:ios_flow", "U026:android_flow", "U026:native_build_artifacts"],
  "notification_delivery_end_to_end" => ["U028:notification_end_to_end"],
  "container_restart_recovery_passes" => ["U028:container_restart_recovery"],
  "observability_alerts_pass" => ["U028:observability_alerts"],
  "compose_clean_boot_passes" => ["U028:compose_clean_boot"],
  "backup_restore_passes" => ["U028:backup_restore"],
  "no_unapproved_production_action" => ["U029:authorization_audit"],
  "manifest_validator_passes" => ["U030:manifest_validator"]
}
raise "release gate evidence sources differ from required contract" unless manifest.fetch("release_gate") == required_release_gate_sources
base_ref = ENV.fetch("AURA_VALIDATION_BASE", "HEAD^")
raise "invalid validation base ref" unless base_ref.match?(/\A(?:HEAD(?:~\d+|\^)?|[0-9a-f]{7,40}|[A-Za-z0-9][A-Za-z0-9._\/-]*)\z/)
baseline_stdout, _baseline_stderr, baseline_status = Open3.capture3("git", "-C", repo.to_s, "show", "#{base_ref}:#{manifest_path.relative_path_from(repo)}")
baseline = baseline_status.success? ? YAML.safe_load(baseline_stdout) : nil
raise "execution validation baseline manifest unavailable" unless baseline
transition_stdout, _transition_stderr, transition_status = Open3.capture3("git", "-C", repo.to_s, "show", "HEAD^:#{manifest_path.relative_path_from(repo)}")
transition_baseline = transition_status.success? ? YAML.safe_load(transition_stdout) : baseline
allowed_transitions = {
  "planned" => ["planned", "active"],
  "active" => ["active", "blocked_external", "complete"],
  "blocked_external" => ["blocked_external", "active"],
  "complete" => ["complete"]
}
def path_allowed?(file, allowed_file)
  basename = File.basename(allowed_file)
  directory = allowed_file.end_with?("/") || (File.extname(allowed_file).empty? && !%w[Dockerfile Caddyfile].include?(basename))
  file == allowed_file || (directory && file.start_with?("#{allowed_file.delete_suffix("/")}/"))
end

def completion_attestation!(repo, evidence_commit, id)
  resolved_commit, resolve_stderr, resolve_status = Open3.capture3("git", "-C", repo, "rev-parse", "--verify", "#{evidence_commit}^{commit}")
  raise "#{id} evidence_commit cannot be resolved: #{resolve_stderr}" unless resolve_status.success?
  evidence_commit_sha = resolved_commit.strip
  stdout, stderr, status = Open3.capture3("git", "-C", repo, "rev-list", "--first-parent", "--parents", "#{evidence_commit_sha}..HEAD")
  raise "#{id} cannot determine completion attestation: #{stderr}" unless status.success?
  candidates = stdout.lines.each_with_object([]) do |line, matches|
    commit, *parents = line.split
    matches << commit if parents == [evidence_commit_sha]
  end
  raise "#{id} evidence_commit must have exactly one single-parent completion attestation on HEAD first-parent chain" unless candidates.length == 1
  candidates.first
end

def complete_evidence_content!(content, id, evidence_names)
  raise "#{id} missing Red evidence" unless content.match?(/^## Red\b/m)
  raise "#{id} missing Green evidence" unless content.match?(/^## Green 与回归\b/m)
  raise "#{id} Red evidence has no nonzero exit code" unless content.match?(/## Red.*?退出码：\s*[1-9]\d*/m)
  raise "#{id} Green evidence has no zero exit code" unless content.match?(/## Green 与回归.*?退出码：\s*0\b/m)
  raise "#{id} missing independent reviewer identity" unless content.match?(/复核者：\s*[^\s<][^\n]*/)
  raise "#{id} missing passing independent review" unless content.match?(/结论：\s*PASS/)
  evidence_names.each { |name| raise "#{id} evidence item not checked: #{name}" unless content.match?(/^- \[x\] #{Regexp.escape(name)}\s*$/) }
end

def phase_evidence_content!(content, id, evidence_names)
  evidence_names.each { |name| raise "#{id} phase evidence item not checked: #{name}" unless content.match?(/^- \[x\] #{Regexp.escape(name)}\s*$/) }
end

def committed_file!(repo, commit, relative_path, id)
  stdout, stderr, status = Open3.capture3("git", "-C", repo, "show", "#{commit}:#{relative_path}")
  raise "#{id} committed file missing: #{relative_path}: #{stderr}" unless status.success?
  stdout
end

def complete_evidence!(evidence, id, evidence_names)
  raise "#{id} evidence file missing: #{evidence}" unless evidence.file?
  complete_evidence_content!(evidence.read, id, evidence_names)
end

def replay_command(command)
  command.gsub(/(docker compose\s+(?:(?!;).)*?)\s+up\s+--build\s+--wait/) do
    compose_prefix = Regexp.last_match(1)
    "#{compose_prefix} build --no-cache && #{compose_prefix} up --wait"
  end
end

def assertion_observed?(output, expected)
  expected.split(";").map(&:strip).reject(&:empty?).all? { |fragment| output.include?(fragment) }
end

def resolve_commit_reference(repo, reference, id, label)
  raise "#{id} #{label} commit is invalid" unless reference.match?(/\A[0-9a-f]{7,40}\z/)

  [reference, reference[0, 7]].uniq.each do |candidate|
    stdout, _stderr, status = Open3.capture3("git", "-C", repo.to_s, "rev-parse", "--verify", "#{candidate}^{commit}")
    return stdout.strip if status.success?
  end

  raise "#{id} #{label} commit is invalid"
end

def prepare_replay_worktree!(worktree, unit, id, label)
  prepare = unit["prepare"].to_s.strip
  return if prepare.empty?

  stdout, stderr, status = Open3.capture3("bash", "-lc", prepare, chdir: worktree)
  return if status.success?

  raise "#{id} #{label} dependency preparation failed: #{stdout}#{stderr}"
end

def activation_contract_unit(repo, unit, ledger_relative_path)
  active_from_commit = unit["active_from_commit"].to_s
  return unless active_from_commit.match?(/\A[0-9a-f]{7,40}\z/)

  stdout, _stderr, status = Open3.capture3(
    "git", "-C", repo, "show", "#{active_from_commit}:#{ledger_relative_path}"
  )
  return unless status.success?

  YAML.safe_load(stdout).fetch("units").find { |candidate| candidate.fetch("id") == unit.fetch("id") }
rescue KeyError, Psych::Exception
  nil
end

def replay_command_at_commit!(repo, unit, commit, command, expected_success, label, expected_exit_code = nil, expected_output = nil)
  id = unit.fetch("id")
  Dir.mktmpdir("aura-#{label.downcase}-#{id}-") do |temporary_root|
    worktree = File.join(temporary_root, "checkout")
    stdout, stderr, status = Open3.capture3("git", "-C", repo.to_s, "worktree", "add", "--detach", worktree, commit)
    raise "#{id} cannot create #{label} replay worktree: #{stdout}#{stderr}" unless status.success?
    gitdir_file = File.join(worktree, ".git")
    worktree_admin_dir = File.file?(gitdir_file) ? File.read(gitdir_file).sub(/\Agitdir:\s*/, "").strip : nil
    begin
      prepare_replay_worktree!(worktree, unit, id, label)
      command_stdout, command_stderr, command_status = Open3.capture3("bash", "-lc", replay_command(command), chdir: worktree)
      valid = expected_success ? command_status.success? : !command_status.success?
      raise "#{id} #{label} command replay had unexpected exit at #{commit}" unless valid
      raise "#{id} #{label} exit code differs" if expected_exit_code && command_status.exitstatus != expected_exit_code
      combined_output = "#{command_stdout}#{command_stderr}"
      raise "#{id} #{label} assertion not observed" if expected_output && !assertion_observed?(combined_output, expected_output)
    ensure
      _remove_stdout, _remove_stderr, remove_status = Open3.capture3("git", "-C", repo.to_s, "worktree", "remove", "--force", worktree)
      unless remove_status.success?
        FileUtils.remove_entry(worktree) if File.exist?(worktree)
        _prune_stdout, _prune_stderr, prune_status = Open3.capture3("git", "-C", repo.to_s, "worktree", "prune")
        FileUtils.remove_entry(worktree_admin_dir) if !prune_status.success? && worktree_admin_dir && File.directory?(worktree_admin_dir)
      end
    end
  end
end

def replay_green_at_commit!(repo, unit)
  id = unit.fetch("id")
  tested_commit = unit.fetch("implementation_commit")
  Dir.mktmpdir("aura-green-#{id}-") do |temporary_root|
    worktree = File.join(temporary_root, "checkout")
    stdout, stderr, status = Open3.capture3("git", "-C", repo.to_s, "worktree", "add", "--detach", worktree, tested_commit)
    raise "#{id} cannot create replay worktree: #{stdout}#{stderr}" unless status.success?
    gitdir_file = File.join(worktree, ".git")
    worktree_admin_dir = if File.file?(gitdir_file)
                           File.read(gitdir_file).sub(/\Agitdir:\s*/, "").strip
                         end
    begin
      prepare_replay_worktree!(worktree, unit, id, "Green")
      _green_stdout, _green_stderr, green_status = Open3.capture3("bash", "-lc", replay_command(unit.fetch("green")), chdir: worktree)
      raise "#{id} Green command replay failed at #{tested_commit}" unless green_status.success?
    ensure
      remove_stdout, remove_stderr, remove_status = Open3.capture3("git", "-C", repo.to_s, "worktree", "remove", "--force", worktree)
      unless remove_status.success?
        FileUtils.remove_entry(worktree) if File.exist?(worktree)
        prune_stdout, prune_stderr, prune_status = Open3.capture3("git", "-C", repo.to_s, "worktree", "prune")
        FileUtils.remove_entry(worktree_admin_dir) if !prune_status.success? && worktree_admin_dir && File.directory?(worktree_admin_dir)
        cleanup_details = "#{remove_stdout}#{remove_stderr}"
        cleanup_details += " prune failed: #{prune_stdout}#{prune_stderr}" unless prune_status.success?
        raise "#{id} cannot remove replay worktree: #{cleanup_details}"
      end
    end
  end
end

def validate_green_result!(repo, unit)
  id = unit.fetch("id")
  green_command = unit.fetch("green")
  result_path = repo.join("docs/evidence/results/#{id}.json")
  raise "#{id} Green result missing: #{result_path}" unless result_path.file?

  result = JSON.parse(result_path.read)
  raise "#{id} Red command differs from frozen execution contract" unless result.fetch("red_command") == unit.fetch("red_command")
  raise "#{id} Red command missing" if result.fetch("red_command").to_s.strip.empty?
  raise "#{id} Red exit code must be nonzero" unless result.fetch("red_exit_code").is_a?(Integer) && result.fetch("red_exit_code") != 0
  raise "#{id} Red assertion missing" if result.fetch("red_assertion").to_s.strip.empty?
  raise "#{id} executor identity missing" if result.fetch("executor_id").to_s.strip.empty?
  implementation_author, _implementation_author_stderr, implementation_author_status = Open3.capture3("git", "-C", repo.to_s, "show", "-s", "--format=%ae", unit.fetch("implementation_commit"))
  raise "#{id} implementation author unavailable" unless implementation_author_status.success?
  raise "#{id} executor identity does not match implementation author" unless result.fetch("executor_id") == implementation_author.strip
  evidence_reviewer = repo.join("docs/evidence/#{id}.md").read[/复核者：\s*([^\n]+)/, 1]&.strip&.delete_prefix("`")&.delete_suffix("`")
  raise "#{id} Markdown reviewer differs from machine reviewer" unless evidence_reviewer == result.fetch("reviewer_id")
  raise "#{id} reviewer identity missing" if result.fetch("reviewer_id").to_s.strip.empty?
  raise "#{id} reviewer must differ from executor" if result.fetch("reviewer_id") == result.fetch("executor_id")
  raise "#{id} reviewer command missing" if result.fetch("reviewer_command").to_s.strip.empty?
  raise "#{id} reviewer command must equal Green command" unless result.fetch("reviewer_command") == green_command
  raise "#{id} reviewer result is not PASS" unless result.fetch("reviewer_result") == "PASS"
  reviewer_commit = resolve_commit_reference(repo, result.fetch("reviewer_commit"), id, "reviewer")
  raise "#{id} reviewer commit is invalid" unless system("git", "-C", repo.to_s, "merge-base", "--is-ancestor", unit.fetch("implementation_commit"), reviewer_commit, out: File::NULL, err: File::NULL)
  raise "#{id} reviewer commit must strictly follow implementation" if reviewer_commit == unit.fetch("implementation_commit")
  reviewer_author, _author_stderr, author_status = Open3.capture3("git", "-C", repo.to_s, "show", "-s", "--format=%ae", reviewer_commit)
  raise "#{id} reviewer commit author unavailable" unless author_status.success?
  raise "#{id} reviewer Git author must equal reviewer identity" unless reviewer_author.strip == result.fetch("reviewer_id")
  raise "#{id} reviewer Git author must differ from executor" if reviewer_author.strip == result.fetch("executor_id")
  raise "#{id} reviewer commit is outside evidence delivery chain" unless system("git", "-C", repo.to_s, "merge-base", "--is-ancestor", reviewer_commit, unit.fetch("evidence_commit"), out: File::NULL, err: File::NULL)
  replay_command_at_commit!(repo, unit, unit.fetch("red_commit"), result.fetch("red_command"), false, "Red", result.fetch("red_exit_code"), result.fetch("red_assertion"))
  replay_command_at_commit!(repo, unit, reviewer_commit, result.fetch("reviewer_command"), true, "Review")
  raise "#{id} Green result unit mismatch" unless result.fetch("unit_id") == id
  raise "#{id} Green result command mismatch" unless result.fetch("green_command") == green_command
  raise "#{id} Green result command SHA mismatch" unless result.fetch("command_sha256") == Digest::SHA256.hexdigest(green_command)
  raise "#{id} Green result tested commit mismatch" unless result.fetch("tested_commit") == unit.fetch("implementation_commit")
  raise "#{id} Green result exit code is nonzero" unless result.fetch("exit_code") == 0
  raise "#{id} Green result timestamp is invalid" unless result.fetch("executed_at_utc").match?(/\A\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z\z/)
  replay_green_at_commit!(repo, unit)
end

tasks = manifest.fetch("tasks")
plan_path = repo.join(manifest.fetch("plan"))
raise "implementation plan missing: #{plan_path}" unless plan_path.file?
plan_content = plan_path.read
tasks.each do |task|
  raise "#{task.fetch("id")} plan section missing: #{task.fetch("plan_section")}" unless plan_content.include?("### #{task.fetch("plan_section")}")
end
ids = tasks.map { |task| task.fetch("id") }
transition_task_ids = transition_baseline.fetch("tasks").map { |task| task.fetch("id") }
(transition_task_ids - ids).each { |id| raise "removes existing task #{id}" }
raise "duplicate task id" unless ids.uniq.length == ids.length
task_by_id = tasks.to_h { |task| [task.fetch("id"), task] }
allowed = %w[planned active blocked_external complete]
tasks.each do |task|
  id = task.fetch("id")
  status = task.fetch("status")
  if baseline
    old = transition_baseline.fetch("tasks").find { |prior| prior.fetch("id") == id }
    raise "#{id} is missing from baseline manifest" unless old
    raise "illegal task status transition #{old.fetch("status")} -> #{status} for #{id}" unless allowed_transitions.fetch(old.fetch("status")).include?(status)
  end
  raise "invalid status for #{id}" unless allowed.include?(status)
  raise "missing evidence for #{task["id"]}" if task.fetch("required_evidence").empty?
  task.fetch("depends_on").each { |dependency| raise "unknown dependency #{dependency}" unless ids.include?(dependency) }
  if %w[active complete].include?(status)
    task.fetch("depends_on").each do |dependency|
      raise "#{id} starts before #{dependency} is complete" unless task_by_id.fetch(dependency).fetch("status") == "complete"
    end
  end
  if status == "blocked_external"
    %w[blocker needed_from_user offline_work_remaining].each { |field| raise "#{id} missing #{field}" if task[field].to_s.strip.empty? }
  end
  next unless status == "complete"
  complete_evidence!(manifest_path.dirname.join("..", "evidence", "#{id}.md").cleanpath, id, task.fetch("required_evidence"))
end
if ARGV.include?("--release")
  incomplete = tasks.reject { |task| task.fetch("status") == "complete" }.map { |task| task.fetch("id") }
  raise "release gate has incomplete tasks: #{incomplete.join(', ')}" unless incomplete.empty?
end
units_path = manifest_path.dirname.join("execution-units.yaml")
raise "execution unit ledger missing: #{units_path}" unless units_path.file?
units_ledger = YAML.load_file(units_path)
always_allowed_files = units_ledger.fetch("always_allowed_files", [])
units = units_ledger.fetch("units")
baseline_units_path = manifest_path.dirname.join("execution-units.yaml")
baseline_units_stdout, _baseline_units_stderr, baseline_units_status = Open3.capture3("git", "-C", repo.to_s, "show", "#{base_ref}:#{baseline_units_path.relative_path_from(repo)}")
baseline_units_ledger = baseline_units_status.success? ? YAML.safe_load(baseline_units_stdout) : nil
raise "execution validation baseline ledger unavailable" unless baseline_units_ledger
baseline_units = baseline_units_ledger.fetch("units")
baseline_always_allowed_files = baseline_units_ledger.fetch("always_allowed_files", [])
transition_units_stdout, _transition_units_stderr, transition_units_status = Open3.capture3("git", "-C", repo.to_s, "show", "HEAD^:#{baseline_units_path.relative_path_from(repo)}")
transition_units_ledger = transition_units_status.success? ? YAML.safe_load(transition_units_stdout) : baseline_units_ledger
transition_units = transition_units_ledger.fetch("units")
transition_always_allowed_files = transition_units_ledger.fetch("always_allowed_files", [])
unit_ids = units.map { |unit| unit.fetch("id") }
transition_unit_ids = transition_units.map { |unit| unit.fetch("id") }
(transition_unit_ids - unit_ids).each { |id| raise "removes existing execution unit #{id}" }
raise "duplicate execution unit id" unless unit_ids.uniq.length == unit_ids.length
unit_by_id = units.to_h { |unit| [unit.fetch("id"), unit] }
execution_started = (units + transition_units).any? { |unit| %w[active complete blocked_external].include?(unit.fetch("status")) }
if execution_started
  raise "changes frozen always_allowed_files" unless always_allowed_files == transition_always_allowed_files
end
if execution_started
  branch_stdout, branch_stderr, branch_status = Open3.capture3("git", "-C", repo.to_s, "branch", "--show-current")
  raise "cannot determine current branch: #{branch_stderr}" unless branch_status.success?
    raise "current branch does not match #{manifest.fetch("branch_prefix")}" unless branch_stdout.strip.start_with?(manifest.fetch("branch_prefix"))
  status_stdout, status_stderr, status_status = Open3.capture3("git", "-C", repo.to_s, "status", "--porcelain")
  raise "cannot inspect worktree: #{status_stderr}" unless status_status.success?
  raise "execution validation requires a clean worktree" unless status_stdout.empty?
end
units.each do |unit|
  id = unit.fetch("id")
  status = unit.fetch("status")
  transition_old = transition_units.find { |prior| prior.fetch("id") == id }
  anchor_old = baseline_units.find { |prior| prior.fetch("id") == id }
  if transition_old
    if transition_old.fetch("status") != "planned"
      activation_snapshot = activation_contract_unit(
        repo.to_s,
        unit,
        baseline_units_path.relative_path_from(repo).to_s
      )
      %w[id phase depends_on files red_files prepare red red_command implement green evidence].each do |field|
        next if unit[field].to_s == transition_old[field].to_s
        restored = activation_snapshot && unit[field].to_s == activation_snapshot[field].to_s
        raise "#{id} changes frozen execution contract field #{field}" unless restored
      end
    end
    raise "illegal unit status transition #{transition_old.fetch("status")} -> #{status} for #{id}" unless allowed_transitions.fetch(transition_old.fetch("status")).include?(status)
  else
    raise "#{id} is newly added but not planned" unless status == "planned"
  end
  if transition_old
    %w[active_from_commit red_commit implementation_commit].each do |field|
      next if transition_old[field].to_s.empty?
      raise "#{id} changes frozen commit anchor #{field}" unless unit.fetch(field) == transition_old.fetch(field)
    end
  end
  if anchor_old && !anchor_old["evidence_commit"].to_s.empty?
    raise "#{id} changes frozen commit anchor evidence_commit" unless unit.fetch("evidence_commit") == anchor_old.fetch("evidence_commit")
  end
  if %w[active complete].include?(status)
    contract_stdout, _contract_stderr, contract_status = Open3.capture3("git", "-C", repo.to_s, "show", "#{unit.fetch("active_from_commit")}:#{baseline_units_path.relative_path_from(Pathname.new(repo))}")
    raise "#{id} active contract snapshot missing" unless contract_status.success?
    anchored_unit = YAML.safe_load(contract_stdout).fetch("units").find { |candidate| candidate.fetch("id") == id }
    raise "#{id} active contract snapshot lacks unit" unless anchored_unit
    %w[id phase depends_on files red_files prepare red red_command implement green evidence].each do |field|
      raise "#{id} differs from active contract field #{field}" unless unit[field].to_s == anchored_unit[field].to_s
    end
  end
  if %w[active complete].include?(status)
    unit.fetch("depends_on").each do |dependency|
      dependency_unit = unit_by_id.fetch(dependency)
      raise "#{id} starts before #{dependency} is complete" unless dependency_unit.fetch("status") == "complete"
      dependency_completion = completion_attestation!(repo.to_s, dependency_unit.fetch("evidence_commit"), dependency)
      active_from_commit = unit.fetch("active_from_commit").to_s
      raise "#{id} active_from_commit precedes dependency #{dependency} completion" unless system("git", "-C", repo.to_s, "merge-base", "--is-ancestor", dependency_completion, active_from_commit, out: File::NULL, err: File::NULL)
    end
    sha = unit.fetch("active_from_commit").to_s
    raise "#{id} active_from_commit is not a commit SHA" unless sha.match?(/\A[0-9a-f]{7,40}\z/)
    raise "#{id} active_from_commit does not exist" unless system("git", "-C", manifest_path.dirname.join("..", "..").cleanpath.to_s, "cat-file", "-e", "#{sha}^{commit}", out: File::NULL, err: File::NULL)
    if status == "complete"
      implementation_commit = unit.fetch("implementation_commit").to_s
      raise "#{id} implementation_commit is not a commit SHA" unless implementation_commit.match?(/\A[0-9a-f]{40}\z/)
      raise "#{id} implementation_commit does not exist" unless system("git", "-C", manifest_path.dirname.join("..", "..").cleanpath.to_s, "cat-file", "-e", "#{implementation_commit}^{commit}", out: File::NULL, err: File::NULL)
      repo_path = manifest_path.dirname.join("..", "..").cleanpath.to_s
      raise "#{id} implementation_commit must strictly follow active_from_commit" if sha == implementation_commit
      raise "#{id} implementation_commit precedes active_from_commit" unless system("git", "-C", repo_path, "merge-base", "--is-ancestor", sha, implementation_commit, out: File::NULL, err: File::NULL)
      red_commit = unit.fetch("red_commit").to_s
      raise "#{id} red_commit is not a commit SHA" unless red_commit.match?(/\A[0-9a-f]{40}\z/)
      raise "#{id} red_commit must strictly follow active_from_commit" if red_commit == sha
      raise "#{id} red_commit precedes active_from_commit" unless system("git", "-C", repo_path, "merge-base", "--is-ancestor", sha, red_commit, out: File::NULL, err: File::NULL)
      red_diff_stdout, red_diff_stderr, red_diff_status = Open3.capture3("git", "-C", repo_path, "diff", "#{sha}..#{red_commit}", "--name-only")
      raise "#{id} Red diff failed: #{red_diff_stderr}" unless red_diff_status.success?
      allowed_red_files = unit.fetch("red_files") + ["docs/superpowers/execution-units.yaml", "docs/superpowers/agent-execution-manifest.yaml"]
      unexpected_red_files = red_diff_stdout.lines.map(&:strip).reject(&:empty?).reject do |file|
        allowed_red_files.any? { |allowed_file| path_allowed?(file, allowed_file) }
      end
      raise "#{id} red_commit changes non-test files: #{unexpected_red_files.join(', ')}" unless unexpected_red_files.empty?
      raise "#{id} implementation_commit precedes red_commit" unless system("git", "-C", repo_path, "merge-base", "--is-ancestor", red_commit, implementation_commit, out: File::NULL, err: File::NULL)
      raise "#{id} implementation_commit must strictly follow red_commit" if red_commit == implementation_commit
      evidence_commit = unit.fetch("evidence_commit").to_s
      raise "#{id} evidence_commit is not a commit SHA" unless evidence_commit.match?(/\A[0-9a-f]{7,40}\z/)
      raise "#{id} evidence_commit does not exist" unless system("git", "-C", repo_path, "cat-file", "-e", "#{evidence_commit}^{commit}", out: File::NULL, err: File::NULL)
      raise "#{id} evidence_commit precedes implementation_commit" unless system("git", "-C", repo_path, "merge-base", "--is-ancestor", implementation_commit, evidence_commit, out: File::NULL, err: File::NULL)
      evidence_ledger = YAML.safe_load(committed_file!(repo_path, evidence_commit, baseline_units_path.relative_path_from(Pathname.new(repo_path)).to_s, id)).fetch("units")
      evidence_unit = evidence_ledger.find { |candidate| candidate.fetch("id") == id }
      raise "#{id} evidence commit must keep unit active" unless evidence_unit.fetch("status") == "active"
      raise "#{id} evidence commit must use PENDING self-anchor sentinel" unless evidence_unit.fetch("evidence_commit") == "PENDING"
      evidence_diff_stdout, evidence_diff_stderr, evidence_diff_status = Open3.capture3("git", "-C", repo_path, "diff", "#{implementation_commit}..#{evidence_commit}", "--name-only")
      raise "#{id} evidence diff failed: #{evidence_diff_stderr}" unless evidence_diff_status.success?
      allowed_evidence_files = always_allowed_files.map do |file|
        file.sub("<unit-id>", id).sub("<phase-id>", unit.fetch("phase"))
      end
      unexpected_evidence_files = evidence_diff_stdout.lines.map(&:strip).reject(&:empty?) - allowed_evidence_files
      raise "#{id} changes product files after implementation commit: #{unexpected_evidence_files.join(', ')}" unless unexpected_evidence_files.empty?
      attestation_commit = completion_attestation!(repo_path, evidence_commit, id)
      attestation_diff_stdout, attestation_diff_stderr, attestation_diff_status = Open3.capture3("git", "-C", repo_path, "diff", "#{evidence_commit}..#{attestation_commit}", "--name-only")
      raise "#{id} attestation diff failed: #{attestation_diff_stderr}" unless attestation_diff_status.success?
      allowed_attestation_files = ["docs/superpowers/execution-units.yaml", "docs/superpowers/agent-execution-manifest.yaml", "docs/evidence/#{unit.fetch("phase")}.md"]
      unexpected_attestation_files = attestation_diff_stdout.lines.map(&:strip).reject(&:empty?) - allowed_attestation_files
      raise "#{id} completion attestation changes non-state files: #{unexpected_attestation_files.join(', ')}" unless unexpected_attestation_files.empty?
      attestation_units_stdout, _attestation_units_stderr, attestation_units_status = Open3.capture3("git", "-C", repo_path, "show", "#{attestation_commit}:#{baseline_units_path.relative_path_from(Pathname.new(repo_path))}")
      raise "#{id} completion attestation ledger missing" unless attestation_units_status.success?
      attested_units = YAML.safe_load(attestation_units_stdout).fetch("units")
      raise "#{id} completion attestation does not mark unit complete" unless attested_units.find { |candidate| candidate.fetch("id") == id }.fetch("status") == "complete"
    end
  end
  if status == "blocked_external"
    %w[blocker needed_from_user offline_work_remaining].each { |field| raise "#{id} missing #{field}" if unit[field].to_s.strip.empty? }
  end
  next unless status == "complete"
  evidence_relative_path = "docs/evidence/#{id}.md"
  evidence_content = committed_file!(repo.to_s, unit.fetch("evidence_commit"), evidence_relative_path, id)
  complete_evidence_content!(evidence_content, id, unit.fetch("evidence"))
  result_relative_path = "docs/evidence/results/#{id}.json"
  committed_result = committed_file!(repo.to_s, unit.fetch("evidence_commit"), result_relative_path, id)
  working_result = repo.join(result_relative_path)
  raise "#{id} working Green result differs from evidence commit" unless working_result.file? && working_result.read == committed_result
  validate_green_result!(repo, unit)
  evidence_path = repo.join(evidence_relative_path)
  raise "#{id} working evidence differs from evidence commit" unless evidence_path.file? && evidence_path.read == evidence_content
  evidence_validators = case id
                      when "U002" then [manifest_path.dirname.join("scripts", "validate-provider-inventory.rb")]
                      when "U003" then [manifest_path.dirname.join("scripts", "validate-native-probe.rb")]
                      when "U026" then [manifest_path.dirname.join("scripts", "validate-native-flow.rb"), manifest_path.dirname.join("scripts", "validate-native-online.rb")]
                      else []
                      end
  evidence_validators.each do |evidence_validator|
    validator_relative_path = evidence_validator.relative_path_from(repo).to_s
    validator_content = committed_file!(repo.to_s, unit.fetch("evidence_commit"), validator_relative_path, id)
    Tempfile.create(["aura-evidence-validator-#{id}-", ".rb"]) do |validator_copy|
      validator_copy.write(validator_content)
      validator_copy.flush
      raise "#{id} evidence validation failed" unless system("ruby", validator_copy.path, evidence_path.to_s)
    end
  end
end
active_units = units.select { |unit| unit.fetch("status") == "active" }
active_tasks = tasks.select { |task| task.fetch("status") == "active" }
raise "more than one active execution unit" if active_units.length > 1
raise "more than one active phase" if active_tasks.length > 1
if active_units.any?
  active_unit = active_units.first
  raise "#{active_unit.fetch("id")} is active while phase #{active_unit.fetch("phase")} is not active" unless active_tasks.length == 1 && active_tasks.first.fetch("id") == active_unit.fetch("phase")
end
if active_tasks.any?
  active_task = active_tasks.first
  if active_units.any?
    raise "#{active_task.fetch("id")} active unit belongs to another phase" unless active_units.first.fetch("phase") == active_task.fetch("id")
  end
end
units.select { |unit| %w[active complete].include?(unit.fetch("status")) }.each do |active|
  unit_allowed_files = always_allowed_files.map do |file|
    file.sub("<unit-id>", active.fetch("id")).sub("<phase-id>", active.fetch("phase"))
  end
  allowed_files = active.fetch("files") + active.fetch("red_files") + unit_allowed_files
  if active.fetch("status") == "complete"
    attestation_commit = completion_attestation!(manifest_path.dirname.join("..", "..").cleanpath.to_s, active.fetch("evidence_commit"), active.fetch("id"))
    range = "#{active.fetch("active_from_commit")}..#{attestation_commit}"
  else
    range = active.fetch("active_from_commit")
  end
  diff_stdout, diff_stderr, diff_status = Open3.capture3("git", "-C", manifest_path.dirname.join("..", "..").cleanpath.to_s, "diff", range, "--name-only")
  raise "#{active.fetch("id")} changed-file diff failed: #{diff_stderr}" unless diff_status.success?
  changed_files = diff_stdout.lines.map(&:strip).reject(&:empty?)
  unexpected = changed_files.reject do |file|
    allowed_files.any? { |allowed_file| path_allowed?(file, allowed_file) }
  end
  raise "#{active.fetch("id")} changed files outside whitelist: #{unexpected.join(', ')}" unless unexpected.empty?
end
tasks.each do |task|
  phase_units = units.select { |unit| unit.fetch("phase") == task.fetch("id") }
  raise "#{task["id"]} has no execution units" if phase_units.empty?
  if task.fetch("status") == "complete" && phase_units.any? { |unit| unit.fetch("status") != "complete" }
    raise "#{task["id"]} is complete before all execution units"
  end
  if task.fetch("status") == "complete"
    phase_evidence_content = committed_file!(repo.to_s, "HEAD", "docs/evidence/#{task.fetch("id")}.md", task.fetch("id"))
    phase_evidence_content!(phase_evidence_content, task.fetch("id"), task.fetch("required_evidence"))
    task.fetch("evidence_from_units").each do |evidence_name, unit_id|
      raise "#{task.fetch("id")} phase evidence does not cite #{evidence_name} source #{unit_id}" unless phase_evidence_content.match?(/#{Regexp.escape(evidence_name)}.*#{Regexp.escape(unit_id)}|#{Regexp.escape(unit_id)}.*#{Regexp.escape(evidence_name)}/)
    end
  end
  mapping = task.fetch("evidence_from_units")
  raise "#{task["id"]} evidence mapping does not match required evidence" unless mapping.keys.sort == task.fetch("required_evidence").sort
  phase_units.each do |unit|
    unit.fetch("evidence").each do |evidence_name|
      raise "#{task["id"]} does not map #{unit.fetch("id")} evidence #{evidence_name}" unless mapping[evidence_name] == unit.fetch("id")
    end
  end
  mapping.each do |evidence_name, unit_id|
    unit = unit_by_id[unit_id]
    raise "#{task["id"]} maps #{evidence_name} to unknown unit #{unit_id}" unless unit
    raise "#{task["id"]} maps #{evidence_name} to a unit that does not emit it" unless unit.fetch("evidence").include?(evidence_name)
    raise "#{task["id"]} maps #{evidence_name} to incomplete #{unit_id}" if task.fetch("status") == "complete" && unit.fetch("status") != "complete"
  end
end
if ARGV.include?("--release")
  incomplete_units = units.reject { |unit| unit.fetch("status") == "complete" }.map { |unit| unit.fetch("id") }
  raise "release gate has incomplete execution units: #{incomplete_units.join(', ')}" unless incomplete_units.empty?
  manifest.fetch("release_gate").each do |gate, sources|
    next if gate == "all_tasks_complete"
    raise "release gate #{gate} has no evidence sources" if sources.empty?
    sources.each do |source|
      unit_id, evidence_name = source.split(":", 2)
      unit = unit_by_id[unit_id]
      raise "release gate #{gate} references unknown unit #{unit_id}" unless unit
      raise "release gate #{gate} source #{source} is not emitted by #{unit_id}" unless unit.fetch("evidence").include?(evidence_name)
      evidence_content = committed_file!(repo.to_s, unit.fetch("evidence_commit"), "docs/evidence/#{unit_id}.md", unit_id)
      complete_evidence_content!(evidence_content, unit_id, unit.fetch("evidence"))
      validate_green_result!(repo, unit)
    end
  end
end
puts "manifest valid: #{tasks.length} tasks"
puts "execution units valid: #{units.length} units"
