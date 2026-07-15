#!/usr/bin/env ruby

path = ARGV.fetch(0)
content = File.read(path)

abort "native probe evidence must not contain credential-like text" if content.match?(/(?:access[_ -]?token|client[_ -]?secret|\bsecret\s*[:=]|password|Bearer\s+[A-Za-z0-9._-]+|sk_[A-Za-z0-9])/i)

required = {
  "iOS" => %w[Apple Google],
  "Android" => %w[Google]
}

required.each do |platform, providers|
  providers.each do |provider|
    line = content.lines.find { |candidate| candidate.match?(/^- #{Regexp.escape(platform)}：PASS；设备：.+；provider：#{provider}；build_id：[A-Za-z0-9._-]+；channel：(?:development|preview)$/) }
    abort "#{platform} #{provider} PASS probe result is missing or malformed" unless line
  end
end

email_line = content.lines.find { |candidate| candidate.match?(/^- (?:iOS|Android)：PASS；设备：.+；provider：Email；build_id：[A-Za-z0-9._-]+；channel：(?:development|preview)$/) }
abort "Email PASS probe result is missing or malformed" unless email_line

puts "native probe evidence valid"
