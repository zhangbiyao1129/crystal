require "minitest/autorun"
require "open3"
require "tmpdir"

class ValidateNativeProbeTest < Minitest::Test
  SCRIPT = File.expand_path("validate-native-probe.rb", __dir__)

  def test_rejects_missing_platform_result
    Dir.mktmpdir do |dir|
      evidence = File.join(dir, "U003.md")
      File.write(evidence, "## 原生登录探针\n- iOS：PASS\n")
      _out, _err, status = Open3.capture3("ruby", SCRIPT, evidence)
      refute status.success?
    end
  end

  def test_accepts_two_platform_results_without_secrets
    Dir.mktmpdir do |dir|
      evidence = File.join(dir, "U003.md")
      File.write(evidence, <<~MARKDOWN)
        ## 原生登录探针
        - iOS：PASS；设备：iPhone；provider：Apple
        - Android：PASS；设备：Pixel；provider：Google
      MARKDOWN
      _out, _err, status = Open3.capture3("ruby", SCRIPT, evidence)
      assert status.success?
    end
  end
end
