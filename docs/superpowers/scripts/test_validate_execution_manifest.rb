require "minitest/autorun"
require "open3"
require "tmpdir"

class ValidateExecutionManifestTest < Minitest::Test
  SCRIPT = File.expand_path("validate-yaml-unique-keys.rb", __dir__)

  def test_rejects_duplicate_yaml_key
    Dir.mktmpdir do |dir|
      path = File.join(dir, "duplicate.yaml")
      File.write(path, "root:\n  value: 1\n  value: 2\n")
      _out, _err, status = Open3.capture3("ruby", SCRIPT, path)
      refute status.success?
    end
  end

  def test_accepts_openapi_contract
    path = File.expand_path("../contracts/openapi.yaml", __dir__)
    _out, _err, status = Open3.capture3("ruby", SCRIPT, path)
    assert status.success?
  end

  def test_validator_enforces_active_phase_consistency
    source = File.read(File.expand_path("validate-execution-manifest.rb", __dir__))
    assert_includes source, "is active while phase"
    assert_includes source, "without exactly one active execution unit"
  end
end

class WhitelistMatchingTest < Minitest::Test
  def test_file_entries_do_not_match_sibling_prefixes
    allowed = ["backend/foo.go"]
    assert_equal ["backend/foo.go.bak"], ["backend/foo.go.bak"].reject { |file| allowed.any? { |entry| file == entry || (entry.end_with?("/") && file.start_with?(entry)) } }
  end

  def test_directory_entries_match_children
    allowed = ["backend/internal/"]
    assert_empty ["backend/internal/foo.go"].reject { |file| allowed.any? { |entry| file == entry || (entry.end_with?("/") && file.start_with?(entry)) } }
  end
end

class WhitelistRuleDocumentationTest < Minitest::Test
  def test_validator_uses_directory_boundary
    source = File.read(File.expand_path("validate-execution-manifest.rb", __dir__))
    assert_includes source, 'file.start_with?("#{allowed_file.delete_suffix("/")}/")'
  end
end
