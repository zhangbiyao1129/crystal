#!/usr/bin/env ruby

path = ARGV.fetch(0)
content = File.read(path)
uuid_v7 = "[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}"

required = {
  "iOS" => %w[Apple Google],
  "Android" => %w[Google]
}
required.each do |platform, providers|
  providers.each do |provider|
    abort "missing #{platform} #{provider} login result" unless content.match?(/^- #{Regexp.escape(platform)}：PASS；设备：.+；provider：#{provider}；build_id：[A-Za-z0-9._-]+；channel：(?:development|preview)$/)
  end
end

%w[iOS Android].each do |platform|
  base = "设备：.+；build_id：[A-Za-z0-9._-]+；channel：(?:development|preview)"
  payment = content.lines.find { |line| line.match?(/^- #{platform}：PaymentSheet：PASS；#{base}；订单公开 ID：#{uuid_v7}$/i) }
  refresh = content.lines.find { |line| line.match?(/^- #{platform}：订单刷新：PASS；#{base}；订单公开 ID：#{uuid_v7}$/i) }
  abort "missing #{platform} PaymentSheet result" unless payment
  abort "missing #{platform} order refresh result" unless refresh
  payment_id = payment.match(/订单公开 ID：([^\s]+)$/i)[1]
  refresh_id = refresh.match(/订单公开 ID：([^\s]+)$/i)[1]
  abort "#{platform} PaymentSheet and refresh order IDs differ" unless payment_id.casecmp?(refresh_id)
  abort "missing #{platform} Push token result" unless content.match?(/^- #{platform}：Push token：PASS；#{base}$/)
end

abort "missing Email login result" unless content.match?(/^- (?:iOS|Android)：PASS；设备：.+；provider：Email；build_id：[A-Za-z0-9._-]+；channel：(?:development|preview)$/)
abort "native flow evidence must not contain credential-like text" if content.match?(/secret|password|sk_[A-Za-z0-9]|access[_ -]?token|bearer\s+[A-Za-z0-9._-]+/i)

puts "native flow evidence valid"
