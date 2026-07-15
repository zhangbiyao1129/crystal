require "minitest/autorun"
require "open3"
require "tmpdir"

class ValidateNativeProbeTest < Minitest::Test
  SCRIPT = File.expand_path("validate-native-probe.rb", __dir__)

  def run_probe(text)
    Dir.mktmpdir do |dir|
      evidence = File.join(dir, "U003.md")
      File.write(evidence, text)
      bin = File.join(dir, "bin")
      Dir.mkdir(bin)
      File.write(File.join(bin, "npx"), <<~SH)
        #!/bin/sh
        case "$*" in
          *android-123*) echo '{"platform":"android","status":"finished","buildProfile":"preview","projectId":"aura-project","applicationIdentifier":"com.aura.crystal","appBuildVersion":"android-app"}' ;;
          *) echo '{"platform":"ios","status":"finished","buildProfile":"development","projectId":"aura-project","applicationIdentifier":"com.aura.crystal","appBuildVersion":"ios-app"}' ;;
        esac
      SH
      File.chmod(0o755, File.join(bin, "npx"))
      File.write(File.join(bin, "curl"), <<~SH)
        #!/bin/sh
        config=""
        url=""
        while [ "$1" != "" ]; do
          if [ "$1" = "--config" ]; then config="$2"; shift 2; continue; fi
          url="$1"
          shift
        done
        case "$url:$(cat "$config")" in
          *333333333333*ios-app*) echo '{"data":{"provider":"Apple","result":"PASS","app_build_id":"ios-app","platform":"ios","device_id_sha256":"#{'a' * 64}","is_physical":true}}' ;;
          *444444444444*ios-app*) echo '{"data":{"provider":"Google","result":"PASS","app_build_id":"ios-app","platform":"ios","device_id_sha256":"#{'a' * 64}","is_physical":true}}' ;;
          *555555555555*ios-app*) echo '{"data":{"provider":"Email","result":"PASS","app_build_id":"ios-app","platform":"ios","device_id_sha256":"#{'a' * 64}","is_physical":true}}' ;;
          *777777777777*android-app*) echo '{"data":{"provider":"Google","result":"PASS","app_build_id":"android-app","platform":"android","device_id_sha256":"#{'b' * 64}","is_physical":true}}' ;;
          *888888888888*android-app*) echo '{"data":{"provider":"Email","result":"PASS","app_build_id":"android-app","platform":"android","device_id_sha256":"#{'b' * 64}","is_physical":true}}' ;;
          *) exit 1 ;;
        esac
      SH
      File.chmod(0o755, File.join(bin, "curl"))
      env = { "PATH" => "#{bin}:#{ENV.fetch("PATH")}", "AURA_NATIVE_TEST_API_BASE_URL" => "https://api.example.test", "AURA_NATIVE_TEST_BEARER_TOKEN" => "test-token", "AURA_EAS_PROJECT_ID" => "aura-project", "EXPO_TOKEN" => "test-expo-token" }
      yield Open3.capture3(env, "ruby", SCRIPT, evidence)
    end
  end

  def test_rejects_missing_platform_result
    run_probe("## 原生登录探针\n- iOS：PASS\n") { |_out, _err, status| refute status.success? }
  end

  def test_rejects_email_only_provider_results
    run_probe(<<~MARKDOWN) { |_out, _err, status|
      ## 原生登录探针
      - iOS：PASS；设备：iPhone；provider：Email；eas_build_id：ios-123；app_build_id：ios-app；device_id_sha256：aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa；probe_id：018f0f9e-7b0a-7c11-8fd2-333333333333；channel：development
      - Android：PASS；设备：Pixel；provider：Email；eas_build_id：android-123；app_build_id：android-app；device_id_sha256：bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb；probe_id：018f0f9e-7b0a-7c11-8fd2-777777777777；channel：preview
    MARKDOWN
      refute status.success?
    }
  end

  def test_rejects_android_apple_as_required_provider
    run_probe(<<~MARKDOWN) { |_out, _err, status|
      ## 原生登录探针
      - iOS：PASS；设备：iPhone；provider：Apple；eas_build_id：ios-123；app_build_id：ios-app；device_id_sha256：aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa；probe_id：018f0f9e-7b0a-7c11-8fd2-333333333333；channel：development
      - iOS：PASS；设备：iPhone；provider：Google；eas_build_id：ios-123；app_build_id：ios-app；device_id_sha256：aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa；probe_id：018f0f9e-7b0a-7c11-8fd2-333333333333；channel：development
      - iOS：PASS；设备：iPhone；provider：Email；eas_build_id：ios-123；app_build_id：ios-app；device_id_sha256：aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa；probe_id：018f0f9e-7b0a-7c11-8fd2-333333333333；channel：development
      - Android：PASS；设备：Pixel；provider：Apple；eas_build_id：android-123；app_build_id：android-app；device_id_sha256：bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb；probe_id：018f0f9e-7b0a-7c11-8fd2-777777777777；channel：preview
      - Android：PASS；设备：Pixel；provider：Email；eas_build_id：android-123；app_build_id：android-app；device_id_sha256：bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb；probe_id：018f0f9e-7b0a-7c11-8fd2-777777777777；channel：preview
    MARKDOWN
      refute status.success?
    }
  end

  def test_rejects_missing_google_result
    run_probe(<<~MARKDOWN) { |_out, _err, status|
      ## 原生登录探针
      - iOS：PASS；设备：iPhone；provider：Apple；eas_build_id：ios-123；app_build_id：ios-app；device_id_sha256：aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa；probe_id：018f0f9e-7b0a-7c11-8fd2-333333333333；channel：development
      - Android：PASS；设备：Pixel；provider：Apple；eas_build_id：android-123；app_build_id：android-app；device_id_sha256：bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb；probe_id：018f0f9e-7b0a-7c11-8fd2-777777777777；channel：preview
      - iOS：PASS；设备：iPhone；provider：Email；eas_build_id：ios-123；app_build_id：ios-app；device_id_sha256：aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa；probe_id：018f0f9e-7b0a-7c11-8fd2-333333333333；channel：development
    MARKDOWN
      refute status.success?
    }
  end

  def test_rejects_expo_go_channel
    run_probe(<<~MARKDOWN) { |_out, _err, status|
      ## 原生登录探针
      - iOS：PASS；设备：iPhone；provider：Apple；eas_build_id：ios-123；app_build_id：ios-app；device_id_sha256：aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa；probe_id：018f0f9e-7b0a-7c11-8fd2-333333333333；channel：expo-go
      - iOS：PASS；设备：iPhone；provider：Google；eas_build_id：ios-123；app_build_id：ios-app；device_id_sha256：aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa；probe_id：018f0f9e-7b0a-7c11-8fd2-333333333333；channel：development
      - Android：PASS；设备：Pixel；provider：Google；eas_build_id：android-123；app_build_id：android-app；device_id_sha256：bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb；probe_id：018f0f9e-7b0a-7c11-8fd2-777777777777；channel：development
      - iOS：PASS；设备：iPhone；provider：Email；eas_build_id：ios-123；app_build_id：ios-app；device_id_sha256：aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa；probe_id：018f0f9e-7b0a-7c11-8fd2-333333333333；channel：development
    MARKDOWN
      refute status.success?
    }
  end

  def test_rejects_secret_outside_matching_lines
    run_probe(<<~MARKDOWN) { |_out, _err, status|
      ## 原生登录探针
      - iOS：PASS；设备：iPhone；provider：Apple；eas_build_id：ios-123；app_build_id：ios-app；device_id_sha256：aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa；probe_id：018f0f9e-7b0a-7c11-8fd2-333333333333；channel：development
      - iOS：PASS；设备：iPhone；provider：Google；eas_build_id：ios-123；app_build_id：ios-app；device_id_sha256：aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa；probe_id：018f0f9e-7b0a-7c11-8fd2-333333333333；channel：development
      - Android：PASS；设备：Pixel；provider：Google；eas_build_id：android-123；app_build_id：android-app；device_id_sha256：bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb；probe_id：018f0f9e-7b0a-7c11-8fd2-777777777777；channel：preview
      - iOS：PASS；设备：iPhone；provider：Email；eas_build_id：ios-123；app_build_id：ios-app；device_id_sha256：aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa；probe_id：018f0f9e-7b0a-7c11-8fd2-333333333333；channel：development
      备注：secret: deliberately-invalid-test-secret
    MARKDOWN
      refute status.success?
    }
  end

  def test_rejects_simulator_evidence
    run_probe(<<~MARKDOWN) { |_out, _err, status|
      ## 原生登录探针
      - iOS：PASS；设备：iOS Simulator；provider：Apple；eas_build_id：ios-123；app_build_id：ios-app；device_id_sha256：aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa；probe_id：018f0f9e-7b0a-7c11-8fd2-333333333333；channel：development
      - iOS：PASS；设备：iOS Simulator；provider：Google；eas_build_id：ios-123；app_build_id：ios-app；device_id_sha256：aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa；probe_id：018f0f9e-7b0a-7c11-8fd2-333333333333；channel：development
      - Android：PASS；设备：Android Emulator；provider：Google；eas_build_id：android-123；app_build_id：android-app；device_id_sha256：bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb；probe_id：018f0f9e-7b0a-7c11-8fd2-777777777777；channel：preview
      - Android：PASS；设备：Android Emulator；provider：Email；eas_build_id：android-123；app_build_id：android-app；device_id_sha256：bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb；probe_id：018f0f9e-7b0a-7c11-8fd2-777777777777；channel：preview
    MARKDOWN
      refute status.success?
    }
  end

  def test_rejects_pass_and_blocked_conflict
    evidence = <<~MARKDOWN
      ## 原生登录探针
      - iOS：PASS；设备：iPhone；provider：Apple；eas_build_id：ios-123；app_build_id：ios-app；device_id_sha256：aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa；probe_id：018f0f9e-7b0a-7c11-8fd2-333333333333；channel：development
      - iOS：PASS；设备：iPhone；provider：Google；eas_build_id：ios-123；app_build_id：ios-app；device_id_sha256：aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa；probe_id：018f0f9e-7b0a-7c11-8fd2-444444444444；channel：development
      - Android：PASS；设备：Pixel；provider：Google；eas_build_id：android-123；app_build_id：android-app；device_id_sha256：bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb；probe_id：018f0f9e-7b0a-7c11-8fd2-777777777777；channel：preview
      - Android：PASS；设备：Pixel；provider：Email；eas_build_id：android-123；app_build_id：android-app；device_id_sha256：bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb；probe_id：018f0f9e-7b0a-7c11-8fd2-888888888888；channel：preview
      - iOS Apple：BLOCKED；缺少有效 callback
    MARKDOWN
    run_probe(evidence) { |_out, _err, status| refute status.success? }
  end

  def test_accepts_push_token_status_text
    evidence = complete_probe
    run_probe(evidence) { |_out, _err, status| assert status.success? }
  end

  def complete_probe
    <<~MARKDOWN
      ## 原生登录探针
      - iOS：PASS；设备：iPhone；provider：Apple；eas_build_id：ios-123；app_build_id：ios-app；device_id_sha256：aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa；probe_id：018f0f9e-7b0a-7c11-8fd2-333333333333；channel：development
      - iOS：PASS；设备：iPhone；provider：Google；eas_build_id：ios-123；app_build_id：ios-app；device_id_sha256：aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa；probe_id：018f0f9e-7b0a-7c11-8fd2-444444444444；channel：development
      - Android：PASS；设备：Pixel；provider：Google；eas_build_id：android-123；app_build_id：android-app；device_id_sha256：bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb；probe_id：018f0f9e-7b0a-7c11-8fd2-777777777777；channel：preview
      - Android：PASS；设备：Pixel；provider：Email；eas_build_id：android-123；app_build_id：android-app；device_id_sha256：bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb；probe_id：018f0f9e-7b0a-7c11-8fd2-888888888888；channel：preview
      - iOS：Push token：PASS
    MARKDOWN
  end

  def test_accepts_platform_matrix_and_email_probe
    run_probe(<<~MARKDOWN) { |_out, _err, status|
      ## 原生登录探针
      - iOS：PASS；设备：iPhone；provider：Apple；eas_build_id：ios-123；app_build_id：ios-app；device_id_sha256：aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa；probe_id：018f0f9e-7b0a-7c11-8fd2-333333333333；channel：development
      - iOS：PASS；设备：iPhone；provider：Google；eas_build_id：ios-123；app_build_id：ios-app；device_id_sha256：aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa；probe_id：018f0f9e-7b0a-7c11-8fd2-444444444444；channel：development
      - Android：PASS；设备：Pixel；provider：Google；eas_build_id：android-123；app_build_id：android-app；device_id_sha256：bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb；probe_id：018f0f9e-7b0a-7c11-8fd2-777777777777；channel：preview
      - Android：PASS；设备：Pixel；provider：Email；eas_build_id：android-123；app_build_id：android-app；device_id_sha256：bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb；probe_id：018f0f9e-7b0a-7c11-8fd2-888888888888；channel：preview
    MARKDOWN
      assert status.success?
    }
  end
end
