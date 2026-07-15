#!/usr/bin/env ruby
require "json"
require "open3"
require "uri"

path = ARGV.fetch(0)
content = File.read(path)
line = content.lines.find { |candidate| candidate.match?(/^- online verification：PASS；ios_build_id：[A-Za-z0-9._-]+；ios_order_id：[0-9a-f-]+；android_build_id：[A-Za-z0-9._-]+；android_order_id：[0-9a-f-]+$/i) }
abort "missing native online verification identifiers" unless line

match = line.match(/ios_build_id：([A-Za-z0-9._-]+)；ios_order_id：([0-9a-f-]+)；android_build_id：([A-Za-z0-9._-]+)；android_order_id：([0-9a-f-]+)$/i)
ios_build_id, ios_order_id, android_build_id, android_order_id = match.captures
uuid_v7 = /\A[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}\z/i
abort "native online verification requires UUIDv7 order IDs" unless ios_order_id.match?(uuid_v7) && android_order_id.match?(uuid_v7)

api_base = ENV.fetch("AURA_NATIVE_TEST_API_BASE_URL")
bearer = ENV.fetch("AURA_NATIVE_TEST_BEARER_TOKEN")
ENV.fetch("EXPO_TOKEN")
uri = URI.parse(api_base)
abort "native test API must use HTTPS or localhost" unless uri.scheme == "https" || %w[localhost 127.0.0.1].include?(uri.host)

{"ios" => [ios_build_id, ios_order_id], "android" => [android_build_id, android_order_id]}.each do |platform, (build_id, order_id)|
  stdout, _stderr, status = Open3.capture3("npx", "--yes", "eas-cli@16.17.4", "build:view", build_id, "--json", "--non-interactive")
  abort "EAS build lookup failed for #{platform}" unless status.success?
  build = JSON.parse(stdout)
  abort "EAS build platform mismatch for #{platform}" unless build.fetch("platform").downcase == platform
  abort "EAS build is not finished for #{platform}" unless %w[finished successful].include?(build.fetch("status").downcase)
  profile = build.fetch("buildProfile", build.fetch("profile", "")).downcase
  channel = build.fetch("channel", "").downcase
  abort "EAS build is not development/preview for #{platform}" unless %w[development preview].include?(profile) || %w[development preview].include?(channel)
  metadata = build.fetch("metadata")
  abort "EAS build metadata missing native_test_order_id for #{platform}" unless metadata.key?("native_test_order_id")
  abort "EAS build order association mismatch for #{platform}" unless metadata.fetch("native_test_order_id") == order_id

  url = "#{api_base.sub(%r{/$}, "")}/orders/#{order_id}"
  stdout, _stderr, status = Open3.capture3("curl", "--fail", "--silent", "--show-error", "-H", "Authorization: Bearer #{bearer}", "-H", "X-Native-Build-Id: #{build_id}", "-H", "X-Native-Platform: #{platform}", url)
  abort "test API order lookup failed: #{order_id}" unless status.success?
  response = JSON.parse(stdout)
  abort "test API order mismatch: #{order_id}" unless response.dig("data", "id") == order_id
  abort "test API native build association mismatch: #{order_id}" unless response.dig("data", "native_build_id") == build_id && response.dig("data", "native_platform") == platform
end

puts "native online evidence valid"
