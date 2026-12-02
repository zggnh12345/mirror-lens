-- Canonical schema for Mirror Lens 3.5.27 (Stage A: Node + Endpoint).
--
-- 这份 DDL 是新安装和所有旧库离线升级的唯一目标结构。运行时不执行任何
-- ALTER TABLE / 回填 / 历史迁移；schema_meta 是唯一的结构版本入口。
--
-- 不变量：
-- 3.5.14c：Registry Host 能力只存 source_host_caps；sources 不再保留
-- repo_host/docker_cap/ghcr_cap/ghcr_prefix/registry_* 旧列。
--   * '' 表示没有 Registry 归属，不等于 Docker Hub；
--   * Docker Hub 显式存 docker.io，GHCR 显式存 ghcr.io；
--   * 不存在 registry_identity_state，也不存在 _writable 表。

CREATE TABLE schema_meta (
  -- id 固定为 1：schema_meta 是单记录模型，DDL 层直接拒绝第二行。
  id INTEGER PRIMARY KEY CHECK (id = 1),
  schema_version TEXT NOT NULL,
  schema_hash TEXT NOT NULL,
  baseline_version TEXT NOT NULL,
  applied_at INTEGER NOT NULL
);

-- 仅用于保留旧版本的迁移历史事实（3.5.4 的三条 schema_migrations）。
-- 运行时和迁移工具都不读取它来执行迁移，也不校验旧 checksum 链；
-- 它是只读审计表，不是新的迁移执行机制。新库此表为空。
CREATE TABLE schema_migrations_audit (
  name TEXT PRIMARY KEY,
  applied_at INTEGER NOT NULL,
  checksum TEXT NOT NULL DEFAULT '',
  checksum_origin TEXT NOT NULL DEFAULT ''
);

CREATE TABLE sources (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  base_url TEXT NOT NULL,
  name TEXT NOT NULL,
  site_name TEXT NOT NULL DEFAULT '',
  origin TEXT NOT NULL DEFAULT 'manual',
  enabled INTEGER NOT NULL DEFAULT 1,
  status TEXT NOT NULL DEFAULT 'pending',
  note TEXT NOT NULL DEFAULT '',
  github_cap INTEGER NOT NULL DEFAULT -1,
  git_cap INTEGER NOT NULL DEFAULT 0,
  status_at INTEGER NOT NULL DEFAULT 0,
  status_reason TEXT NOT NULL DEFAULT '',
  probe_at INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL,
  group_id INTEGER NOT NULL DEFAULT 0,
  preferred INTEGER NOT NULL DEFAULT 0,
  trusted INTEGER NOT NULL DEFAULT 0,
  range_at INTEGER NOT NULL DEFAULT 0,
  range_cap INTEGER NOT NULL DEFAULT -1,
  pin_state TEXT NOT NULL DEFAULT '',
  pin_ipv4 TEXT NOT NULL DEFAULT '',
  pin_host TEXT NOT NULL DEFAULT '',
  pin_confirmed_at INTEGER NOT NULL DEFAULT 0,
  pin_grace_until INTEGER NOT NULL DEFAULT 0,
  pin_ipv6 TEXT NOT NULL DEFAULT '',
  pin_at INTEGER NOT NULL DEFAULT 0,
  retired INTEGER NOT NULL DEFAULT 0 CHECK(retired IN (0,1)),
  merged_into INTEGER NOT NULL DEFAULT 0,
  generation INTEGER NOT NULL DEFAULT 1 CHECK(generation > 0)
);

