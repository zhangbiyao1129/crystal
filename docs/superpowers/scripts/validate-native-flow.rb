#!/usr/bin/env ruby

path = ARGV.fetch(0)
content = File.read(path)
abort "native flow evidence contains BLOCKED result" if content.match?(/^- .*BLOCKED\b/i)
uuid_v7 = "[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}"

required = {
  "iOS" => %w[Apple Google],
  "Android" => %w[Google]
}
required.each do |platform, providers|
  providers.each do |provider|
    abort "missing #{platform} #{provider} login result" unless content.match?(/^- #{Regexp.escape(platform)}：PASS；设备：.+；provider：#{provider}；eas_build_id：[A-Za-z0-9._-]+；app_build_id：[A-Za-z0-9._-]+；device_id_sha256：[a-f0-9]{64}；probe_id：#{uuid_v7}；channel：(?:development|preview)$/)
  end
end

%w[iOS Android].each do |platform|
  base = "设备：.+；app_build_id：[A-Za-z0-9._-]+；channel：(?:development|preview)"
  payment = content.lines.find { |line| line.match?(/^- #{platform}：PaymentSheet：PASS；#{base}；订单公开 ID：#{uuid_v7}$/i) }
  refresh = content.lines.find { |line| line.match?(/^- #{platform}：订单刷新：PASS；#{base}；订单公开 ID：#{uuid_v7}$/i) }
  abort "missing #{platform} PaymentSheet result" unless payment
  abort "missing #{platform} order refresh result" unless refresh
  payment_id = payment.match(/订单公开 ID：([^\s]+)$/i)[1]
  refresh_id = refresh.match(/订单公开 ID：([^\s]+)$/i)[1]
  payment_build_id = payment.match(/app_build_id：([A-Za-z0-9._-]+)/i)[1]
  refresh_build_id = refresh.match(/app_build_id：([A-Za-z0-9._-]+)/i)[1]
  provider_probe_ids = {}
  provider_build_ids = required.fetch(platform).map do |provider|
    login = content.lines.find { |line| line.match?(/^- #{Regexp.escape(platform)}：PASS；设备：.+；provider：#{provider}；eas_build_id：[A-Za-z0-9._-]+；app_build_id：[A-Za-z0-9._-]+；device_id_sha256：[a-f0-9]{64}；probe_id：#{uuid_v7}；channel：(?:development|preview)$/) }
    provider_probe_ids[provider] = login.match(/probe_id：([^；\s]+)/)[1]
    login.match(/app_build_id：([A-Za-z0-9._-]+)/)[1]
  end
  online = content.lines.find { |line| line.match?(/^- online verification：PASS；ios_eas_build_id：[A-Za-z0-9._-]+；ios_app_build_id：[A-Za-z0-9._-]+；ios_order_id：#{uuid_v7}；ios_device_id_sha256：[a-f0-9]{64}；ios_apple_probe_id：#{uuid_v7}；ios_google_probe_id：#{uuid_v7}；email_probe_platform：(?:ios|android)；email_probe_id：#{uuid_v7}；ios_payment_step_id：#{uuid_v7}；ios_refresh_step_id：#{uuid_v7}；ios_push_delivery_id：#{uuid_v7}；android_eas_build_id：[A-Za-z0-9._-]+；android_app_build_id：[A-Za-z0-9._-]+；android_order_id：#{uuid_v7}；android_device_id_sha256：[a-f0-9]{64}；android_google_probe_id：#{uuid_v7}；android_payment_step_id：#{uuid_v7}；android_refresh_step_id：#{uuid_v7}；android_push_delivery_id：#{uuid_v7}$/i) }
  abort "missing #{platform} online verification result" unless online
  online_platform = platform.downcase
  abort "#{platform} provider probe IDs must be unique" unless provider_probe_ids.values.uniq.length == provider_probe_ids.length
  provider_probe_ids.each do |provider, probe_id|
    online_field = "#{online_platform}_#{provider.downcase}_probe_id"
    abort "#{platform} #{provider} probe ID differs from online verification" unless online.match(/#{online_field}：#{Regexp.escape(probe_id)}(?:；|$)/i)
  end
  abort "#{platform} provider login build IDs differ" unless provider_build_ids.uniq == [payment_build_id]
  abort "#{platform} PaymentSheet and refresh order IDs differ" unless payment_id.casecmp?(refresh_id)
  abort "#{platform} PaymentSheet and refresh build IDs differ" unless payment_build_id == refresh_build_id
  online_build_id = online.match(/#{online_platform}_app_build_id：([A-Za-z0-9._-]+)/i)[1]
  online_order_id = online.match(/#{online_platform}_order_id：([^；\s]+)/i)[1]
  abort "#{platform} flow and online order IDs differ" unless payment_id.casecmp?(online_order_id)
  abort "#{platform} flow and online build IDs differ" unless payment_build_id == online_build_id
  push = content.lines.find { |line| line.match?(/^- #{platform}：Push token：PASS；#{base}$/) }
  abort "missing #{platform} Push token result" unless push
  push_build_id = push.match(/app_build_id：([A-Za-z0-9._-]+)/i)[1]
  abort "#{platform} Push token build ID differs" unless push_build_id == payment_build_id
end

online = content.lines.find { |line| line.start_with?("- online verification：PASS；") }
abort "missing online verification result" unless online

email_line = content.lines.find { |line| line.match?(/^- (?:iOS|Android)：PASS；设备：.+；provider：Email；eas_build_id：[A-Za-z0-9._-]+；app_build_id：[A-Za-z0-9._-]+；device_id_sha256：[a-f0-9]{64}；probe_id：#{uuid_v7}；channel：(?:development|preview)$/) }
abort "missing Email login result" unless email_line
email_platform = email_line.match(/^- (iOS|Android)：/)[1]
email_build_id = email_line.match(/app_build_id：([A-Za-z0-9._-]+)/)[1]
email_probe_id = email_line.match(/probe_id：([^；\s]+)/)[1]
online_email_platform = online.match(/email_probe_platform：(ios|android)/i)[1]
online_email_probe_id = online.match(/email_probe_id：([^；\s]+)/i)[1]
abort "Email login platform differs from online verification" unless email_platform.downcase == online_email_platform
abort "Email probe ID differs from online verification" unless email_probe_id.casecmp?(online_email_probe_id)
email_payment = content.lines.find { |line| line.match?(/^- #{email_platform}：PaymentSheet：PASS；/) }
email_payment_build_id = email_payment.match(/app_build_id：([A-Za-z0-9._-]+)/)[1]
abort "Email login build ID differs from #{email_platform} payment build" unless email_build_id == email_payment_build_id
abort "native flow evidence must not contain credential-like text" if content.match?(/secret|password|sk_[A-Za-z0-9]|access[_ -]?token|bearer\s+[A-Za-z0-9._-]+/i)

puts "native flow evidence valid"
