#!/usr/bin/env ruby
require "psych"

def validate_node!(node)
  case node
  when Psych::Nodes::Mapping
    keys = {}
    node.children.each_slice(2) do |key, value|
      if key.is_a?(Psych::Nodes::Scalar)
        abort "duplicate YAML key: #{key.value}" if keys.key?(key.value)
        keys[key.value] = true
      end
      validate_node!(key)
      validate_node!(value)
    end
  when Psych::Nodes::Sequence, Psych::Nodes::Document, Psych::Nodes::Stream
    node.children.each { |child| validate_node!(child) }
  end
end

ARGV.each do |path|
  validate_node!(Psych.parse_stream(File.read(path), filename: path))
end
puts "YAML keys unique"
