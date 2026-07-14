#!/usr/bin/env ruby
require "yaml"

manifest = YAML.load_file(ARGV.fetch(0))
tasks = manifest.fetch("tasks")
ids = tasks.map { |task| task.fetch("id") }
raise "duplicate task id" unless ids.uniq.length == ids.length
tasks.each do |task|
  raise "invalid status for #{task["id"]}" unless %w[planned active blocked_external complete].include?(task.fetch("status"))
  raise "missing evidence for #{task["id"]}" if task.fetch("required_evidence").empty?
  task.fetch("depends_on").each { |dependency| raise "unknown dependency #{dependency}" unless ids.include?(dependency) }
end
puts "manifest valid: #{tasks.length} tasks"
