require "minitest/autorun"
require "open3"
require "tmpdir"

class ValidateProviderInventoryTest < Minitest::Test
  SCRIPT = File.expand_path("validate-provider-inventory.rb", __dir__)

  def run_inventory(content)
    Dir.mktmpdir do |dir|
      path = File.join(dir, "U002.md")
      File.write(path, content)
      yield Open3.capture3("ruby", SCRIPT, path)
    end
  end

  def complete_inventory
    %w[Clerk Stripe Resend R2 AppleDeveloper GoogleCloud GooglePlay].map do |provider|
      "- #{provider}：owner：team-#{provider.downcase}；test：ready；production：ready；identifier：#{provider.downcase}-configured"
    end.join("\n") + "\n"
  end

  def test_accepts_complete_non_secret_inventory
    run_inventory(complete_inventory) { |out, err, status| assert status.success?, "stdout: #{out}\nstderr: #{err}" }
  end

  def test_rejects_missing_provider
    run_inventory(complete_inventory.sub(/^- Stripe.*\n/, "")) { |_out, _err, status| refute status.success? }
  end

  def test_rejects_unowned_provider
    run_inventory(complete_inventory.sub("owner：team-stripe", "owner：")) { |_out, _err, status| refute status.success? }
  end

  def test_rejects_blocked_readiness_for_completion
    run_inventory(complete_inventory.sub("test：ready", "test：blocked")) { |_out, _err, status| refute status.success? }
  end

  def test_rejects_credential_like_content
    run_inventory(complete_inventory + "password: example\n") { |_out, _err, status| refute status.success? }
  end

  def test_rejects_credential_bearing_required_field
    inventory = complete_inventory.sub("identifier：stripe-configured", "identifier：api_key=not-a-real-key")
    run_inventory(inventory) do |_out, err, status|
      refute status.success?
      assert_includes err, "provider inventory contains credential-like text"
    end
  end

  def test_rejects_provider_specific_credential_markers
    [
      "whsec_not-a-real-signing-value",
      "-----BEGIN PRIVATE KEY-----",
      "AWS_SECRET_ACCESS_KEY=not-a-real-access-value"
    ].each do |marker|
      inventory = complete_inventory.sub("identifier：stripe-configured", "identifier：#{marker}")
      run_inventory(inventory) do |_out, err, status|
        refute status.success?, "accepted credential marker: #{marker}"
        assert_includes err, "provider inventory contains credential-like text"
      end
    end
  end

  def test_rejects_duplicate_provider_declaration
    inventory = complete_inventory + "- Stripe：owner：commerce-backup；test：ready；production：ready；identifier：stripe-backup\n"
    run_inventory(inventory) { |_out, _err, status| refute status.success? }
  end

  def test_rejects_extra_blocked_provider_declaration
    inventory = complete_inventory + "- Stripe：owner：commerce-backup；test：blocked；production：ready；identifier：stripe-backup\n"
    run_inventory(inventory) { |_out, _err, status| refute status.success? }
  end

  def test_rejects_extra_malformed_provider_declaration
    inventory = complete_inventory + "- Stripe：owner：；test：ready；production：ready；identifier：stripe-backup\n"
    run_inventory(inventory) { |_out, _err, status| refute status.success? }
  end

  def assert_rejects_identifier(identifier)
    inventory = complete_inventory.sub("identifier：stripe-configured", "identifier：#{identifier}")
    run_inventory(inventory) do |_out, _err, status|
      refute status.success?, "accepted secret-like identifier: #{identifier}"
    end
  end

  def test_rejects_resend_secret_identifier
    assert_rejects_identifier("re_not-a-real-resend-value")
  end

  def test_rejects_stripe_restricted_key_identifier
    assert_rejects_identifier("rk_live_not-a-real-stripe-value")
  end

  def test_rejects_google_client_secret_identifier
    assert_rejects_identifier("GOCSPX-not-a-real-google-value")
  end

  def test_rejects_access_key_id_assignment_identifier
    assert_rejects_identifier("access_key_id=not-a-real-access-value")
  end

  def test_rejects_stripe_publishable_key_identifiers
    assert_rejects_identifier("pk_live_not-a-real-publishable-value")
    assert_rejects_identifier("pk_test_not-a-real-publishable-value")
  end

  def test_rejects_stripe_publishable_key_in_owner_or_other_content
    [
      complete_inventory.sub("owner：team-stripe", "owner：pk_live_not-a-real-publishable-value"),
      complete_inventory + "note：pk_test_not-a-real-publishable-value\n"
    ].each do |inventory|
      run_inventory(inventory) do |_out, err, status|
        refute status.success?
        assert_includes err, "provider inventory contains credential-like text"
      end
    end
  end

  def test_rejects_invalid_owner_format
    ["Team-Stripe", "team stripe", "team=stripe"].each do |owner|
      inventory = complete_inventory.sub("owner：team-stripe", "owner：#{owner}")
      run_inventory(inventory) { |_out, _err, status| refute status.success?, "accepted owner: #{owner}" }
    end
  end

  def test_rejects_credential_assignments_with_full_width_separators
    ["secret：not-a-real-value", "secret＝not-a-real-value"].each do |assignment|
      run_inventory(complete_inventory + "#{assignment}\n") do |_out, err, status|
        refute status.success?, "accepted credential assignment: #{assignment}"
        assert_includes err, "provider inventory contains credential-like text"
      end
    end
  end

  def test_accepts_repository_provider_inventory_identifiers
    inventory_path = File.expand_path("../../evidence/U002.md", __dir__)
    out, err, status = Open3.capture3("ruby", SCRIPT, inventory_path)
    assert status.success?, "stdout: #{out}\nstderr: #{err}"
  end
end