-- 3.5.27 Stage A：Logical Node 的 Endpoint 子表。node_id 创建后不可变；
-- 地址变更 = 新建 Endpoint + 退役旧 Endpoint；id 用 AUTOINCREMENT 永不复用。
CREATE TABLE source_endpoints (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  node_id INTEGER NOT NULL REFERENCES sources(id) ON DELETE CASCADE,
  scheme TEXT NOT NULL CHECK(scheme IN ('http','https')),
  address_kind TEXT NOT NULL CHECK(address_kind IN ('domain','ipv4','ipv6')),
  canonical_host TEXT NOT NULL,
  effective_port INTEGER NOT NULL,
  origin TEXT NOT NULL,
  enabled INTEGER NOT NULL DEFAULT 1 CHECK(enabled IN (0,1)),
  preferred INTEGER NOT NULL DEFAULT 0 CHECK(preferred IN (0,1)),
  tls_server_name TEXT NOT NULL DEFAULT '',
  allow_plain_http INTEGER NOT NULL DEFAULT 0 CHECK(allow_plain_http IN (0,1)),
  gen INTEGER NOT NULL DEFAULT 1 CHECK(gen > 0),
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL,
  UNIQUE(node_id, origin)
);

CREATE INDEX idx_source_endpoints_node
ON source_endpoints(node_id, enabled, preferred);

-- 3.5.27：Realm 策略按 Endpoint 归属。同一 Node 的不同 Endpoint
-- 可以有各自的白名单，认证时不得跨 Endpoint 串用。
CREATE TABLE source_realm_policy (
  endpoint_id INTEGER NOT NULL REFERENCES source_endpoints(id) ON DELETE CASCADE,
  host TEXT NOT NULL,
  primary_realm TEXT NOT NULL,
  extra_realms TEXT NOT NULL DEFAULT '[]',
  policy_gen INTEGER NOT NULL DEFAULT 1 CHECK(policy_gen > 0),
  updated_at INTEGER NOT NULL,
  PRIMARY KEY(endpoint_id, host)
);

CREATE INDEX idx_source_realm_policy_host
ON source_realm_policy(host);

-- 3.5.14c：一个 Source 对一个逻辑 Registry Host 的唯一能力权威。
-- 不存 registry_cap / last_supported_at / probe_*；Foreign Host 的探测
-- 成功时间以 registry_host_recovery 为准，诊断快照存在 diagnostics。
CREATE TABLE source_host_caps (
  source_id INTEGER NOT NULL REFERENCES sources(id) ON DELETE CASCADE,
  host TEXT NOT NULL,
  enabled INTEGER NOT NULL DEFAULT 1 CHECK(enabled IN (0,1)),
  last_verdict TEXT NOT NULL CHECK(last_verdict IN ('Supported','Unsupported','Inconclusive','Mismatch')),
  effective_status TEXT NOT NULL CHECK(effective_status IN ('Unknown','Supported','Unsupported','Mismatch')),
  registry_path_mode TEXT NOT NULL DEFAULT '' CHECK(registry_path_mode IN ('','native','host_prefix')),
  registry_prefix INTEGER NOT NULL DEFAULT 0 CHECK(registry_prefix IN (0,1)),
  diagnostics TEXT NOT NULL DEFAULT '',
  PRIMARY KEY(source_id, host),
  CHECK(effective_status <> 'Supported' OR registry_path_mode IN ('native','host_prefix'))
);

CREATE INDEX idx_source_host_caps_host
ON source_host_caps(host, effective_status, enabled);

-- 3.5.17 F08：显式可信映射。运行时表只保存当前配置，历史全部进审计表。
-- 一个 Host 可对应多个可信 Source；永久有效用 valid_until=0；
-- 到期不删除记录，只不参与候选选择。
CREATE TABLE trusted_source_mappings (
  registry_host TEXT NOT NULL,
  source_id INTEGER NOT NULL REFERENCES sources(id) ON DELETE CASCADE,
  priority INTEGER NOT NULL DEFAULT 100 CHECK(priority >= 0),
  valid_from INTEGER NOT NULL DEFAULT 0,
  valid_until INTEGER NOT NULL DEFAULT 0,
  enabled INTEGER NOT NULL DEFAULT 1 CHECK(enabled IN (0,1)),
  PRIMARY KEY(registry_host, source_id),
  CHECK(valid_until = 0 OR valid_from = 0 OR valid_until > valid_from)
);

CREATE INDEX idx_trusted_source_mappings_lookup
ON trusted_source_mappings(registry_host, enabled, priority, source_id);

