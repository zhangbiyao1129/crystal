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
      - iOS：PASS；设备：iPhone；provider：Apple；build_id：ios-123；channel：development
      - iOS：PASS；设备：iPhone；provider：Google；build_id：ios-123；channel：development
      - iOS：PASS；设备：iPhone；provider：Email；build_id：ios-123；channel：development
      - Android：PASS；设备：Pixel；provider：Google；build_id：android-123；channel：preview
    MARKDOWN
  end

  def complete_flow(ios_payment: IOS_ORDER, ios_refresh: IOS_ORDER, android_payment: ANDROID_ORDER, android_refresh: ANDROID_ORDER)
    login_lines + <<~MARKDOWN
      - iOS：PaymentSheet：PASS；设备：iPhone；build_id：ios-123；channel：development；订单公开 ID：#{ios_payment}
      - iOS：订单刷新：PASS；设备：iPhone；build_id：ios-123；channel：development；订单公开 ID：#{ios_refresh}
      - iOS：Push token：PASS；设备：iPhone；build_id：ios-123；channel：development
      - Android：PaymentSheet：PASS；设备：Pixel；build_id：android-123；channel：preview；订单公开 ID：#{android_payment}
      - Android：订单刷新：PASS；设备：Pixel；build_id：android-123；channel：preview；订单公开 ID：#{android_refresh}
      - Android：Push token：PASS；设备：Pixel；build_id：android-123；channel：preview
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

  def test_accepts_complete_native_flow
    run_flow(complete_flow) { |_out, _err, status| assert status.success? }
  end
end
