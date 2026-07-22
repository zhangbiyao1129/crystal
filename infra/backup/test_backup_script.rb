require "minitest/autorun"
require "open3"
require "tmpdir"

class BackupScriptTest < Minitest::Test
  SCRIPT = File.expand_path("backup.sh", __dir__)

  def test_checksum_sidecar_references_final_backup_filename
    Dir.mktmpdir do |dir|
      bin_dir = File.join(dir, "bin")
      backup_dir = File.join(dir, "backups")
      Dir.mkdir(bin_dir)
      Dir.mkdir(backup_dir)

      File.write(File.join(bin_dir, "pg_dump"), <<~SH)
        #!/bin/sh
        printf '%s\n' 'CREATE DATABASE backup_fixture;'
      SH
      File.write(File.join(bin_dir, "age"), <<~SH)
        #!/bin/sh
        set -eu
        output=""
        input=""
        while [ "$#" -gt 0 ]; do
          case "$1" in
            --output) output="$2"; shift 2 ;;
            --recipient) shift 2 ;;
            --encrypt) shift ;;
            *) input="$1"; shift ;;
          esac
        done
        cp "$input" "$output"
      SH
      File.chmod(0o755, File.join(bin_dir, "pg_dump"), File.join(bin_dir, "age"))

      env = {
        "DATABASE_URL" => "postgres://backup-fixture",
        "AURA_BACKUP_DIR" => backup_dir,
        "AURA_BACKUP_AGE_RECIPIENT" => "age1backupfixture",
        "PATH" => "#{bin_dir}:#{ENV.fetch("PATH")}"
      }
      _stdout, stderr, status = Open3.capture3(env, "bash", SCRIPT)

      assert status.success?, stderr
      backup_file = Dir[File.join(backup_dir, "aura-*.sql.age")].fetch(0)
      checksum_file = "#{backup_file}.sha256"
      assert_equal File.basename(backup_file), File.read(checksum_file).split.last
    end
  end
end