-- 每个规范化 Registry Host 独立代次；任何映射变更同事务递增。
CREATE TABLE trusted_mapping_generation (
  registry_host TEXT PRIMARY KEY,
  generation INTEGER NOT NULL DEFAULT 1 CHECK(generation >= 1)
);

-- 追加式审计：删除前后快照都写这里；无外键，Source 级联删除后历史保留。
CREATE TABLE trusted_mapping_audit (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  registry_host TEXT NOT NULL,
  source_id INTEGER NOT NULL,
  operation TEXT NOT NULL,
  old_snapshot TEXT,
  new_snapshot TEXT,
  actor TEXT NOT NULL,
  created_at INTEGER NOT NULL
);

CREATE INDEX idx_trusted_mapping_audit_host
ON trusted_mapping_audit(registry_host, created_at DESC);

-- 3.5.17 跨 Registry 副本映射：显式声明「权威仓库的副本」，与
-- trusted_source_mappings（Host→Source）分层。只允许精确配置：
-- 不做同名隐式映射，v1 不支持 Repository 通配符。
CREATE TABLE trusted_registry_replicas (
  authority_registry TEXT NOT NULL,
  authority_repository TEXT NOT NULL,
  replica_registry TEXT NOT NULL,
  replica_repository TEXT NOT NULL,
  priority INTEGER NOT NULL DEFAULT 100 CHECK(priority >= 0),
  valid_from INTEGER NOT NULL DEFAULT 0,
  valid_until INTEGER NOT NULL DEFAULT 0,
  enabled INTEGER NOT NULL DEFAULT 1 CHECK(enabled IN (0,1)),
  PRIMARY KEY(authority_registry, authority_repository, replica_registry),
  CHECK(replica_registry <> authority_registry),
  CHECK(valid_until = 0 OR valid_from = 0 OR valid_until > valid_from)
);

CREATE INDEX idx_trusted_registry_replicas_lookup
ON trusted_registry_replicas(authority_registry, authority_repository, enabled, priority);

-- 每个权威 Registry 独立代次；任何副本映射变更同事务递增。
CREATE TABLE trusted_replica_generation (
  authority_registry TEXT PRIMARY KEY,
  generation INTEGER NOT NULL DEFAULT 1 CHECK(generation >= 1)
);

-- 追加式审计：删除前后快照都写这里。
CREATE TABLE trusted_replica_audit (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  authority_registry TEXT NOT NULL,
  authority_repository TEXT NOT NULL,
  replica_registry TEXT NOT NULL,
  operation TEXT NOT NULL,
  old_snapshot TEXT,
  new_snapshot TEXT,
  actor TEXT NOT NULL,
  created_at INTEGER NOT NULL
);

CREATE INDEX idx_trusted_replica_audit_authority
ON trusted_replica_audit(authority_registry, created_at DESC);

CREATE TABLE checks (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  source_id INTEGER REFERENCES sources(id) ON DELETE SET NULL,
  endpoint_id INTEGER NOT NULL DEFAULT 0,
  kind TEXT NOT NULL DEFAULT '',
  ts INTEGER NOT NULL,
  tier INTEGER NOT NULL,
  ok INTEGER NOT NULL,
  latency_ms INTEGER NOT NULL DEFAULT 0,
  speed_kbps INTEGER NOT NULL DEFAULT 0,
  digest TEXT NOT NULL DEFAULT '',
  digest_ok INTEGER NOT NULL DEFAULT -1,
  blob_ok INTEGER NOT NULL DEFAULT -1,
  ttfb_ms INTEGER NOT NULL DEFAULT 0,
  tls_ok INTEGER NOT NULL DEFAULT 1,
  cert_days INTEGER NOT NULL DEFAULT 0,
  http_code INTEGER NOT NULL DEFAULT 0,
  error TEXT NOT NULL DEFAULT ''
);

CREATE TABLE proxy_speed (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  source_id INTEGER NOT NULL REFERENCES sources(id) ON DELETE CASCADE,
  kind TEXT NOT NULL DEFAULT '',
  ts INTEGER NOT NULL,
  bytes INTEGER NOT NULL,
  ms INTEGER NOT NULL
);

