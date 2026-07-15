#!/usr/bin/env ruby
require "yaml"
require "pathname"

manifest_path = Pathname.new(ARGV.fetch(0)).realpath
repo = manifest_path.dirname.join("..", "..").cleanpath
unique_keys = repo.join("docs/superpowers/scripts/validate-yaml-unique-keys.rb")
raise "strict YAML key validator missing: #{unique_keys}" unless unique_keys.file?
raise "duplicate YAML key detected" unless system("ruby", unique_keys.to_s, manifest_path.to_s, manifest_path.dirname.join("execution-units.yaml").to_s, repo.join("docs/superpowers/contracts/openapi.yaml").to_s)
manifest = YAML.load_file(manifest_path)
repo = manifest_path.dirname.join("..", "..").cleanpath
base_ref = ENV.fetch("AURA_VALIDATION_BASE", "HEAD^")
baseline_text = `git -C #{repo} show #{base_ref}:#{manifest_path.relative_path_from(repo)} 2>/dev/null`
baseline = baseline_text.empty? ? nil : YAML.safe_load(baseline_text)
allowed_transitions = {
  "planned" => ["planned", "active"],
  "active" => ["active", "blocked_external", "complete"],
  "blocked_external" => ["blocked_external", "active"],
  "complete" => ["complete"]
}
def complete_evidence!(evidence, id, evidence_names)
  raise "#{id} evidence file missing: #{evidence}" unless evidence.file?
  content = evidence.read
  raise "#{id} missing Red evidence" unless content.match?(/^## Red\b/m)
  raise "#{id} missing Green evidence" unless content.match?(/^## Green 与回归\b/m)
  raise "#{id} Red evidence has no nonzero exit code" unless content.match?(/## Red.*?退出码：\s*[1-9]\d*/m)
  raise "#{id} Green evidence has no zero exit code" unless content.match?(/## Green 与回归.*?退出码：\s*0\b/m)
  raise "#{id} missing independent reviewer identity" unless content.match?(/复核者：\s*[^\s<][^\n]*/)
  raise "#{id} missing passing independent review" unless content.match?(/结论：\s*PASS/)
  evidence_names.each do |name|
    raise "#{id} evidence item not checked: #{name}" unless content.match?(/^- \[x\] #{Regexp.escape(name)}\s*$/)
  end
end
tasks = manifest.fetch("tasks")
ids = tasks.map { |task| task.fetch("id") }
raise "duplicate task id" unless ids.uniq.length == ids.length
task_by_id = tasks.to_h { |task| [task.fetch("id"), task] }
allowed = %w[planned active blocked_external complete]
tasks.each do |task|
  id = task.fetch("id")
  status = task.fetch("status")
  if baseline
    old = baseline.fetch("tasks").find { |prior| prior.fetch("id") == id }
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
units = YAML.load_file(units_path).fetch("units")
baseline_units_path = manifest_path.dirname.join("execution-units.yaml")
baseline_units_text = `git -C #{repo} show #{base_ref}:#{baseline_units_path.relative_path_from(repo)} 2>/dev/null`
baseline_units = baseline_units_text.empty? ? nil : YAML.safe_load(baseline_units_text).fetch("units")
unit_ids = units.map { |unit| unit.fetch("id") }
raise "duplicate execution unit id" unless unit_ids.uniq.length == unit_ids.length
unit_by_id = units.to_h { |unit| [unit.fetch("id"), unit] }
units.each do |unit|
  id = unit.fetch("id")
  status = unit.fetch("status")
  if baseline_units
    old = baseline_units.find { |prior| prior.fetch("id") == id }
    if old
      raise "illegal unit status transition #{old.fetch("status")} -> #{status} for #{id}" unless allowed_transitions.fetch(old.fetch("status")).include?(status)
    else
      raise "#{id} is newly added but not planned" unless status == "planned"
    end
  end
  raise "invalid unit status for #{id}" unless allowed.include?(status)
  %w[phase red implement green].each { |field| raise "#{id} missing #{field}" if unit[field].to_s.strip.empty? }
  raise "#{id} has no files" if unit.fetch("files").empty?
  raise "#{id} has no evidence" if unit.fetch("evidence").empty?
  unit.fetch("depends_on").each { |dependency| raise "#{id} unknown unit dependency #{dependency}" unless unit_ids.include?(dependency) }
  if %w[active complete].include?(status)
    unit.fetch("depends_on").each { |dependency| raise "#{id} starts before #{dependency} is complete" unless unit_by_id.fetch(dependency).fetch("status") == "complete" }
    sha = unit.fetch("active_from_commit")
    raise "#{id} active_from_commit is not a commit SHA" unless sha.match?(/\A[0-9a-f]{40}\z/)
    raise "#{id} active_from_commit does not exist" unless system("git", "-C", manifest_path.dirname.join("..", "..").cleanpath.to_s, "cat-file", "-e", "#{sha}^{commit}", out: File::NULL, err: File::NULL)
    if status == "complete"
      implementation_commit = unit.fetch("implementation_commit")
      raise "#{id} implementation_commit is not a commit SHA" unless implementation_commit.match?(/\A[0-9a-f]{40}\z/)
      raise "#{id} implementation_commit does not exist" unless system("git", "-C", manifest_path.dirname.join("..", "..").cleanpath.to_s, "cat-file", "-e", "#{implementation_commit}^{commit}", out: File::NULL, err: File::NULL)
      repo = manifest_path.dirname.join("..", "..").cleanpath.to_s
      raise "#{id} implementation_commit must strictly follow active_from_commit" if sha == implementation_commit
      raise "#{id} implementation_commit precedes active_from_commit" unless system("git", "-C", repo, "merge-base", "--is-ancestor", sha, implementation_commit, out: File::NULL, err: File::NULL)
      completion_commit = unit.fetch("completion_commit")
      evidence_commit = unit.fetch("evidence_commit")
      [completion_commit, evidence_commit].each do |commit|
        raise "#{id} commit is not a commit SHA" unless commit.match?(/\A[0-9a-f]{40}\z/)
        raise "#{id} commit does not exist" unless system("git", "-C", repo, "cat-file", "-e", "#{commit}^{commit}", out: File::NULL, err: File::NULL)
      end
      raise "#{id} evidence_commit precedes implementation_commit" unless system("git", "-C", repo, "merge-base", "--is-ancestor", implementation_commit, evidence_commit, out: File::NULL, err: File::NULL)
      raise "#{id} completion_commit precedes evidence_commit" unless system("git", "-C", repo, "merge-base", "--is-ancestor", evidence_commit, completion_commit, out: File::NULL, err: File::NULL)
      parent = `git -C #{repo} rev-parse #{completion_commit}^ 2>/dev/null`.strip
      raise "#{id} completion_commit parent must equal evidence_commit" unless parent == evidence_commit
      raise "#{id} completion_commit is not reachable from HEAD" unless system("git", "-C", repo, "merge-base", "--is-ancestor", completion_commit, "HEAD", out: File::NULL, err: File::NULL)
    end
  end
  if status == "blocked_external"
    %w[blocker needed_from_user offline_work_remaining].each { |field| raise "#{id} missing #{field}" if unit[field].to_s.strip.empty? }
  end
  next unless status == "complete"
  evidence_path = manifest_path.dirname.join("..", "evidence", "#{id}.md").cleanpath
  complete_evidence!(evidence_path, id, unit.fetch("evidence"))
  native_validators = case id
                      when "U003" then [manifest_path.dirname.join("scripts", "validate-native-probe.rb")]
                      when "U026" then [manifest_path.dirname.join("scripts", "validate-native-flow.rb"), manifest_path.dirname.join("scripts", "validate-native-online.rb")]
                      else []
                      end
  native_validators.each do |native_validator|
    raise "#{id} native validator missing: #{native_validator}" unless native_validator.file?
    raise "#{id} native evidence validation failed" unless system("ruby", native_validator.to_s, evidence_path.to_s)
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
  raise "#{active_task.fetch("id")} is active without exactly one active execution unit" unless active_units.length == 1 && active_units.first.fetch("phase") == active_task.fetch("id")
end
units.select { |unit| %w[active complete].include?(unit.fetch("status")) }.each do |active|
  allowed_files = active.fetch("files") + [manifest_path.dirname.join("execution-units.yaml").relative_path_from(manifest_path.dirname.join("..", "..")).to_s]
  allowed_files += ["docs/evidence/#{active.fetch("id")}.md", "docs/evidence/#{active.fetch("phase")}.md", "docs/superpowers/agent-execution-manifest.yaml"]
  range = active.fetch("status") == "complete" ? "#{active.fetch("active_from_commit")}..#{active.fetch("completion_commit")}" : active.fetch("active_from_commit")
  changed_files = `git -C #{manifest_path.dirname.join('..', '..').cleanpath} diff #{range} --name-only`.lines.map(&:strip).reject(&:empty?)
  unexpected = changed_files.reject do |file|
    allowed_files.any? do |allowed_file|
      basename = File.basename(allowed_file)
      directory = allowed_file.end_with?("/") || (File.extname(allowed_file).empty? && !%w[Dockerfile Caddyfile].include?(basename))
      file == allowed_file || (directory && file.start_with?("#{allowed_file.delete_suffix("/")}/"))
    end
  end
  raise "#{active.fetch("id")} changed files outside whitelist: #{unexpected.join(', ')}" unless unexpected.empty?
end
tasks.each do |task|
  phase_units = units.select { |unit| unit.fetch("phase") == task.fetch("id") }
  raise "#{task["id"]} has no execution units" if phase_units.empty?
  if task.fetch("status") == "complete" && phase_units.any? { |unit| unit.fetch("status") != "complete" }
    raise "#{task["id"]} is complete before all execution units"
  end
  mapping = task.fetch("evidence_from_units")
  raise "#{task["id"]} evidence mapping does not match required evidence" unless mapping.keys.sort == task.fetch("required_evidence").sort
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
      complete_evidence!(manifest_path.dirname.join("..", "evidence", "#{unit_id}.md").cleanpath, unit_id, unit.fetch("evidence"))
    end
  end
end
puts "manifest valid: #{tasks.length} tasks"
puts "execution units valid: #{units.length} units"
