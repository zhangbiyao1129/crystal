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

  def run_online_fixture(order_status: "paid", push_registered: true)
    Dir.mktmpdir do |dir|
      evidence = File.join(dir, "U026.md")
      ios_device_id_hash = "a" * 64
      android_device_id_hash = "b" * 64
      File.write(evidence, "- online verification：PASS；ios_eas_build_id：ios-eas；ios_app_build_id：ios-build；ios_order_id：#{IOS_ORDER_ID}；ios_device_id_sha256：#{ios_device_id_hash}；ios_apple_probe_id：018f0f9e-7b0a-7c11-8fd2-333333333333；ios_google_probe_id：018f0f9e-7b0a-7c11-8fd2-444444444444；email_probe_platform：ios；email_probe_id：018f0f9e-7b0a-7c11-8fd2-555555555555；ios_payment_step_id：018f0f9e-7b0a-7c11-8fd2-999999999991；ios_refresh_step_id：018f0f9e-7b0a-7c11-8fd2-999999999992；ios_push_delivery_id：018f0f9e-7b0a-7c11-8fd2-666666666666；android_eas_build_id：android-eas；android_app_build_id：android-build；android_order_id：#{ANDROID_ORDER_ID}；android_device_id_sha256：#{android_device_id_hash}；android_google_probe_id：018f0f9e-7b0a-7c11-8fd2-777777777777；android_payment_step_id：018f0f9e-7b0a-7c11-8fd2-999999999993；android_refresh_step_id：018f0f9e-7b0a-7c11-8fd2-999999999994；android_push_delivery_id：018f0f9e-7b0a-7c11-8fd2-888888888888\n")
      bin = File.join(dir, "bin")
      Dir.mkdir(bin)
      File.write(File.join(bin, "npx"), <<~SH)
        #!/bin/sh
        case "$4" in
          ios-eas) echo '{"platform":"ios","status":"finished","buildProfile":"development","simulator":false,"projectId":"aura-project","applicationIdentifier":"com.aura.crystal","appBuildVersion":"ios-build"}' ;;
          android-eas) echo '{"platform":"android","status":"finished","buildProfile":"preview","emulator":false,"projectId":"aura-project","applicationIdentifier":"com.aura.crystal","appBuildVersion":"android-build"}' ;;
          *) exit 1 ;;
        esac
      SH
      File.write(File.join(bin, "curl"), <<~SH)
        #!/bin/sh
        config=""
        output=""
        url=""
        while [ "$1" != "" ]; do
          if [ "$1" = "--config" ]; then config="$2"; shift 2; continue; fi
          if [ "$1" = "--output" ]; then output="$2"; shift 2; continue; fi
          if [ "$1" = "--write-out" ]; then shift 2; continue; fi
          url="$1"
          shift
        done
        case "$url:$(cat "$config")" in
          *forbidden-probe*)
            printf '%s' '{"error":{"code":"FORBIDDEN","message":"native association mismatch"}}' > "$output"
            printf '403'
            ;;
          *native/login-probes/*333333333333*ios-build*) echo '{"data":{"provider":"Apple","result":"PASS","app_build_id":"ios-build","platform":"ios","device_id_sha256":"#{ios_device_id_hash}","is_physical":true}}' ;;
          *native/login-probes/*444444444444*ios-build*) echo '{"data":{"provider":"Google","result":"PASS","app_build_id":"ios-build","platform":"ios","device_id_sha256":"#{ios_device_id_hash}","is_physical":true}}' ;;
          *native/login-probes/*555555555555*ios-build*) echo '{"data":{"provider":"Email","result":"PASS","app_build_id":"ios-build","platform":"ios","device_id_sha256":"#{ios_device_id_hash}","is_physical":true}}' ;;
          *native/login-probes/*777777777777*android-build*) echo '{"data":{"provider":"Google","result":"PASS","app_build_id":"android-build","platform":"android","device_id_sha256":"#{android_device_id_hash}","is_physical":true}}' ;;
          *flow-steps/*999999999991*ios-build*) echo '{"data":{"order_id":"#{IOS_ORDER_ID}","step":"payment_sheet_completed","app_build_id":"ios-build","platform":"ios","device_id_sha256":"#{ios_device_id_hash}","is_physical":true}}' ;;
          *flow-steps/*999999999992*ios-build*) echo '{"data":{"order_id":"#{IOS_ORDER_ID}","step":"paid_order_refreshed","app_build_id":"ios-build","platform":"ios","device_id_sha256":"#{ios_device_id_hash}","is_physical":true}}' ;;
          *flow-steps/*999999999993*android-build*) echo '{"data":{"order_id":"#{ANDROID_ORDER_ID}","step":"payment_sheet_completed","app_build_id":"android-build","platform":"android","device_id_sha256":"#{android_device_id_hash}","is_physical":true}}' ;;
          *flow-steps/*999999999994*android-build*) echo '{"data":{"order_id":"#{ANDROID_ORDER_ID}","step":"paid_order_refreshed","app_build_id":"android-build","platform":"android","device_id_sha256":"#{android_device_id_hash}","is_physical":true}}' ;;
          *push-deliveries/*666666666666*ios-build*) echo '{"data":{"order_id":"#{IOS_ORDER_ID}","ticket_status":"ok","receipt_status":"ok","device_confirmed":true,"delivered":true,"app_build_id":"ios-build","platform":"ios","device_id_sha256":"#{ios_device_id_hash}"}}' ;;
          *push-deliveries/*888888888888*android-build*) echo '{"data":{"order_id":"#{ANDROID_ORDER_ID}","ticket_status":"ok","receipt_status":"ok","device_confirmed":true,"delivered":true,"app_build_id":"android-build","platform":"android","device_id_sha256":"#{android_device_id_hash}"}}' ;;
          *devices/push-tokens/verification*ios-build*X-Native-Platform*ios*) echo '{"data":{"registered":#{push_registered},"enabled":#{push_registered}}}' ;;
          *devices/push-tokens/verification*android-build*X-Native-Platform*android*) echo '{"data":{"registered":#{push_registered},"enabled":#{push_registered}}}' ;;
          *orders/#{IOS_ORDER_ID}*ios-build*X-Native-Platform*ios*X-Native-Is-Physical*true*) echo '{"data":{"id":"#{IOS_ORDER_ID}","status":"#{order_status}","native_build_id":"ios-build","native_platform":"ios","native_device_id_sha256":"#{ios_device_id_hash}","native_is_physical":true}}' ;;
          *orders/#{ANDROID_ORDER_ID}*android-build*X-Native-Platform*android*X-Native-Is-Physical*true*) echo '{"data":{"id":"#{ANDROID_ORDER_ID}","status":"#{order_status}","native_build_id":"android-build","native_platform":"android","native_device_id_sha256":"#{android_device_id_hash}","native_is_physical":true}}' ;;
          *) exit 1 ;;
        esac
      SH
      File.chmod(0o755, File.join(bin, "npx"))
      File.chmod(0o755, File.join(bin, "curl"))
      env = { "PATH" => "#{bin}:#{ENV.fetch("PATH")}", "AURA_NATIVE_TEST_API_BASE_URL" => "https://api.example.test", "AURA_NATIVE_TEST_BEARER_TOKEN" => "test-token", "AURA_EAS_PROJECT_ID" => "aura-project", "EXPO_TOKEN" => "test-expo-token" }
      yield Open3.capture3(env, "ruby", SCRIPT, evidence)
    end
  end

  def test_accepts_valid_online_verification_when_external_commands_succeed
    run_online_fixture { |out, err, status| assert status.success?, "stdout: #{out}\nstderr: #{err}" }
  end

  def test_rejects_unpaid_order
    run_online_fixture(order_status: "pending_payment") { |_out, _err, status| refute status.success? }
  end

  def test_rejects_missing_push_registration
    run_online_fixture(push_registered: false) { |_out, _err, status| refute status.success? }
  end

  def test_requires_header_based_native_association_without_build_metadata
    source = File.read(SCRIPT)
    schema = File.read(File.join(CONTRACTS, "schema-contract.sql"))
    openapi = File.read(File.join(CONTRACTS, "openapi.yaml"))

    assert_includes schema, "native_build_id text"
    assert_includes schema, "native_platform text"
    assert_includes schema, "CHECK ((native_build_id IS NULL) = (native_platform IS NULL))"
    refute_includes source, "native_test_order_id"
    refute_includes source, 'build.fetch("metadata")'
    assert_includes source, "Tempfile.create"
    assert_includes source, '"--config", curl_config.path'
    assert_equal 3, openapi.scan("$ref: '#/components/parameters/NativeBuildId'").length
    assert_equal 3, openapi.scan("$ref: '#/components/parameters/NativePlatform'").length
    assert_equal 3, openapi.scan("$ref: '#/components/parameters/NativeDeviceIdHash'").length
    assert_equal 3, openapi.scan("$ref: '#/components/parameters/NativeIsPhysical'").length
    assert_equal 12, openapi.scan("$ref: '#/components/parameters/RequiredNativeBuildId'").length
    assert_equal 12, openapi.scan("$ref: '#/components/parameters/RequiredNativePlatform'").length
    assert_equal 12, openapi.scan("$ref: '#/components/parameters/RequiredNativeDeviceIdHash'").length
    assert_equal 4, openapi.scan("$ref: '#/components/parameters/RequiredNativeIsPhysical'").length
    assert_equal 3, openapi.scan("$ref: '#/components/parameters/RequiredAcceptanceAttestation'").length
    assert_equal 1, openapi.scan("$ref: '#/components/parameters/NativeAttestation'").length
  end
end