CREATE TABLE live_speed (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  source_id INTEGER NOT NULL REFERENCES sources(id) ON DELETE CASCADE,
  kind TEXT NOT NULL DEFAULT '',
  ts INTEGER NOT NULL,
  bytes INTEGER NOT NULL,
  window_s INTEGER NOT NULL
);

CREATE TABLE tokens (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL,
  hash TEXT NOT NULL UNIQUE,
  prefix TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  last_used INTEGER NOT NULL DEFAULT 0,
  revoked INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE blobs (
  sha256 TEXT PRIMARY KEY,
  size INTEGER NOT NULL DEFAULT 0,
  integrity_status TEXT NOT NULL DEFAULT 'unknown',
  expected_digest TEXT NOT NULL DEFAULT '',
  actual_digest TEXT NOT NULL DEFAULT '',
  digest_source TEXT NOT NULL DEFAULT '',
  digest_algorithm TEXT NOT NULL DEFAULT '',
  verified_at INTEGER NOT NULL DEFAULT 0,
  verification_error TEXT NOT NULL DEFAULT ''
);

CREATE TABLE cache_entries (
  key TEXT PRIMARY KEY,
  sha256 TEXT NOT NULL,
  size INTEGER NOT NULL,
  content_type TEXT NOT NULL DEFAULT '',
  etag TEXT NOT NULL DEFAULT '',
  last_modified TEXT NOT NULL DEFAULT '',
  upstream TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL,
  last_hit INTEGER NOT NULL DEFAULT 0,
  hits INTEGER NOT NULL DEFAULT 0,
  ttl INTEGER NOT NULL DEFAULT 300,
  verify TEXT NOT NULL DEFAULT ''
);

CREATE TABLE source_events (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  source_id INTEGER NOT NULL,
  kind TEXT NOT NULL DEFAULT '',
  ts INTEGER NOT NULL,
  ok INTEGER NOT NULL,
  ms INTEGER NOT NULL DEFAULT 0,
  code INTEGER NOT NULL DEFAULT 0,
  neutral INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE source_health (
  source_id INTEGER NOT NULL REFERENCES sources(id) ON DELETE CASCADE,
  endpoint_id INTEGER NOT NULL DEFAULT 0,
  family TEXT NOT NULL,
  fails INTEGER NOT NULL DEFAULT 0,
  ok_at INTEGER NOT NULL DEFAULT 0,
  last_at INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY(source_id, endpoint_id, family)
);

CREATE TABLE source_health_archive (
  source_id INTEGER NOT NULL,
  family TEXT NOT NULL,
  fails INTEGER NOT NULL,
  ok_at INTEGER NOT NULL,
  last_at INTEGER NOT NULL,
  archived_at INTEGER NOT NULL,
  batch TEXT NOT NULL,
  PRIMARY KEY (source_id, family, batch)
);

CREATE TABLE source_health_scope (
  source_id INTEGER NOT NULL REFERENCES sources(id) ON DELETE CASCADE,
  endpoint_id INTEGER NOT NULL DEFAULT 0,
  family TEXT NOT NULL,
  scope TEXT NOT NULL DEFAULT '',
  gen INTEGER NOT NULL DEFAULT 0,
  fails INTEGER NOT NULL DEFAULT 0,
  ok_at INTEGER NOT NULL DEFAULT 0,
  last_at INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY(source_id, endpoint_id, family, scope, gen)
);

CREATE TABLE registry_host_recovery (
  source_id INTEGER NOT NULL REFERENCES sources(id) ON DELETE CASCADE,
  endpoint_id INTEGER NOT NULL DEFAULT 0,
  family TEXT NOT NULL DEFAULT 'registry',
  scope TEXT NOT NULL DEFAULT '',
  state TEXT NOT NULL DEFAULT 'initial',
  gen INTEGER NOT NULL DEFAULT 0,
  last_probe_at INTEGER NOT NULL DEFAULT 0,
  last_success_at INTEGER NOT NULL DEFAULT 0,
  next_probe_at INTEGER NOT NULL DEFAULT 0,
  rec_failures INTEGER NOT NULL DEFAULT 0,
  retry_failures INTEGER NOT NULL DEFAULT 0,
  last_error TEXT NOT NULL DEFAULT '',
  updated_at INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY(source_id, endpoint_id, family, scope)
);

CREATE TABLE registry_host_gen (
  host TEXT PRIMARY KEY,
  gen INTEGER NOT NULL DEFAULT 0,
  cred_digest TEXT NOT NULL DEFAULT '',
  updated_at INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE traffic_stats (
  day TEXT NOT NULL,
  traffic TEXT NOT NULL,
  kind TEXT NOT NULL DEFAULT '',
  n INTEGER NOT NULL DEFAULT 0,
  bytes INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY(day, traffic, kind)
);

CREATE TABLE pending_blobs (
  sha TEXT PRIMARY KEY,
  queued_at INTEGER NOT NULL
);

CREATE TABLE blob_integrity_failures (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  expected_digest TEXT NOT NULL,
  actual_digest TEXT NOT NULL,
  digest_source TEXT NOT NULL,
  protocol TEXT NOT NULL,
  source_id INTEGER,
  source_name TEXT NOT NULL DEFAULT '',
  cache_key TEXT NOT NULL DEFAULT '',
  error_code TEXT NOT NULL,
  created_at INTEGER NOT NULL
);

CREATE TABLE source_groups (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL DEFAULT '',
  rank INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE settings (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL
);

CREATE TABLE meta (
  k TEXT PRIMARY KEY,
  v TEXT NOT NULL DEFAULT ''
);

CREATE TABLE audit (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  ts INTEGER NOT NULL,
  ip TEXT NOT NULL DEFAULT '',
  user TEXT NOT NULL DEFAULT '',
  action TEXT NOT NULL,
  target TEXT NOT NULL DEFAULT '',
  detail TEXT NOT NULL DEFAULT '',
  ok INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE sessions (
  token TEXT PRIMARY KEY,
  created_at INTEGER NOT NULL,
  expires_at INTEGER NOT NULL
);

CREATE TABLE trusted_relays (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL DEFAULT '',
  url TEXT NOT NULL,
  enabled INTEGER NOT NULL DEFAULT 1,
  created_at INTEGER NOT NULL,
  UNIQUE(url)
);

CREATE TABLE breaker_state (
  source_id INTEGER NOT NULL,
  endpoint_id INTEGER NOT NULL DEFAULT 0,
  kind TEXT NOT NULL,
  fails INTEGER NOT NULL DEFAULT 0,
  until INTEGER NOT NULL DEFAULT 0,
  rev INTEGER NOT NULL DEFAULT 0,
  updated_at INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY(source_id, endpoint_id, kind)
);

CREATE UNIQUE INDEX idx_sources_base_url_active ON sources(base_url) WHERE base_url <> '' AND retired = 0;
CREATE INDEX idx_checks_endpoint ON checks(endpoint_id, ts DESC);
CREATE INDEX idx_audit_ts ON audit(ts DESC);
CREATE INDEX idx_blob_integrity_failures_created ON blob_integrity_failures(created_at);
CREATE INDEX idx_blobs_integrity ON blobs(integrity_status);
CREATE INDEX idx_cache_hit ON cache_entries(last_hit);
CREATE INDEX idx_cache_sha ON cache_entries(sha256);
CREATE INDEX idx_checks_kind_ts ON checks(kind, ts DESC);
CREATE INDEX idx_checks_src_ts ON checks(source_id, ts DESC);
CREATE INDEX idx_live_speed_src ON live_speed(source_id, ts DESC);
CREATE INDEX idx_proxy_speed_src ON proxy_speed(source_id, ts DESC);
CREATE INDEX idx_recovery_due ON registry_host_recovery(next_probe_at);
CREATE INDEX idx_sev_src_ts ON source_events(source_id, ts DESC);
CREATE INDEX idx_sha_batch ON source_health_archive(batch);
