# U007 身份迁移与唯一约束实现计划

> **面向 AI 代理的工作者：** 必需子技能：使用 superpowers:subagent-driven-development（推荐）或 superpowers:executing-plans 逐任务实现此计划。步骤使用复选框（`- [ ]`）语法来跟踪进度。

**目标：** 将 `users`、`user_role` 与 `audit_logs` 的身份数据约束落为首个可重放的 PostgreSQL migration，并证明重复 Clerk 用户 ID 会被数据库拒绝。

**架构：** U007 只迁移 `schema-contract.sql` 中身份域所需对象：`user_role` 枚举、`is_uuid_v7` 函数、`users` 表、审计快照安全函数及 `audit_logs` 表。集成测试在独立 Compose 项目中拉起既有 PostgreSQL 16 服务，应用 migration 后以 SQL 验证唯一约束与 UUIDv7 检查约束；测试结束时无条件清理卷和容器。

**技术栈：** Go 1.24、`go test`、PostgreSQL 16.13、Docker Compose v2、SQL migration。

---

## 文件结构

- 创建：`backend/db/migrations/000001_identity.sql` — 可重复应用的首个身份域 SQL migration；完整保留本 unit 涉及的 schema contract 约束。
- 创建：`backend/tests/integration/users_migration_test.go` — 用独立 Compose PostgreSQL 真实应用 migration，断言重复 `clerk_user_id` 和 UUIDv4 `public_id` 均被数据库拒绝。
- 修改：`docs/superpowers/execution-units.yaml` — 仅在 AURA 六提交的 activate、red、impl、evidence、complete 阶段更新 U007 状态和不可变提交锚点。
- 修改：`docs/superpowers/agent-execution-manifest.yaml` — activate 时将 T02 从 `planned` 置为 `active`；U008A 收官后才更新 T02 其余状态。
- 创建：`docs/evidence/U007.md` — 记录红测、Green、独立复核与 `migration_red` / `migration_green` 证据。
- 创建：`docs/evidence/results/U007.json` — Green 机器结果、命令哈希、执行者和 reviewer 提交锚点。
- 修改：`docs/evidence/T02.md` — U007 complete 时只勾选并引用 U007 产生的阶段证据。

### 任务 1：激活 U007

**文件：**
- 修改：`docs/superpowers/execution-units.yaml`
- 修改：`docs/superpowers/agent-execution-manifest.yaml`

- [ ] **步骤 1：确认 U006 的 completion attestation 是当前 HEAD 的祖先**

运行：`git merge-base --is-ancestor 96a9718 HEAD`

预期：退出码 `0`；U007 的前置 U006 已完整收官。

- [ ] **步骤 2：记录激活前基线 SHA**

运行：`git rev-parse HEAD`

预期：打印 40 位 SHA；该值将作为 U007 `active_from_commit`，不使用 activate 提交自身 SHA。

- [ ] **步骤 3：激活 T02 与 U007，且不写任何 red / implementation / evidence 锚点**

将台账中的 U007 从：

```yaml
- {id: U007, phase: T02, depends_on: [U006], status: planned, ...}
```

改为保留全部既有执行合同字段并仅插入：

```yaml
status: active
active_from_commit: <步骤 2 的 SHA>
```

同时将 manifest 的 T02 `status` 设为 `active`。不出现 `red_commit`、`implementation_commit` 或 `evidence_commit` 字段。

- [ ] **步骤 4：提交激活状态**

```bash
git add docs/superpowers/execution-units.yaml docs/superpowers/agent-execution-manifest.yaml
git commit -m "chore(U007): 激活身份迁移单元"
```

### 任务 2：写出并确认 U007 红测

**文件：**
- 创建：`backend/tests/integration/users_migration_test.go`
- 修改：`docs/superpowers/execution-units.yaml`
- 修改：`docs/superpowers/agent-execution-manifest.yaml`

- [ ] **步骤 1：编写迁移测试基础设施与失败断言**

测试文件实现一个 `TestDuplicateClerkUserRejected`，执行下列工作：

```go
func TestDuplicateClerkUserRejected(t *testing.T) {
    db := startIsolatedPostgres(t)
    applyMigration(t, db, "../../db/migrations/000001_identity.sql")

    const publicID = "018f6d5a-81e0-7abc-8def-0123456789ab"
    execPSQL(t, db, "INSERT INTO users (public_id, clerk_user_id) VALUES ('"+publicID+"', 'user_123')")
    output, exitCode := runPSQL(db, "INSERT INTO users (public_id, clerk_user_id) VALUES ('018f6d5a-81e1-7abc-8def-0123456789ab', 'user_123')")

    if exitCode == 0 || !strings.Contains(output, "users_clerk_user_id_key") {
        t.Fatalf("duplicate clerk_user_id must be rejected; exit=%d output=%q", exitCode, output)
    }
}
```

