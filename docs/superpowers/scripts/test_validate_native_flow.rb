require "minitest/autorun"
require "open3"
require "tmpdir"

class ValidateNativeFlowTest < Minitest::Test
  SCRIPT = File.expand_path("validate-native-flow.rb", __dir__)
  IOS_ORDER = "018f0f9e-7b0a-7c11-8fd2-111111111111"
  ANDROID_ORDER = "018f0f9e-7b0a-7c11-8fd2-222222222222"

  def run_flow(text)
    Dir.mktmpdir do |dir|
      evidence = File.join(dir, "U026.md")
      File.write(evidence, text)
      yield Open3.capture3("ruby", SCRIPT, evidence)
    end
  end

  def login_lines
    <<~MARKDOWN
      - iOS：PASS；设备：iPhone；provider：Apple；eas_build_id：ios-eas；app_build_id：ios-123；device_id_sha256：aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa；probe_id：018f0f9e-7b0a-7c11-8fd2-333333333333；channel：development
      - iOS：PASS；设备：iPhone；provider：Google；eas_build_id：ios-eas；app_build_id：ios-123；device_id_sha256：aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa；probe_id：018f0f9e-7b0a-7c11-8fd2-444444444444；channel：development
      - iOS：PASS；设备：iPhone；provider：Email；eas_build_id：ios-eas；app_build_id：ios-123；device_id_sha256：aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa；probe_id：018f0f9e-7b0a-7c11-8fd2-555555555555；channel：development
      - Android：PASS；设备：Pixel；provider：Google；eas_build_id：android-eas；app_build_id：android-123；device_id_sha256：bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb；probe_id：018f0f9e-7b0a-7c11-8fd2-777777777777；channel：preview
    MARKDOWN
  end

  def complete_flow(ios_payment: IOS_ORDER, ios_refresh: IOS_ORDER, android_payment: ANDROID_ORDER, android_refresh: ANDROID_ORDER, ios_online: IOS_ORDER, android_online: ANDROID_ORDER)
    login_lines + <<~MARKDOWN
      - iOS：PaymentSheet：PASS；设备：iPhone；app_build_id：ios-123；channel：development；订单公开 ID：#{ios_payment}
      - iOS：订单刷新：PASS；设备：iPhone；app_build_id：ios-123；channel：development；订单公开 ID：#{ios_refresh}
      - iOS：Push token：PASS；设备：iPhone；app_build_id：ios-123；channel：development
      - Android：PaymentSheet：PASS；设备：Pixel；app_build_id：android-123；channel：preview；订单公开 ID：#{android_payment}
      - Android：订单刷新：PASS；设备：Pixel；app_build_id：android-123；channel：preview；订单公开 ID：#{android_refresh}
      - Android：Push token：PASS；设备：Pixel；app_build_id：android-123；channel：preview
      - online verification：PASS；ios_eas_build_id：ios-eas；ios_app_build_id：ios-123；ios_order_id：#{ios_online}；ios_device_id_sha256：#{'a' * 64}；ios_apple_probe_id：018f0f9e-7b0a-7c11-8fd2-333333333333；ios_google_probe_id：018f0f9e-7b0a-7c11-8fd2-444444444444；email_probe_platform：ios；email_probe_id：018f0f9e-7b0a-7c11-8fd2-555555555555；ios_payment_step_id：018f0f9e-7b0a-7c11-8fd2-999999999991；ios_refresh_step_id：018f0f9e-7b0a-7c11-8fd2-999999999992；ios_push_delivery_id：018f0f9e-7b0a-7c11-8fd2-666666666666；android_eas_build_id：android-eas；android_app_build_id：android-123；android_order_id：#{android_online}；android_device_id_sha256：#{'b' * 64}；android_google_probe_id：018f0f9e-7b0a-7c11-8fd2-777777777777；android_payment_step_id：018f0f9e-7b0a-7c11-8fd2-999999999993；android_refresh_step_id：018f0f9e-7b0a-7c11-8fd2-999999999994；android_push_delivery_id：018f0f9e-7b0a-7c11-8fd2-888888888888
    MARKDOWN
  end

  def test_rejects_login_only_evidence
    run_flow(login_lines) { |_out, _err, status| refute status.success? }
  end

  def test_rejects_missing_push_result
    run_flow(complete_flow.gsub(/^- Android：Push token.*\n/, "")) { |_out, _err, status| refute status.success? }
  end

  def test_rejects_missing_device_identifiers
    run_flow(complete_flow.gsub(/；设备：[^；]+/, "")) { |_out, _err, status| refute status.success? }
  end

  def test_rejects_non_uuid_v7_order_id
    run_flow(complete_flow(ios_payment: "ord-ios")) { |_out, _err, status| refute status.success? }
  end

  def test_rejects_payment_refresh_order_mismatch
    run_flow(complete_flow(ios_refresh: ANDROID_ORDER)) { |_out, _err, status| refute status.success? }
  end

  def test_rejects_flow_online_order_mismatch
    run_flow(complete_flow(ios_online: ANDROID_ORDER)) { |_out, _err, status| refute status.success? }
  end

  def test_rejects_login_payment_build_mismatch
    mismatched = complete_flow.sub("provider：Apple；eas_build_id：ios-eas；app_build_id：ios-123", "provider：Apple；build_id：ios-old")
    run_flow(mismatched) { |_out, _err, status| refute status.success? }
  end

  def test_rejects_email_build_mismatch
    mismatched = complete_flow.sub("provider：Email；eas_build_id：ios-eas；app_build_id：ios-123", "provider：Email；build_id：ios-old")
    run_flow(mismatched) { |_out, _err, status| refute status.success? }
  end

  def test_rejects_push_build_mismatch
    mismatched = complete_flow.sub("iOS：Push token：PASS；设备：iPhone；app_build_id：ios-123", "iOS：Push token：PASS；设备：iPhone；build_id：ios-old")
    run_flow(mismatched) { |_out, _err, status| refute status.success? }
  end

  def test_rejects_pass_and_blocked_conflict
    run_flow(complete_flow + "- iOS Apple：BLOCKED；缺少有效 callback\n") { |_out, _err, status| refute status.success? }
  end

  def test_accepts_complete_native_flow
    run_flow(complete_flow) { |out, err, status| assert status.success?, "stdout: #{out}\nstderr: #{err}" }
  end
end
