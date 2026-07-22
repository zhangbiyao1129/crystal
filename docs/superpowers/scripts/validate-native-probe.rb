#!/usr/bin/env ruby
require "json"
require "open3"
require "tempfile"
require "uri"

path = ARGV.fetch(0)
content = File.read(path)
abort "native probe evidence contains BLOCKED result" if content.match?(/^- .*BLOCKED(?:；|:|\s|$)/i)
abort "native probe evidence must not contain credential-like text" if content.match?(/(?:access[_ -]?token|client[_ -]?secret|\bsecret\s*[:=]|password|Bearer\s+[A-Za-z0-9._-]+|sk_[A-Za-z0-9])/i)

required = { "iOS" => %w[Apple Google], "Android" => %w[Google] }
probe_records = []
required.each do |platform, providers|
  providers.each do |provider|
    line = content.lines.find { |candidate| candidate.match?(/^- #{Regexp.escape(platform)}：PASS；设备：.+；provider：#{provider}；eas_build_id：[A-Za-z0-9._-]+；app_build_id：[A-Za-z0-9._-]+；device_id_sha256：[a-f0-9]{64}；probe_id：[0-9a-f-]+；channel：(?:development|preview)$/i) }
    abort "#{platform} #{provider} PASS probe result is missing or malformed" unless line
    abort "#{platform} simulator/emulator evidence is forbidden" if line.match?(/simulator|emulator/i)
    probe_records << [platform, provider, line]
  end
end
email_line = content.lines.find { |candidate| candidate.match?(/^- (?:iOS|Android)：PASS；设备：.+；provider：Email；eas_build_id：[A-Za-z0-9._-]+；app_build_id：[A-Za-z0-9._-]+；device_id_sha256：[a-f0-9]{64}；probe_id：[0-9a-f-]+；channel：(?:development|preview)$/i) }
abort "Email PASS probe result is missing or malformed" unless email_line
abort "Email simulator/emulator evidence is forbidden" if email_line.match?(/simulator|emulator/i)
probe_records << [email_line.match(/^- (iOS|Android)：/)[1], "Email", email_line]

probe_ids = probe_records.map { |_platform, _provider, line| line.match(/probe_id：([^；\s]+)/)[1] }
abort "native login probe IDs must be unique" unless probe_ids.uniq.length == probe_ids.length

api_base = ENV.fetch("AURA_NATIVE_TEST_API_BASE_URL")
bearer = ENV.fetch("AURA_NATIVE_TEST_BEARER_TOKEN")
expected_eas_project_id = ENV.fetch("AURA_EAS_PROJECT_ID")
ENV.fetch("EXPO_TOKEN")
uri = URI.parse(api_base)
abort "native test API must use HTTPS or localhost" unless uri.scheme == "https" || %w[localhost 127.0.0.1].include?(uri.host)

probe_records.each do |platform, provider, line|
  eas_build_id = line.match(/eas_build_id：([A-Za-z0-9._-]+)/)[1]
  app_build_id = line.match(/app_build_id：([A-Za-z0-9._-]+)/)[1]
  device_id_hash = line.match(/device_id_sha256：([a-f0-9]{64})/)[1]
  probe_id = line.match(/probe_id：([^；\s]+)/)[1]
  stdout, _stderr, status = Open3.capture3("npx", "--yes", "eas-cli@16.17.4", "build:view", eas_build_id, "--json", "--non-interactive")
  abort "EAS build lookup failed for #{platform}" unless status.success?
  build = JSON.parse(stdout)
  abort "EAS project mismatch for #{platform}" unless build.fetch("projectId", build.dig("project", "id")) == expected_eas_project_id
  application_identifier = build.fetch("applicationIdentifier", build.fetch("bundleIdentifier", build.fetch("package", "")))
  abort "EAS application identifier mismatch for #{platform}" unless application_identifier == "com.aura.crystal"
  artifact_app_build_id = build.fetch("appBuildVersion", build.fetch("runtimeVersion", build.fetch("versionCode", build.fetch("buildNumber", "")))).to_s
  abort "EAS artifact app build ID mismatch for #{platform}" unless artifact_app_build_id == app_build_id
  abort "EAS build platform mismatch for #{platform}" unless build.fetch("platform").casecmp?(platform)
  abort "EAS build is not finished for #{platform}" unless %w[finished successful].include?(build.fetch("status").downcase)
  profile = build.fetch("buildProfile", build.fetch("profile", "")).downcase
  channel = build.fetch("channel", "").downcase
  abort "EAS build is not development/preview for #{platform}" unless %w[development preview].include?(profile) || %w[development preview].include?(channel)
  abort "EAS build is a simulator/emulator for #{platform}" if build.fetch("simulator", false) || build.fetch("isSimulator", false) || build.fetch("emulator", false) || build.fetch("isEmulator", false)

  config = Tempfile.create(["aura-native-probe-", ".curl"])
  begin
    normalized_platform = platform.downcase
    config.chmod(0o600)
    config.write("header = \"Authorization: Bearer #{bearer}\"\n")
    config.write("header = \"X-Native-Build-Id: #{app_build_id}\"\n")
    config.write("header = \"X-Native-Platform: #{normalized_platform}\"\n")
    config.write("header = \"X-Native-Device-Id-SHA256: #{device_id_hash}\"\n")
    config.write("header = \"X-Native-Is-Physical: true\"\n")
    config.flush
    url = "#{api_base.sub(%r{/$}, "")}/native/login-probes/#{probe_id}/verification"
    probe_stdout, _probe_stderr, probe_status = Open3.capture3("curl", "--fail", "--silent", "--show-error", "--config", config.path, url)
    abort "test API login probe lookup failed for #{provider}" unless probe_status.success?
    probe = JSON.parse(probe_stdout).fetch("data")
    abort "test API login probe mismatch for #{provider}" unless probe.fetch("provider") == provider && probe.fetch("result") == "PASS" && probe.fetch("app_build_id") == app_build_id && probe.fetch("platform") == normalized_platform && probe.fetch("device_id_sha256") == device_id_hash && probe.fetch("is_physical") == true
  ensure
    config.close
    File.unlink(config.path) if File.exist?(config.path)
  end
end

puts "native probe evidence valid"