`startIsolatedPostgres` 必须使用唯一 `COMPOSE_PROJECT_NAME` 执行 `docker compose -f <repo>/infra/compose/docker-compose.yml up -d --wait postgres`，并通过 `t.Cleanup` 执行 `down -v --remove-orphans`。`runPSQL` 必须通过 `docker compose exec -T postgres psql -v ON_ERROR_STOP=1 -U aura -d aura -c <sql>` 执行 SQL 并返回合并后的输出和退出码。

- [ ] **步骤 2：运行红测并记录失败**

运行：`cd backend && go test ./tests/integration -run '^TestDuplicateClerkUserRejected$'`

预期：FAIL；错误包含 `open ../../db/migrations/000001_identity.sql` 或 migration 不存在，退出码非零。

- [ ] **步骤 3：写入 red commit 锚点并提交**

在 U007 台账中首次写入 `red_commit`，值为创建提交前 `git rev-parse HEAD` 的结果；其它锚点保持缺失。

```bash
git add backend/tests/integration/users_migration_test.go docs/superpowers/execution-units.yaml docs/superpowers/agent-execution-manifest.yaml
git commit -m "test(U007): 添加身份迁移红测"
```

### 任务 3：实现身份域 migration 并验证 Green

**文件：**
- 创建：`backend/db/migrations/000001_identity.sql`
- 修改：`docs/superpowers/execution-units.yaml`
- 修改：`docs/superpowers/agent-execution-manifest.yaml`

- [ ] **步骤 1：创建迁移文件，保留身份域的完整约束**

写入下列 SQL；对象定义与 `docs/superpowers/contracts/schema-contract.sql` 的身份域保持逐字等价：

```sql
CREATE TYPE user_role AS ENUM ('customer', 'operator', 'admin');

CREATE FUNCTION is_uuid_v7(value uuid) RETURNS boolean LANGUAGE sql IMMUTABLE STRICT AS $$
  SELECT substring(value::text FROM 15 FOR 1) = '7'
    AND lower(substring(value::text FROM 20 FOR 1)) IN ('8', '9', 'a', 'b')
$$;

CREATE TABLE users (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  public_id uuid NOT NULL UNIQUE CHECK (is_uuid_v7(public_id)),
  clerk_user_id text NOT NULL UNIQUE,
  email text,
  role user_role NOT NULL DEFAULT 'customer',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE FUNCTION audit_snapshot_is_safe(snapshot jsonb) RETURNS boolean LANGUAGE sql IMMUTABLE AS $$
  SELECT snapshot IS NULL OR (
    jsonb_typeof(snapshot) = 'object'
    AND NOT EXISTS (
      SELECT 1 FROM jsonb_each(snapshot) AS entry(key, value)
      WHERE key NOT IN ('action','reason','status','role','sku','name','active','inventory_mode','unit_price_cents','amount_cents','on_hand','reserved','available','restore_inventory','carrier','tracking_number','stone_public_id','order_public_id','user_public_id','file_public_id','shipping_rate_public_id')
         OR jsonb_typeof(value) IN ('object','array')
    )
  )
$$;

CREATE TABLE audit_logs (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  public_id uuid NOT NULL UNIQUE CHECK (is_uuid_v7(public_id)),
  actor_user_id bigint REFERENCES users(id) ON DELETE SET NULL,
  action text NOT NULL,
  target_type text NOT NULL,
  target_public_id uuid CHECK (is_uuid_v7(target_public_id)),
  before jsonb CHECK (audit_snapshot_is_safe(before)),
  after jsonb CHECK (audit_snapshot_is_safe(after)),
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE FUNCTION set_updated_at() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN NEW.updated_at = now(); RETURN NEW; END;
$$;

CREATE TRIGGER users_set_updated_at BEFORE UPDATE ON users FOR EACH ROW EXECUTE FUNCTION set_updated_at();
```

- [ ] **步骤 2：再次运行指定集成测试验证通过**

运行：`cd backend && go test ./tests/integration -run '^TestDuplicateClerkUserRejected$'`

预期：PASS；测试输出包含 `ok github.com/zhangxiuzi/crystal/backend/tests/integration`，Compose 项目会被清理。

- [ ] **步骤 3：运行 migration 内容核对**

