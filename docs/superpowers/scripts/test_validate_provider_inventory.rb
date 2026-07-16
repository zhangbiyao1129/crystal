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
end
