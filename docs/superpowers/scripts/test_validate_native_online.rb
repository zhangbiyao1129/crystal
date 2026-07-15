require "minitest/autorun"
require "open3"
require "tmpdir"
require "yaml"

class ValidateNativeOnlineTest < Minitest::Test
  SCRIPT = File.expand_path("validate-native-online.rb", __dir__)
  CONTRACTS = File.expand_path("../contracts", __dir__)
  IOS_ORDER_ID = "018f0f9e-7b0a-7c11-8fd2-111111111111"
  ANDROID_ORDER_ID = "018f0f9e-7b0a-7c11-8fd2-222222222222"

  def test_rejects_missing_online_verification
    Dir.mktmpdir do |dir|
      path = File.join(dir, "U026.md")
      File.write(path, "- iOS：PASS\n")
      _out, _err, status = Open3.capture3("ruby", SCRIPT, path)
      refute status.success?
    end
  end

  def test_requires_native_association_fields_in_sql_and_openapi_contracts
    schema = File.read(File.join(CONTRACTS, "schema-contract.sql"))
    openapi = File.read(File.join(CONTRACTS, "openapi.yaml"))

    assert_includes schema, "native_build_id text"
    assert_includes schema, "native_platform text"
    assert_includes schema, "CHECK ((native_build_id IS NULL) = (native_platform IS NULL))"
    assert_equal 2, openapi.scan("dependentRequired: { native_build_id: [native_platform], native_platform: [native_build_id] }").length
  end

  def test_requires_explicit_eas_metadata_order_association
    source = File.read(SCRIPT)

    assert_includes source, 'metadata = build.fetch("metadata")'
    assert_includes source, 'metadata.key?("native_test_order_id")'
    refute_includes source, 'fetch("native_test_order_id", order_id)'
  end
end