运行：`rg -n "CREATE TYPE user_role|CREATE TABLE users|clerk_user_id text NOT NULL UNIQUE|CREATE TABLE audit_logs|users_set_updated_at" backend/db/migrations/000001_identity.sql`

预期：退出码 `0`，列出五处约束/对象定义。

- [ ] **步骤 4：写入 implementation commit 锚点并提交实现**

在 U007 台账中首次写入 `implementation_commit`，值为创建提交前 `git rev-parse HEAD` 的结果；`red_commit` 不变，`evidence_commit` 保持缺失。

```bash
git add backend/db/migrations/000001_identity.sql docs/superpowers/execution-units.yaml docs/superpowers/agent-execution-manifest.yaml
git commit -m "feat(U007): 添加身份数据库迁移"
```

### 任务 4：独立复核

**文件：**
- 修改：`docs/evidence/T02.md`

- [ ] **步骤 1：由与执行者不同邮箱的 reviewer 重放 Green 命令**

运行：`cd backend && go test ./tests/integration -run '^TestDuplicateClerkUserRejected$'`

预期：PASS。reviewer 身份不得等于 implementation commit 的 author email。

- [ ] **步骤 2：在阶段证据中记录 reviewer 结论**

向 `docs/evidence/T02.md` 追加：

```markdown
## U007 独立复核

- 复核者：`<reviewer email>`
- 命令：`cd backend && go test ./tests/integration -run '^TestDuplicateClerkUserRejected$'`
- 结论：PASS
- 未覆盖风险：仅验证身份域；catalog、checkout、assets 与 notifications 约束由 U009 负责。
```

- [ ] **步骤 3：以 reviewer Git 身份提交复核记录**

```bash
git config user.email '<reviewer email>'
git add docs/evidence/T02.md
git commit -m "review(U007): 独立复核身份迁移"
```

预期：该提交在 implementation commit 之后，并在 evidence commit 之前。

### 任务 5：保存机器证据、完成 U007 并运行 validator

**文件：**
- 创建：`docs/evidence/U007.md`
- 创建：`docs/evidence/results/U007.json`
- 修改：`docs/evidence/T02.md`
- 修改：`docs/superpowers/execution-units.yaml`
- 修改：`docs/superpowers/agent-execution-manifest.yaml`

- [ ] **步骤 1：生成 U007 Markdown 证据**

遵循 `docs/superpowers/templates/evidence.md`，记录 Red 命令与非零退出码、Green 命令和零退出码、reviewer 身份/PASS；勾选：

```markdown
- [x] migration_red
- [x] migration_green
```

- [ ] **步骤 2：使用 Ruby JSON 生成机器结果**

以环境变量传入 SHA、作者和命令，通过 `ruby -rjson -rdigest` 写入 JSON；必须包括 `unit_id`、红测命令/退出码/失败片段、Green 命令/sha256、`tested_commit`、UTC 时间、executor/reviewer 身份、reviewer 提交和 `PASS`。将 U007 `evidence_commit` 设置为文字哨兵 `PENDING`。

- [ ] **步骤 3：提交证据**

```bash
git add docs/evidence/U007.md docs/evidence/results/U007.json docs/evidence/T02.md docs/superpowers/execution-units.yaml docs/superpowers/agent-execution-manifest.yaml
git commit -m "docs(U007): 记录身份迁移证据"
```

- [ ] **步骤 4：回填 evidence SHA 并标记 U007 complete**

运行：`git rev-parse HEAD`，将其填入 U007 `evidence_commit`，将 U007 `status` 改为 `complete`。T02 保持 `active`，因为 U008、U009、U008A 尚未完成。

```bash
git add docs/superpowers/execution-units.yaml docs/superpowers/agent-execution-manifest.yaml docs/evidence/T02.md
git commit -m "chore(U007): 完成身份迁移单元"
```

- [ ] **步骤 5：用 implementation 基线运行 manifest validator**

运行：

```bash
AURA_VALIDATION_BASE=<U007 implementation_commit> \
  ruby docs/superpowers/scripts/validate-execution-manifest.rb \
  docs/superpowers/agent-execution-manifest.yaml
```

预期：退出码 `0`；输出包含 `execution units valid: 33 units`。

- [ ] **步骤 6：运行阶段结构校验**

运行：

```bash
ruby docs/superpowers/scripts/test_validate_execution_manifest.rb
ruby docs/superpowers/scripts/validate-yaml-unique-keys.rb \
  docs/superpowers/agent-execution-manifest.yaml \
  docs/superpowers/execution-units.yaml \
  docs/superpowers/contracts/openapi.yaml
```

预期：两条命令退出码均为 `0`。
