#!/usr/bin/env ruby

path = ARGV.fetch(0)
content = File.read(path)

%w[iOS Android].each do |platform|
  line = content.lines.find { |candidate| candidate.match?(/^- #{Regexp.escape(platform)}：(?:PASS|BLOCKED)；设备：.+；provider：.+$/) }
  abort "#{platform} probe result is missing or malformed" unless line
  abort "#{platform} probe must not contain credential-like text" if line.match?(/token|secret|password|sk_[A-Za-z0-9]/i)
end

puts "native probe evidence valid"
