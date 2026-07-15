#!/usr/bin/env ruby
require "json"
require "open3"
require "tempfile"
require "uri"

path = ARGV.fetch(0)
content = File.read(path)
line = content.lines.find { |candidate| candidate.start_with?("- online verification：PASS；") }
abort "missing native online verification identifiers" unless line

fields = line.strip.sub(/^- online verification：PASS；/, "").split("；").to_h { |entry| entry.split("：", 2) }
required_fields = %w[ios_eas_build_id ios_app_build_id ios_order_id ios_device_id_sha256 ios_apple_probe_id ios_google_probe_id email_probe_platform email_probe_id ios_payment_step_id ios_refresh_step_id ios_push_delivery_id android_eas_build_id android_app_build_id android_order_id android_device_id_sha256 android_google_probe_id android_payment_step_id android_refresh_step_id android_push_delivery_id]
abort "missing native online verification identifiers" unless required_fields.all? { |field| fields[field]&.match?(/\A[A-Za-z0-9._-]+\z/) }
ios_eas_build_id = fields.fetch("ios_eas_build_id")
ios_app_build_id = fields.fetch("ios_app_build_id")
ios_order_id = fields.fetch("ios_order_id")
ios_device_id_hash = fields.fetch("ios_device_id_sha256")
android_eas_build_id = fields.fetch("android_eas_build_id")
android_app_build_id = fields.fetch("android_app_build_id")
android_order_id = fields.fetch("android_order_id")
android_device_id_hash = fields.fetch("android_device_id_sha256")
uuid_v7 = /\A[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}\z/i
abort "native online verification requires UUIDv7 order IDs" unless ios_order_id.match?(uuid_v7) && android_order_id.match?(uuid_v7)

api_base = ENV.fetch("AURA_NATIVE_TEST_API_BASE_URL")
bearer = ENV.fetch("AURA_NATIVE_TEST_BEARER_TOKEN")
expected_eas_project_id = ENV.fetch("AURA_EAS_PROJECT_ID")
ENV.fetch("EXPO_TOKEN")
uri = URI.parse(api_base)
abort "native test API must use HTTPS or localhost" unless uri.scheme == "https" || %w[localhost 127.0.0.1].include?(uri.host)

