#!/usr/bin/env ruby

path = ARGV.fetch(0)
content = File.read(path)
abort "provider inventory contains credential-like text" if content.match?(/(?:access[_ -]?token|api[_ -]?key|client[_ -]?secret|\bsecret\s*[:=]|password|bearer\s+[A-Za-z0-9._-]+|sk_[A-Za-z0-9])/i)

providers = %w[Clerk Stripe Resend R2 AppleDeveloper GoogleCloud GooglePlay]
providers.each do |provider|
  line = content.lines.find do |candidate|
    candidate.match?(/^- #{provider}：owner：[^；\s][^；]*；test：ready；production：ready；identifier：[^；\s][^；]*$/)
  end
  abort "#{provider} inventory is missing, unowned, blocked, or malformed" unless line
end

puts "provider inventory valid"
