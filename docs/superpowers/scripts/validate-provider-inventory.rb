#!/usr/bin/env ruby

path = ARGV.fetch(0)
content = File.read(path)
credential_pattern = /(?:access[_ -]?token|api[_ -]?key|client[_ -]?secret|secret[_ -]?access[_ -]?key|\bsecret\s*[:=：＝]|password|bearer\s+[A-Za-z0-9._-]+|sk_[A-Za-z0-9]|whsec_[A-Za-z0-9._-]+|\bre_[A-Za-z0-9._-]+|\brk_(?:live|test)_[A-Za-z0-9._-]+|\bpk_(?:live|test)_[A-Za-z0-9._-]+|GOCSPX-[A-Za-z0-9._-]+|-----BEGIN [A-Z ]*PRIVATE KEY-----)/i
abort "provider inventory contains credential-like text" if content.match?(credential_pattern)

providers = %w[Clerk Stripe Resend R2 AppleDeveloper GoogleCloud GooglePlay]
providers.each do |provider|
  declarations = content.lines.select { |candidate| candidate.start_with?("- #{provider}：") }
  match = declarations.first&.match(/^- #{provider}：owner：[a-z0-9][a-z0-9._\/-]*；test：ready；production：ready；identifier：([a-z0-9][a-z0-9._:\/-]*)$/)
  valid = declarations.length == 1 && match
  abort "#{provider} inventory is missing, duplicated, unowned, blocked, or malformed" unless valid
end

puts "provider inventory valid"