{"ios" => [ios_eas_build_id, ios_app_build_id, ios_order_id, ios_device_id_hash], "android" => [android_eas_build_id, android_app_build_id, android_order_id, android_device_id_hash]}.each do |platform, (eas_build_id, app_build_id, order_id, device_id_hash)|
  stdout, _stderr, status = Open3.capture3("npx", "--yes", "eas-cli@16.17.4", "build:view", eas_build_id, "--json", "--non-interactive")
  abort "EAS build lookup failed for #{platform}" unless status.success?
  build = JSON.parse(stdout)
  abort "EAS project mismatch for #{platform}" unless build.fetch("projectId", build.dig("project", "id")) == expected_eas_project_id
  expected_application_identifier = "com.aura.crystal"
  application_identifier = build.fetch("applicationIdentifier", build.fetch("bundleIdentifier", build.fetch("package", "")))
  abort "EAS application identifier mismatch for #{platform}" unless application_identifier == expected_application_identifier
  artifact_app_build_id = build.fetch("appBuildVersion", build.fetch("runtimeVersion", build.fetch("versionCode", build.fetch("buildNumber", "")))).to_s
  abort "EAS artifact app build ID mismatch for #{platform}" unless artifact_app_build_id == app_build_id
  abort "EAS build platform mismatch for #{platform}" unless build.fetch("platform").downcase == platform
  abort "EAS build is not finished for #{platform}" unless %w[finished successful].include?(build.fetch("status").downcase)
  profile = build.fetch("buildProfile", build.fetch("profile", "")).downcase
  channel = build.fetch("channel", "").downcase
  abort "EAS build is not development/preview for #{platform}" unless %w[development preview].include?(profile) || %w[development preview].include?(channel)
  abort "EAS build is a simulator/emulator for #{platform}" if build.fetch("simulator", false) || build.fetch("isSimulator", false) || build.fetch("emulator", false) || build.fetch("isEmulator", false)
  url = "#{api_base.sub(%r{/$}, "")}/orders/#{order_id}"
  curl_config = Tempfile.create(["aura-native-order-", ".curl"])
  begin
    curl_config.chmod(0o600)
    curl_config.write("header = \"Authorization: Bearer #{bearer}\"\n")
    curl_config.write("header = \"X-Native-Build-Id: #{app_build_id}\"\n")
    curl_config.write("header = \"X-Native-Platform: #{platform}\"\n")
    curl_config.write("header = \"X-Native-Device-Id-SHA256: #{device_id_hash}\"\n")
    curl_config.write("header = \"X-Native-Is-Physical: true\"\n")
    curl_config.flush
    stdout, _stderr, status = Open3.capture3("curl", "--fail", "--silent", "--show-error", "--config", curl_config.path, url)
    abort "test API order lookup failed: #{order_id}" unless status.success?
    response = JSON.parse(stdout)
    abort "test API order mismatch: #{order_id}" unless response.dig("data", "id") == order_id
    abort "test API order is not paid: #{order_id}" unless %w[paid in_production shipped delivered].include?(response.dig("data", "status"))
    abort "test API native build association mismatch: #{order_id}" unless response.dig("data", "native_build_id") == app_build_id && response.dig("data", "native_platform") == platform
    abort "test API physical-device association mismatch: #{order_id}" unless response.dig("data", "native_device_id_sha256") == device_id_hash && response.dig("data", "native_is_physical") == true
    push_url = "#{api_base.sub(%r{/$}, "")}/devices/push-tokens/verification"
    push_stdout, _push_stderr, push_status = Open3.capture3("curl", "--fail", "--silent", "--show-error", "--config", curl_config.path, push_url)
    abort "test API push-token lookup failed for #{platform}" unless push_status.success?
    push_response = JSON.parse(push_stdout)
    abort "test API push token is not registered and enabled for #{platform}" unless push_response.dig("data", "registered") == true && push_response.dig("data", "enabled") == true

    login_probe_fields = platform == "ios" ? { "ios_apple_probe_id" => "Apple", "ios_google_probe_id" => "Google" } : { "android_google_probe_id" => "Google" }
    login_probe_fields["email_probe_id"] = "Email" if fields.fetch("email_probe_platform") == platform
    probe_ids = login_probe_fields.keys.map { |probe_field| fields.fetch(probe_field) }
    abort "native login probe IDs must be unique" unless probe_ids.uniq.length == probe_ids.length
    login_probe_fields.each do |probe_field, expected_provider|
      probe_url = "#{api_base.sub(%r{/$}, "")}/native/login-probes/#{fields.fetch(probe_field)}/verification"
      probe_stdout, _probe_stderr, probe_status = Open3.capture3("curl", "--fail", "--silent", "--show-error", "--config", curl_config.path, probe_url)
      abort "test API login probe lookup failed for #{probe_field}" unless probe_status.success?
      probe = JSON.parse(probe_stdout).fetch("data")
      abort "test API login probe mismatch for #{probe_field}" unless probe.fetch("provider") == expected_provider && probe.fetch("result") == "PASS" && probe.fetch("app_build_id") == app_build_id && probe.fetch("platform") == platform && probe.fetch("device_id_sha256") == device_id_hash && probe.fetch("is_physical") == true
    end
    { "#{platform}_payment_step_id" => "payment_sheet_completed", "#{platform}_refresh_step_id" => "paid_order_refreshed" }.each do |step_field, expected_step|
      step_url = "#{api_base.sub(%r{/$}, "")}/native/flow-steps/#{fields.fetch(step_field)}/verification"
      step_stdout, _step_stderr, step_status = Open3.capture3("curl", "--fail", "--silent", "--show-error", "--config", curl_config.path, step_url)
      abort "test API native flow step lookup failed for #{step_field}" unless step_status.success?
      step = JSON.parse(step_stdout).fetch("data")
      abort "test API native flow step mismatch for #{step_field}" unless step.fetch("order_id").casecmp?(order_id) && step.fetch("step") == expected_step && step.fetch("app_build_id") == app_build_id && step.fetch("platform") == platform && step.fetch("device_id_sha256") == device_id_hash && step.fetch("is_physical") == true
    end
    delivery_field = "#{platform}_push_delivery_id"
    delivery_url = "#{api_base.sub(%r{/$}, "")}/devices/push-deliveries/#{fields.fetch(delivery_field)}/verification"
    delivery_stdout, _delivery_stderr, delivery_status = Open3.capture3("curl", "--fail", "--silent", "--show-error", "--config", curl_config.path, delivery_url)
    abort "test API push delivery lookup failed for #{platform}" unless delivery_status.success?
    delivery = JSON.parse(delivery_stdout).fetch("data")
    abort "test API push delivery was not received for #{platform}" unless delivery.fetch("order_id").casecmp?(order_id) && delivery.fetch("ticket_status") == "ok" && delivery.fetch("receipt_status") == "ok" && delivery.fetch("device_confirmed") == true && delivery.fetch("delivered") == true && delivery.fetch("app_build_id") == app_build_id && delivery.fetch("platform") == platform && delivery.fetch("device_id_sha256") == device_id_hash

    invalid_config = Tempfile.create(["aura-native-invalid-", ".curl"])
    begin
      invalid_config.chmod(0o600)
      invalid_config.write("header = \"Authorization: Bearer #{bearer}\"\n")
      invalid_config.write("header = \"X-Native-Build-Id: forbidden-probe\"\n")
      invalid_config.write("header = \"X-Native-Platform: #{platform}\"\n")
      invalid_config.write("header = \"X-Native-Device-Id-SHA256: #{device_id_hash}\"\n")
      invalid_config.write("header = \"X-Native-Is-Physical: true\"\n")
      invalid_config.flush
      invalid_body = Tempfile.create(["aura-native-invalid-body-", ".json"])
      begin
        invalid_http, _invalid_stderr, invalid_status = Open3.capture3("curl", "--silent", "--show-error", "--config", invalid_config.path, "--output", invalid_body.path, "--write-out", "%{http_code}", url)
        invalid_body.rewind
        invalid_response = JSON.parse(invalid_body.read)
        abort "test API native build mismatch did not return 403 FORBIDDEN for #{platform}" unless invalid_status.success? && invalid_http == "403" && invalid_response.dig("error", "code") == "FORBIDDEN"
        invalid_body.truncate(0)
        invalid_body.rewind
        push_invalid_http, _push_invalid_stderr, push_invalid_status = Open3.capture3("curl", "--silent", "--show-error", "--config", invalid_config.path, "--output", invalid_body.path, "--write-out", "%{http_code}", push_url)
        invalid_body.rewind
        push_invalid_response = JSON.parse(invalid_body.read)
        abort "test API push-token mismatch did not return 403 FORBIDDEN for #{platform}" unless push_invalid_status.success? && push_invalid_http == "403" && push_invalid_response.dig("error", "code") == "FORBIDDEN"
      ensure
        invalid_body.close
        File.unlink(invalid_body.path) if File.exist?(invalid_body.path)
      end
    ensure
      invalid_config.close
      File.unlink(invalid_config.path) if File.exist?(invalid_config.path)
    end
  ensure
    curl_config.close
    File.unlink(curl_config.path) if File.exist?(curl_config.path)
  end
end

puts "native online evidence valid"
