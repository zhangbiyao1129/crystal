#!/usr/bin/env ruby
require "psych"

class DuplicateKeyDetector < Psych::TreeBuilder
  def initialize
    super
    @mapping_keys = []
    @mapping_key = []
  end

  def start_mapping(anchor, tag, implicit, style)
    super
    @mapping_keys << {}
    @mapping_key << true
  end

  def scalar(value, anchor, tag, plain, quoted, style)
    if @mapping_key.last
      abort "duplicate YAML key: #{value}" if @mapping_keys.last.key?(value)
      @mapping_keys.last[value] = true
    end
    super
    @mapping_key[-1] = !@mapping_key.last unless @mapping_key.empty?
  end

  def end_mapping
    super
    @mapping_keys.pop
    @mapping_key.pop
    @mapping_key[-1] = !@mapping_key.last unless @mapping_key.empty?
  end

  def start_sequence(anchor, tag, implicit, style)
    super
    @mapping_key[-1] = false unless @mapping_key.empty?
  end

  def end_sequence
    super
    @mapping_key[-1] = true unless @mapping_key.empty?
  end
end

ARGV.each do |path|
  builder = DuplicateKeyDetector.new
  parser = Psych::Parser.new(builder)
  parser.parse(File.read(path), path)
end
puts "YAML keys unique"
