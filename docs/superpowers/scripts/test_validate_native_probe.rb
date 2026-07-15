require "minitest/autorun"
require "open3"
require "tmpdir"

class ValidateNativeProbeTest < Minitest::Test
  SCRIPT = File.expand_path("validate-native-probe.rb", __dir__)

  def run_probe(text)
    Dir.mktmpdir do |dir|
      evidence = File.join(dir, "U003.md")
      File.write(evidence, text)
      yield Open3.capture3("ruby", SCRIPT, evidence)
    end
  end

  def test_rejects_missing_platform_result
    run_probe("## 原生登录探针\n- iOS：PASS\n") { |_out, _err, status| refute status.success? }
  end

  def test_rejects_email_only_provider_results
    run_probe(<<~MARKDOWN) { |_out, _err, status|
      ## 原生登录探针
      - iOS：PASS；设备：iPhone；provider：Email；build_id：ios-123；channel：development
      - Android：PASS；设备：Pixel；provider：Email；build_id：android-123；channel：preview
    MARKDOWN
      refute status.success?
    }
  end

  def test_rejects_android_apple_as_required_provider
    run_probe(<<~MARKDOWN) { |_out, _err, status|
      ## 原生登录探针
      - iOS：PASS；设备：iPhone；provider：Apple；build_id：ios-123；channel：development
      - iOS：PASS；设备：iPhone；provider：Google；build_id：ios-123；channel：development
      - iOS：PASS；设备：iPhone；provider：Email；build_id：ios-123；channel：development
      - Android：PASS；设备：Pixel；provider：Apple；build_id：android-123；channel：preview
      - Android：PASS；设备：Pixel；provider：Email；build_id：android-123；channel：preview
    MARKDOWN
      refute status.success?
    }
  end

  def test_rejects_missing_google_result
    run_probe(<<~MARKDOWN) { |_out, _err, status|
      ## 原生登录探针
      - iOS：PASS；设备：iPhone；provider：Apple；build_id：ios-123；channel：development
      - Android：PASS；设备：Pixel；provider：Apple；build_id：android-123；channel：preview
      - iOS：PASS；设备：iPhone；provider：Email；build_id：ios-123；channel：development
    MARKDOWN
      refute status.success?
    }
  end

  def test_rejects_expo_go_channel
    run_probe(<<~MARKDOWN) { |_out, _err, status|
      ## 原生登录探针
      - iOS：PASS；设备：iPhone；provider：Apple；build_id：ios-123；channel：expo-go
      - iOS：PASS；设备：iPhone；provider：Google；build_id：ios-123；channel：development
      - Android：PASS；设备：Pixel；provider：Google；build_id：android-123；channel：development
      - iOS：PASS；设备：iPhone；provider：Email；build_id：ios-123；channel：development
    MARKDOWN
      refute status.success?
    }
  end

  def test_rejects_secret_outside_matching_lines
    run_probe(<<~MARKDOWN) { |_out, _err, status|
      ## 原生登录探针
      - iOS：PASS；设备：iPhone；provider：Apple；build_id：ios-123；channel：development
      - iOS：PASS；设备：iPhone；provider：Google；build_id：ios-123；channel：development
      - Android：PASS；设备：Pixel；provider：Google；build_id：android-123；channel：preview
      - iOS：PASS；设备：iPhone；provider：Email；build_id：ios-123；channel：development
      备注：secret: deliberately-invalid-test-secret
    MARKDOWN
      refute status.success?
    }
  end

  def test_accepts_push_token_status_text
    evidence = <<~MARKDOWN
      ## 原生登录探针
      - iOS：PASS；设备：iPhone；provider：Apple；build_id：ios-123；channel：development
      - iOS：PASS；设备：iPhone；provider：Google；build_id：ios-123；channel：development
      - Android：PASS；设备：Pixel；provider：Google；build_id：android-123；channel：preview
      - Android：PASS；设备：Pixel；provider：Email；build_id：android-123；channel：preview
      - iOS：Push token：PASS
    MARKDOWN
    run_probe(evidence) { |_out, _err, status| assert status.success? }
  end

  def test_accepts_platform_matrix_and_email_probe
    run_probe(<<~MARKDOWN) { |_out, _err, status|
      ## 原生登录探针
      - iOS：PASS；设备：iPhone；provider：Apple；build_id：ios-123；channel：development
      - iOS：PASS；设备：iPhone；provider：Google；build_id：ios-123；channel：development
      - Android：PASS；设备：Pixel；provider：Google；build_id：android-123；channel：preview
      - Android：PASS；设备：Pixel；provider：Email；build_id：android-123；channel：preview
    MARKDOWN
      assert status.success?
    }
  end
end
