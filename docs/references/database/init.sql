-- 电气无忧 PostgreSQL 16+ 初始化脚本
-- 使用方式：先在 PostgreSQL 中创建空数据库，再连接该数据库执行本文件。
-- 本脚本不创建数据库或数据库账号，也不会由业务容器自动执行。
-- 可重复执行：类型 / 表 / 索引均按「已存在则跳过」处理，种子数据按唯一键更新或跳过。

-- 枚举类型：库内保存枚举「名」（如 PENDING），接口按枚举「值」输出中文字段见各表注释。
DO $$
BEGIN
  CREATE TYPE hazardstatus AS ENUM ('PENDING', 'BLOCKED', 'DONE');
EXCEPTION WHEN duplicate_object THEN NULL;
END
$$;

DO $$
BEGIN
  CREATE TYPE hazardlevel AS ENUM ('GENERAL', 'MAJOR');
EXCEPTION WHEN duplicate_object THEN NULL;
END
$$;

DO $$
BEGIN
  CREATE TYPE operationtype AS ENUM ('INBOUND', 'OUTBOUND');
EXCEPTION WHEN duplicate_object THEN NULL;
END
$$;

DO $$
BEGIN
  CREATE TYPE sourcetype AS ENUM ('MANUAL', 'MINI_PROGRAM', 'REVERSAL', 'INITIALIZATION');
EXCEPTION WHEN duplicate_object THEN NULL;
END
$$;

DO $$
BEGIN
  CREATE TYPE purchaseplanstatus AS ENUM ('NORMAL', 'DEFERRED', 'ARCHIVED');
EXCEPTION WHEN duplicate_object THEN NULL;
END
$$;

DO $$
BEGIN
  CREATE TYPE sharetype AS ENUM ('PURCHASE_PLAN', 'PURCHASE_RECORD');
EXCEPTION WHEN duplicate_object THEN NULL;
END
$$;

DO $$
BEGIN
  CREATE TYPE webhookplatform AS ENUM ('FEISHU', 'DINGTALK');
EXCEPTION WHEN duplicate_object THEN NULL;
END
$$;

DO $$
BEGIN
  CREATE TYPE webhookeventtype AS ENUM ('STOCK_OUTBOUND_CREATED', 'STOCK_INBOUND_CREATED', 'MINI_PROGRAM_USER_BOUND', 'USER_CREATED', 'USER_MERGED', 'PURCHASE_PLAN_CREATED', 'PURCHASE_PLAN_UPDATED', 'PURCHASE_RECORD_CREATED', 'HAZARD_CREATED', 'HAZARD_UPDATED', 'LEDGER_ITEM_CREATED', 'LEDGER_ITEM_UPDATED', 'WORK_TASK_CREATED', 'WORK_TASK_UPDATED');
EXCEPTION WHEN duplicate_object THEN NULL;
END
$$;

DO $$
BEGIN
  CREATE TYPE webhookdeliverystatus AS ENUM ('PENDING', 'SENDING', 'SUCCEEDED', 'FAILED');
EXCEPTION WHEN duplicate_object THEN NULL;
END
$$;

DO $$
BEGIN
  CREATE TYPE domaineventstatus AS ENUM ('PENDING', 'PROCESSING', 'DONE', 'FAILED');
EXCEPTION WHEN duplicate_object THEN NULL;
END
$$;

DO $$
BEGIN
  CREATE TYPE excelimportjobstatus AS ENUM ('PENDING', 'RUNNING', 'SUCCEEDED', 'FAILED');
EXCEPTION WHEN duplicate_object THEN NULL;
END
$$;

DO $$
BEGIN
  CREATE TYPE excelexportjobstatus AS ENUM ('PENDING', 'RUNNING', 'SUCCEEDED', 'FAILED');
EXCEPTION WHEN duplicate_object THEN NULL;
END
$$;

-- 检修任务单状态：待接单 → 维修中 → 待验收 → 已关闭；待接单可直接撤销。
DO $$
BEGIN
  CREATE TYPE repairstatus AS ENUM ('PENDING', 'PROCESSING', 'PENDING_ACCEPTANCE', 'CLOSED', 'CANCELLED');
EXCEPTION WHEN duplicate_object THEN NULL;
END
$$;

-- 项目（申购业务的隔离维度）：只有申购相关表带 project_id，同一时刻只处理当前项目下的申购数据。
-- 项目只对外显示名称，标识用自增 id（申购接口的 ?project_id= 只用于申购数据，不外显编码）；仓库、隐患、台账、工作管理为全局数据。
-- is_default 标记唯一的默认项目：小程序 / MCP 未指定项目时用它兜底。

CREATE TABLE IF NOT EXISTS project (
  id BIGSERIAL NOT NULL,
  name VARCHAR(128) NOT NULL,
  enabled BOOLEAN NOT NULL DEFAULT TRUE,
  is_default BOOLEAN NOT NULL DEFAULT FALSE,
  remark VARCHAR(500) NULL,
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  version INTEGER NOT NULL DEFAULT 1,
  CONSTRAINT pk_project PRIMARY KEY (id),
  CONSTRAINT uq_project_name UNIQUE (name)
);

-- 组织架构（自引用邻接表，至多 3 层）：一级组织（如「波马拉火法事业部」「游客」）下设二级单位。
-- 同级名称唯一用 COALESCE 表达式唯一索引兜底（PostgreSQL 唯一索引对 NULL 父节点不去重）。
-- is_default 标记唯一的默认组织：新建用户 / 小程序新注册用户未指定组织时落在这里。
CREATE TABLE IF NOT EXISTS organization (
  id BIGSERIAL NOT NULL,
  parent_id BIGINT NULL,
  name VARCHAR(128) NOT NULL,
  sort_order INTEGER NOT NULL DEFAULT 0,
  is_default BOOLEAN NOT NULL DEFAULT FALSE,
  remark VARCHAR(500) NULL,
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  version INTEGER NOT NULL DEFAULT 1,
  CONSTRAINT pk_organization PRIMARY KEY (id),
  CONSTRAINT fk_organization_parent_id_organization
    FOREIGN KEY (parent_id) REFERENCES organization (id)
);

CREATE INDEX IF NOT EXISTS ix_organization_parent_id ON organization (parent_id);
CREATE UNIQUE INDEX IF NOT EXISTS uq_organization_parent_name
  ON organization ((COALESCE(parent_id, 0)), name);
CREATE UNIQUE INDEX IF NOT EXISTS uq_organization_default
  ON organization (is_default) WHERE is_default;

-- 统一用户：不再区分管理端 / 小程序端来源。任何账号都可以用用户名密码 / 接口令牌 / 微信扫码登录网页，
-- 绑定微信账号（third_party_account）后也可以用小程序；一个用户可绑定多个小程序账号。
-- 未设置密码 / 接口令牌的账号对应列为空串，唯一性只约束非空值（部分唯一索引）。
-- 权限不再走角色表：permissions 是 BIGINT 位图，每一位对应一个权限点（见 server/internal/domain/permissions.go），
-- 两端共用；功能是否展示与接口是否放行都按位判断，写权限自动包含同模块读权限。
-- organization_id 是用户的组织归属（全局组织树），用户的部门统一用组织节点表达。
CREATE TABLE IF NOT EXISTS app_user (
  id BIGSERIAL NOT NULL,
  username VARCHAR(64) NOT NULL,
  password_hash VARCHAR(255) NOT NULL DEFAULT '',
  api_token_hash VARCHAR(64) NOT NULL DEFAULT '',
  api_token_enc VARCHAR(512) NOT NULL DEFAULT '',
  display_name VARCHAR(128) NOT NULL,
  organization_id BIGINT NOT NULL,
  permissions BIGINT NOT NULL DEFAULT 0,
  last_used_at TIMESTAMP WITHOUT TIME ZONE NULL,
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  version INTEGER NOT NULL DEFAULT 1,
  CONSTRAINT pk_app_user PRIMARY KEY (id),
  CONSTRAINT uq_app_user_username UNIQUE (username),
  CONSTRAINT fk_app_user_organization_id_organization
    FOREIGN KEY (organization_id) REFERENCES organization (id)
);

CREATE INDEX IF NOT EXISTS ix_app_user_organization_id ON app_user (organization_id);

CREATE UNIQUE INDEX IF NOT EXISTS uq_app_user_api_token_hash ON app_user (api_token_hash) WHERE api_token_hash <> '';

-- 三方账号：一个用户可绑定多个微信小程序账号（provider + app_id + openid 唯一），
-- 登录按账号反查用户；删除用户时级联删除账号。全局表，不带 project_id。
CREATE TABLE IF NOT EXISTS third_party_account (
  id BIGSERIAL NOT NULL,
  user_id BIGINT NOT NULL,
  provider VARCHAR(32) NOT NULL,
  app_id VARCHAR(64) NOT NULL,
  openid VARCHAR(128) NOT NULL,
  display_name VARCHAR(128) NOT NULL DEFAULT '',
  last_used_at TIMESTAMP WITHOUT TIME ZONE NULL,
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  version INTEGER NOT NULL DEFAULT 1,
  CONSTRAINT pk_third_party_account PRIMARY KEY (id),
  CONSTRAINT uq_third_party_account_provider_app_openid UNIQUE (provider, app_id, openid),
  CONSTRAINT fk_third_party_account_user_id_user
    FOREIGN KEY (user_id) REFERENCES app_user (id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS ix_third_party_account_user_id ON third_party_account (user_id);

CREATE TABLE IF NOT EXISTS system_setting (
  setting_key VARCHAR(64) NOT NULL,
  setting_value JSON NOT NULL,
  version INTEGER NOT NULL DEFAULT 1,
  updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  CONSTRAINT pk_system_setting PRIMARY KEY (setting_key)
);

-- 管理端自定义推送渠道：WebHook URL / Secret 加密入库，读取时解密回显。
CREATE TABLE IF NOT EXISTS push_channel (
  id BIGSERIAL NOT NULL,
  name VARCHAR(128) NOT NULL,
  platform webhookplatform NOT NULL,
  webhook_url_enc VARCHAR(2048) NOT NULL,
  secret_enc VARCHAR(2048) NOT NULL DEFAULT '',
  enabled BOOLEAN NOT NULL DEFAULT TRUE,
  events JSON NOT NULL,
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  version INTEGER NOT NULL DEFAULT 1,
  CONSTRAINT pk_push_channel PRIMARY KEY (id),
  CONSTRAINT uq_push_channel_name UNIQUE (name)
);

CREATE TABLE IF NOT EXISTS webhook_delivery (
  id BIGSERIAL NOT NULL,
  event_id VARCHAR(36) NOT NULL,
  event_type webhookeventtype NOT NULL,
  platform webhookplatform NOT NULL,
  channel_id BIGINT NULL,
  payload JSON NOT NULL,
  status webhookdeliverystatus NOT NULL DEFAULT 'PENDING',
  attempts SMALLINT NOT NULL DEFAULT 0,
  next_retry_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  CONSTRAINT pk_webhook_delivery PRIMARY KEY (id),
  CONSTRAINT fk_webhook_delivery_channel_id_push_channel
    FOREIGN KEY (channel_id) REFERENCES push_channel (id) ON DELETE CASCADE
);

-- 环境变量渠道（channel_id 为空）与数据库渠道各自按事件 + 平台幂等。
CREATE UNIQUE INDEX IF NOT EXISTS uq_webhook_delivery_env_event_platform
  ON webhook_delivery (event_id, platform) WHERE channel_id IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uq_webhook_delivery_channel_event_platform
  ON webhook_delivery (event_id, platform, channel_id) WHERE channel_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS ix_webhook_delivery_pending
  ON webhook_delivery (status, next_retry_at, id);
CREATE INDEX IF NOT EXISTS ix_webhook_delivery_channel_id ON webhook_delivery (channel_id);

-- 领域事件 outbox：业务事务内写入，后台 dispatcher 认领后投递给订阅者（Webhook / 自定义推送）。
CREATE TABLE IF NOT EXISTS domain_event (
  id BIGSERIAL NOT NULL,
  event_id VARCHAR(36) NOT NULL,
  event_type VARCHAR(64) NOT NULL,
  payload JSON NOT NULL,
  status domaineventstatus NOT NULL DEFAULT 'PENDING',
  attempts SMALLINT NOT NULL DEFAULT 0,
  next_retry_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  last_error VARCHAR(1000) NULL,
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  CONSTRAINT pk_domain_event PRIMARY KEY (id),
  CONSTRAINT uq_domain_event_event_id UNIQUE (event_id),
  CONSTRAINT ck_domain_event_attempts_nonnegative CHECK (attempts >= 0)
);

CREATE INDEX IF NOT EXISTS ix_domain_event_pending
  ON domain_event (status, next_retry_at, id);

CREATE TABLE IF NOT EXISTS file_object (
  id VARCHAR(36) NOT NULL,
  original_name VARCHAR(255) NOT NULL,
  mime_type VARCHAR(32) NOT NULL,
  size_bytes BIGINT NOT NULL,
  width INTEGER NOT NULL,
  height INTEGER NOT NULL,
  sha256 VARCHAR(64) NOT NULL,
  source_sha256 VARCHAR(64) NULL,
  source_probes JSON NULL,
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  deleted_at TIMESTAMP WITHOUT TIME ZONE NULL,
  CONSTRAINT pk_file_object PRIMARY KEY (id)
);

CREATE INDEX IF NOT EXISTS ix_file_object_sha256 ON file_object (sha256);
CREATE INDEX IF NOT EXISTS ix_file_object_source_sha256 ON file_object (source_sha256);
CREATE INDEX IF NOT EXISTS ix_file_object_deleted_at ON file_object (deleted_at);

CREATE TABLE IF NOT EXISTS material_code_library (
  id BIGSERIAL NOT NULL,
  material_code VARCHAR(64) NOT NULL,
  name VARCHAR(128) NULL,
  model_spec VARCHAR(255) NULL,
  unit_name VARCHAR(32) NOT NULL,
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  CONSTRAINT pk_material_code_library PRIMARY KEY (id),
  CONSTRAINT uq_material_code_library_material_code UNIQUE (material_code)
);

CREATE TABLE IF NOT EXISTS material_price (
  id BIGSERIAL NOT NULL,
  material_code VARCHAR(64) NOT NULL,
  unit_price NUMERIC(18, 6) NOT NULL,
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  CONSTRAINT pk_material_price PRIMARY KEY (id),
  CONSTRAINT uq_material_price_material_code UNIQUE (material_code)
);

CREATE TABLE IF NOT EXISTS excel_import_job (
  id BIGSERIAL NOT NULL,
  import_type VARCHAR(32) NOT NULL,
  status excelimportjobstatus NOT NULL DEFAULT 'PENDING',
  original_filename VARCHAR(255) NOT NULL,
  file_path VARCHAR(500) NOT NULL,
  result JSON NULL,
  error_code VARCHAR(64) NULL,
  error_message VARCHAR(1000) NULL,
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  started_at TIMESTAMP WITHOUT TIME ZONE NULL,
  finished_at TIMESTAMP WITHOUT TIME ZONE NULL,
  updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  CONSTRAINT pk_excel_import_job PRIMARY KEY (id)
);

CREATE INDEX IF NOT EXISTS ix_excel_import_job_type_status
  ON excel_import_job (import_type, status, id);

CREATE TABLE IF NOT EXISTS excel_export_job (
  id BIGSERIAL NOT NULL,
  export_type VARCHAR(32) NOT NULL,
  status excelexportjobstatus NOT NULL DEFAULT 'PENDING',
  download_filename VARCHAR(255) NULL,
  file_path VARCHAR(500) NULL,
  params JSON NULL,
  result JSON NULL,
  error_code VARCHAR(64) NULL,
  error_message VARCHAR(1000) NULL,
  created_by BIGINT NULL,
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  started_at TIMESTAMP WITHOUT TIME ZONE NULL,
  finished_at TIMESTAMP WITHOUT TIME ZONE NULL,
  updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  CONSTRAINT pk_excel_export_job PRIMARY KEY (id),
  CONSTRAINT fk_excel_export_job_created_by_user
    FOREIGN KEY (created_by) REFERENCES app_user (id)
);

CREATE INDEX IF NOT EXISTS ix_excel_export_job_type_status
  ON excel_export_job (export_type, status, id);

CREATE TABLE IF NOT EXISTS share_link (
  id BIGSERIAL NOT NULL,
  token VARCHAR(36) NOT NULL,
  share_type sharetype NOT NULL,
  item_ids JSON NOT NULL,
  columns JSON NULL,
  expires_at TIMESTAMP WITHOUT TIME ZONE NULL,
  created_by BIGINT NULL,
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  CONSTRAINT pk_share_link PRIMARY KEY (id),
  CONSTRAINT uq_share_link_token UNIQUE (token),
  CONSTRAINT fk_share_link_created_by_user
    FOREIGN KEY (created_by) REFERENCES app_user (id)
);

CREATE INDEX IF NOT EXISTS ix_share_link_expires_at ON share_link (expires_at);

CREATE TABLE IF NOT EXISTS huaxing_inventory (
  id BIGSERIAL NOT NULL,
  first_inbound_date DATE NULL,
  warehouse VARCHAR(128) NULL,
  material_code VARCHAR(64) NULL,
  name VARCHAR(255) NULL,
  model_spec VARCHAR(255) NULL,
  quantity NUMERIC(18, 2) NULL,
  unit_name VARCHAR(32) NULL,
  purchaser VARCHAR(128) NULL,
  purchase_department VARCHAR(128) NULL,
  subitem_no_name VARCHAR(255) NULL,
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  CONSTRAINT pk_huaxing_inventory PRIMARY KEY (id)
);

CREATE INDEX IF NOT EXISTS ix_huaxing_inventory_first_inbound_date
  ON huaxing_inventory (first_inbound_date);

CREATE TABLE IF NOT EXISTS lite_inventory (
  id BIGSERIAL NOT NULL,
  name VARCHAR(128) NOT NULL,
  model_spec VARCHAR(255) NULL,
  unit_name VARCHAR(32) NULL,
  quantity NUMERIC(18, 2) NULL,
  remark VARCHAR(1000) NULL,
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  CONSTRAINT pk_lite_inventory PRIMARY KEY (id)
);


CREATE TABLE IF NOT EXISTS purchase_request (
  id BIGSERIAL NOT NULL,
  project_id BIGINT NOT NULL,
  purchase_order_no VARCHAR(128) NULL,
  contract_no VARCHAR(128) NULL,
  consolidation_date DATE NULL,
  consolidation_port VARCHAR(128) NULL,
  sailing_date DATE NULL,
  remark VARCHAR(1000) NULL,
  purchase_date DATE NULL,
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  version INTEGER NOT NULL DEFAULT 1,
  CONSTRAINT pk_purchase_request PRIMARY KEY (id),
  CONSTRAINT fk_purchase_request_project_id_project
    FOREIGN KEY (project_id) REFERENCES project (id)
);

CREATE INDEX IF NOT EXISTS ix_purchase_request_project_id ON purchase_request (project_id);

CREATE TABLE IF NOT EXISTS stock_material (
  id BIGSERIAL NOT NULL,
  uuid VARCHAR(36) NOT NULL,
  name VARCHAR(128) NOT NULL,
  name_id VARCHAR(128) NULL,
  alias VARCHAR(128) NULL,
  model_spec VARCHAR(255) NOT NULL,
  unit_name VARCHAR(32) NOT NULL,
  remark VARCHAR(1000) NULL,
  identity_hash VARCHAR(64) NOT NULL,
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  version INTEGER NOT NULL DEFAULT 1,
  CONSTRAINT pk_stock_material PRIMARY KEY (id),
  CONSTRAINT uq_stock_material_uuid UNIQUE (uuid),
  CONSTRAINT uq_stock_material_identity_hash UNIQUE (identity_hash)
);


CREATE TABLE IF NOT EXISTS stock_operation (
  id BIGSERIAL NOT NULL,
  operation_no VARCHAR(32) NOT NULL,
  operation_type operationtype NOT NULL,
  occurred_at TIMESTAMP WITHOUT TIME ZONE NOT NULL,
  business_reason VARCHAR(500) NOT NULL,
  receiver_unit VARCHAR(128) NULL,
  receiver_name VARCHAR(64) NULL,
  subitem_no VARCHAR(64) NULL,
  source_type sourcetype NOT NULL,
  reversal_of_id BIGINT NULL,
  client_request_id VARCHAR(64) NOT NULL,
  mini_program_user_name_snapshot VARCHAR(128) NULL,
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  version INTEGER NOT NULL DEFAULT 1,
  CONSTRAINT pk_stock_operation PRIMARY KEY (id),
  CONSTRAINT uq_stock_operation_operation_no UNIQUE (operation_no),
  CONSTRAINT uq_stock_operation_client_request_id UNIQUE (client_request_id),
  CONSTRAINT fk_stock_operation_reversal_of_id_stock_operation
    FOREIGN KEY (reversal_of_id) REFERENCES stock_operation (id)
);

CREATE INDEX IF NOT EXISTS ix_stock_operation_source_occurred
  ON stock_operation (source_type, occurred_at);
CREATE INDEX IF NOT EXISTS ix_stock_operation_type_occurred
  ON stock_operation (operation_type, occurred_at);
CREATE INDEX IF NOT EXISTS ix_stock_operation_reversal_of_id
  ON stock_operation (reversal_of_id);
-- 操作记录默认排序（发生时间倒序）分页与工作台「今日出入库」计数。
CREATE INDEX IF NOT EXISTS ix_stock_operation_occurred_id ON stock_operation (occurred_at DESC, id DESC);

CREATE TABLE IF NOT EXISTS purchase_material (
  id BIGSERIAL NOT NULL,
  project_id BIGINT NOT NULL,
  plan_date DATE NOT NULL,
  material_code VARCHAR(64) NULL,
  category VARCHAR(64) NULL,
  urgency VARCHAR(32) NOT NULL DEFAULT '正常',
  demand_department VARCHAR(128) NOT NULL DEFAULT 'HXNI 检修维护部',
  name VARCHAR(128) NOT NULL,
  model_spec VARCHAR(255) NOT NULL,
  unit_name VARCHAR(32) NOT NULL,
  actual_demand_person VARCHAR(128) NOT NULL,
  purchase_responsible VARCHAR(128) NOT NULL,
  planned_qty NUMERIC(18, 1) NOT NULL,
  usage VARCHAR(500) NOT NULL,
  subitem_no VARCHAR(64) NULL,
  remark VARCHAR(1000) NULL,
  status purchaseplanstatus NOT NULL DEFAULT 'NORMAL',
  sort_order BIGINT NOT NULL DEFAULT 0,
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  version INTEGER NOT NULL DEFAULT 1,
  CONSTRAINT pk_purchase_material PRIMARY KEY (id),
  CONSTRAINT fk_purchase_material_project_id_project
    FOREIGN KEY (project_id) REFERENCES project (id)
);

-- 列表与工作台都先按项目再按状态过滤，单列 status 索引在多项目下选择性差。
CREATE INDEX IF NOT EXISTS ix_purchase_material_project_status ON purchase_material (project_id, status);

CREATE TABLE IF NOT EXISTS stock_balance (
  stock_material_id BIGINT NOT NULL,
  quantity NUMERIC(18, 1) NOT NULL DEFAULT 0,
  version INTEGER NOT NULL DEFAULT 1,
  updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  CONSTRAINT pk_stock_balance PRIMARY KEY (stock_material_id),
  CONSTRAINT fk_stock_balance_stock_material_id_stock_material
    FOREIGN KEY (stock_material_id) REFERENCES stock_material (id) ON DELETE CASCADE
);


CREATE TABLE IF NOT EXISTS stock_material_image (
  material_id BIGINT NOT NULL,
  file_id VARCHAR(36) NOT NULL,
  sort_order SMALLINT NOT NULL DEFAULT 0,
  CONSTRAINT pk_stock_material_image PRIMARY KEY (material_id, file_id),
  CONSTRAINT fk_stock_material_image_material_id_stock_material
    FOREIGN KEY (material_id) REFERENCES stock_material (id) ON DELETE CASCADE,
  CONSTRAINT fk_stock_material_image_file_id_file_object
    FOREIGN KEY (file_id) REFERENCES file_object (id)
);

-- 附件引用计数、悬空清理与删除前预检都按 file_id 反查（主键以 owner_id 开头用不上）。
CREATE INDEX IF NOT EXISTS ix_stock_material_image_file_id ON stock_material_image (file_id);

CREATE TABLE IF NOT EXISTS stock_replenishment_policy (
  stock_material_id BIGINT NOT NULL,
  minimum_qty NUMERIC(18, 1) NOT NULL,
  enabled BOOLEAN NOT NULL DEFAULT TRUE,
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  version INTEGER NOT NULL DEFAULT 1,
  CONSTRAINT pk_stock_replenishment_policy PRIMARY KEY (stock_material_id),
  CONSTRAINT ck_stock_replenishment_policy_minimum_nonnegative CHECK (minimum_qty >= 0),
  CONSTRAINT fk_stock_replenishment_policy_stock_material_id_stock_material
    FOREIGN KEY (stock_material_id) REFERENCES stock_material (id) ON DELETE CASCADE
);


CREATE TABLE IF NOT EXISTS purchase_material_image (
  material_id BIGINT NOT NULL,
  file_id VARCHAR(36) NOT NULL,
  sort_order SMALLINT NOT NULL DEFAULT 0,
  CONSTRAINT pk_purchase_material_image PRIMARY KEY (material_id, file_id),
  CONSTRAINT fk_purchase_material_image_material_id_purchase_material
    FOREIGN KEY (material_id) REFERENCES purchase_material (id) ON DELETE CASCADE,
  CONSTRAINT fk_purchase_material_image_file_id_file_object
    FOREIGN KEY (file_id) REFERENCES file_object (id)
);

-- 附件引用计数、悬空清理与删除前预检都按 file_id 反查（主键以 owner_id 开头用不上）。
CREATE INDEX IF NOT EXISTS ix_purchase_material_image_file_id ON purchase_material_image (file_id);

CREATE TABLE IF NOT EXISTS purchase_plan_template (
  id BIGSERIAL NOT NULL,
  material_code VARCHAR(64) NULL,
  category VARCHAR(64) NULL,
  urgency VARCHAR(32) NOT NULL DEFAULT '正常',
  demand_department VARCHAR(128) NOT NULL DEFAULT 'HXNI 检修维护部',
  name VARCHAR(128) NOT NULL,
  model_spec VARCHAR(255) NOT NULL,
  unit_name VARCHAR(32) NOT NULL,
  actual_demand_person VARCHAR(128) NOT NULL,
  purchase_responsible VARCHAR(128) NOT NULL,
  planned_qty NUMERIC(18, 1) NOT NULL,
  usage VARCHAR(500) NOT NULL,
  subitem_no VARCHAR(64) NULL,
  remark VARCHAR(1000) NULL,
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  version INTEGER NOT NULL DEFAULT 1,
  CONSTRAINT pk_purchase_plan_template PRIMARY KEY (id)
);


CREATE TABLE IF NOT EXISTS purchase_plan_template_image (
  plan_id BIGINT NOT NULL,
  file_id VARCHAR(36) NOT NULL,
  sort_order SMALLINT NOT NULL DEFAULT 0,
  CONSTRAINT pk_purchase_plan_template_image PRIMARY KEY (plan_id, file_id),
  CONSTRAINT fk_purchase_plan_template_image_plan_id_purchase_plan_template
    FOREIGN KEY (plan_id) REFERENCES purchase_plan_template (id) ON DELETE CASCADE,
  CONSTRAINT fk_purchase_plan_template_image_file_id_file_object
    FOREIGN KEY (file_id) REFERENCES file_object (id)
);

-- 附件引用计数、悬空清理与删除前预检都按 file_id 反查（主键以 owner_id 开头用不上）。
CREATE INDEX IF NOT EXISTS ix_purchase_plan_template_image_file_id ON purchase_plan_template_image (file_id);

CREATE TABLE IF NOT EXISTS purchase_request_line (
  id BIGSERIAL NOT NULL,
  project_id BIGINT NOT NULL,
  purchase_request_id BIGINT NOT NULL,
  source_plan_id BIGINT NULL,
  plan_date_snapshot DATE NOT NULL,
  material_code_snapshot VARCHAR(64) NULL,
  category_snapshot VARCHAR(64) NULL,
  urgency_snapshot VARCHAR(32) NOT NULL DEFAULT '正常',
  demand_department_snapshot VARCHAR(128) NOT NULL,
  material_name_snapshot VARCHAR(128) NOT NULL,
  model_spec_snapshot VARCHAR(255) NOT NULL,
  unit_name_snapshot VARCHAR(32) NOT NULL,
  actual_demand_person_snapshot VARCHAR(128) NOT NULL,
  purchase_responsible_snapshot VARCHAR(128) NOT NULL,
  plan_remark_snapshot VARCHAR(1000) NULL,
  purchase_qty NUMERIC(18, 1) NOT NULL,
  status VARCHAR(128) NOT NULL DEFAULT '已申购',
  usage VARCHAR(500) NOT NULL,
  subitem_no VARCHAR(64) NULL,
  trace_no VARCHAR(128) NULL,
  vessel_no VARCHAR(128) NULL,
  salesperson VARCHAR(128) NULL,
  contract_sign_date DATE NULL,
  unit_price NUMERIC(18, 2) NULL,
  sort_order BIGINT NOT NULL DEFAULT 0,
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  version INTEGER NOT NULL DEFAULT 1,
  CONSTRAINT pk_purchase_request_line PRIMARY KEY (id),
  CONSTRAINT ck_purchase_request_line_purchase_positive CHECK (purchase_qty > 0),
  CONSTRAINT fk_purchase_request_line_purchase_request_id_purchase_request
    FOREIGN KEY (purchase_request_id) REFERENCES purchase_request (id) ON DELETE CASCADE,
  CONSTRAINT uq_purchase_request_line_project_source_plan
    UNIQUE (project_id, source_plan_id),
  CONSTRAINT fk_purchase_request_line_project_id_project
    FOREIGN KEY (project_id) REFERENCES project (id)
);

CREATE INDEX IF NOT EXISTS ix_purchase_request_line_trace_no ON purchase_request_line (trace_no);
-- 工作台「在途申购」计数与按状态筛选。
CREATE INDEX IF NOT EXISTS ix_purchase_request_line_project_status
  ON purchase_request_line (project_id, status);

CREATE TABLE IF NOT EXISTS purchase_request_line_image (
  line_id BIGINT NOT NULL,
  file_id VARCHAR(36) NOT NULL,
  sort_order SMALLINT NOT NULL DEFAULT 0,
  CONSTRAINT pk_purchase_request_line_image PRIMARY KEY (line_id, file_id),
  CONSTRAINT fk_purchase_request_line_image_line_id_purchase_request_line
    FOREIGN KEY (line_id) REFERENCES purchase_request_line (id) ON DELETE CASCADE,
  CONSTRAINT fk_purchase_request_line_image_file_id_file_object
    FOREIGN KEY (file_id) REFERENCES file_object (id)
);

-- 附件引用计数、悬空清理与删除前预检都按 file_id 反查（主键以 owner_id 开头用不上）。
CREATE INDEX IF NOT EXISTS ix_purchase_request_line_image_file_id ON purchase_request_line_image (file_id);

CREATE TABLE IF NOT EXISTS stock_operation_line (
  id BIGSERIAL NOT NULL,
  operation_id BIGINT NOT NULL,
  stock_material_id BIGINT NOT NULL,
  quantity NUMERIC(18, 1) NOT NULL,
  remaining_qty NUMERIC(18, 1) NOT NULL,
  before_qty NUMERIC(18, 1) NOT NULL,
  after_qty NUMERIC(18, 1) NOT NULL,
  material_name_snapshot VARCHAR(128) NOT NULL,
  model_spec_snapshot VARCHAR(255) NOT NULL,
  unit_name_snapshot VARCHAR(32) NOT NULL,
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  version INTEGER NOT NULL DEFAULT 1,
  CONSTRAINT pk_stock_operation_line PRIMARY KEY (id),
  CONSTRAINT ck_stock_operation_line_operation_quantity_positive CHECK (quantity > 0),
  CONSTRAINT uq_stock_operation_line_operation_id UNIQUE (operation_id, stock_material_id),
  CONSTRAINT fk_stock_operation_line_operation_id_stock_operation
    FOREIGN KEY (operation_id) REFERENCES stock_operation (id) ON DELETE CASCADE,
  CONSTRAINT fk_stock_operation_line_stock_material_id_stock_material
    FOREIGN KEY (stock_material_id) REFERENCES stock_material (id)
);

CREATE INDEX IF NOT EXISTS ix_operation_line_material_operation
  ON stock_operation_line (stock_material_id, operation_id);

CREATE TABLE IF NOT EXISTS memo (
  id BIGSERIAL NOT NULL,
  title VARCHAR(64) NOT NULL DEFAULT '未命名备忘录',
  content TEXT NOT NULL DEFAULT '',
  created_by BIGINT NOT NULL,
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  version INTEGER NOT NULL DEFAULT 1,
  CONSTRAINT pk_memo PRIMARY KEY (id),
  CONSTRAINT fk_memo_created_by_user
    FOREIGN KEY (created_by) REFERENCES app_user (id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS ix_memo_created_by ON memo (created_by);

-- 隐患管理：责任单位 / 隐患类型两张字典表 + 隐患台账主表 + 整改前/后两张图片关联表。
-- 隐患与两张字典表均为物理删除（删除前校验引用），图片关联表随隐患级联删除。

CREATE TABLE IF NOT EXISTS hazard_unit (
  id BIGSERIAL NOT NULL,
  name VARCHAR(128) NOT NULL,
  person VARCHAR(64) NOT NULL,
  remark VARCHAR(255) NULL,
  enabled BOOLEAN NOT NULL DEFAULT TRUE,
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  version INTEGER NOT NULL DEFAULT 1,
  CONSTRAINT pk_hazard_unit PRIMARY KEY (id),
  CONSTRAINT uq_hazard_unit_name UNIQUE (name)
);


CREATE TABLE IF NOT EXISTS hazard_type (
  id BIGSERIAL NOT NULL,
  major VARCHAR(128) NOT NULL,
  minor VARCHAR(128) NOT NULL,
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  version INTEGER NOT NULL DEFAULT 1,
  CONSTRAINT pk_hazard_type PRIMARY KEY (id),
  CONSTRAINT uq_hazard_type_major UNIQUE (major, minor)
);


CREATE TABLE IF NOT EXISTS hazard (
  id BIGSERIAL NOT NULL,
  inspection_area VARCHAR(128) NOT NULL DEFAULT '华星现场',
  inspection_date DATE NOT NULL,
  inspector VARCHAR(64) NOT NULL DEFAULT '电气自查',
  description TEXT NOT NULL,
  suggestion TEXT NULL,
  hazard_unit_id BIGINT NOT NULL,
  person VARCHAR(64) NOT NULL DEFAULT '',
  due_date DATE NOT NULL,
  recheck_person VARCHAR(64) NULL,
  rectify_person VARCHAR(64) NULL,
  status hazardstatus NOT NULL DEFAULT 'PENDING',
  hazard_type_id BIGINT NOT NULL,
  level hazardlevel NOT NULL DEFAULT 'GENERAL',
  remark TEXT NULL,
  client_request_id VARCHAR(64) NULL,
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  version INTEGER NOT NULL DEFAULT 1,
  CONSTRAINT pk_hazard PRIMARY KEY (id),
  CONSTRAINT uq_hazard_client_request_id UNIQUE (client_request_id),
  CONSTRAINT fk_hazard_hazard_unit_id_hazard_unit
    FOREIGN KEY (hazard_unit_id) REFERENCES hazard_unit (id),
  CONSTRAINT fk_hazard_hazard_type_id_hazard_type
    FOREIGN KEY (hazard_type_id) REFERENCES hazard_type (id)
);

CREATE INDEX IF NOT EXISTS ix_hazard_unit_id ON hazard (hazard_unit_id);
CREATE INDEX IF NOT EXISTS ix_hazard_type_id ON hazard (hazard_type_id);
-- 隐患台账默认排序（登记时间倒序）分页。
CREATE INDEX IF NOT EXISTS ix_hazard_due_date ON hazard (due_date);
CREATE INDEX IF NOT EXISTS ix_hazard_status ON hazard (status);
-- 隐患台账默认按创建时间倒序分页。
CREATE INDEX IF NOT EXISTS ix_hazard_created ON hazard (created_at DESC, id DESC);

CREATE TABLE IF NOT EXISTS hazard_before_image (
  hazard_id BIGINT NOT NULL,
  file_id VARCHAR(36) NOT NULL,
  sort_order SMALLINT NOT NULL DEFAULT 0,
  CONSTRAINT pk_hazard_before_image PRIMARY KEY (hazard_id, file_id),
  CONSTRAINT fk_hazard_before_image_hazard_id_hazard
    FOREIGN KEY (hazard_id) REFERENCES hazard (id) ON DELETE CASCADE,
  CONSTRAINT fk_hazard_before_image_file_id_file_object
    FOREIGN KEY (file_id) REFERENCES file_object (id)
);

-- 附件引用计数、悬空清理与删除前预检都按 file_id 反查（主键以 owner_id 开头用不上）。
CREATE INDEX IF NOT EXISTS ix_hazard_before_image_file_id ON hazard_before_image (file_id);

CREATE TABLE IF NOT EXISTS hazard_after_image (
  hazard_id BIGINT NOT NULL,
  file_id VARCHAR(36) NOT NULL,
  sort_order SMALLINT NOT NULL DEFAULT 0,
  CONSTRAINT pk_hazard_after_image PRIMARY KEY (hazard_id, file_id),
  CONSTRAINT fk_hazard_after_image_hazard_id_hazard
    FOREIGN KEY (hazard_id) REFERENCES hazard (id) ON DELETE CASCADE,
  CONSTRAINT fk_hazard_after_image_file_id_file_object
    FOREIGN KEY (file_id) REFERENCES file_object (id)
);

-- 附件引用计数、悬空清理与删除前预检都按 file_id 反查（主键以 owner_id 开头用不上）。
CREATE INDEX IF NOT EXISTS ix_hazard_after_image_file_id ON hazard_after_image (file_id);

-- 台账管理：标签节点（自引用邻接表，至多 3 层）+ 标签图片关联 + 台账记录 + 台账图片关联。
-- 台账记录的标签以英文逗号分隔的标签 id 存在 ledger.tag_ids（如 '3,12,15'，空串代表未挂标签），
-- 由服务端规范化写入（去重、升序、无空格）。层级上限、同级名称唯一、被引用/有子节点不可删除
-- 都写在服务端：外键只保证父节点存在，唯一索引对 NULL 不去重（默认 NULLS DISTINCT），
-- 覆盖不到根节点。

CREATE TABLE IF NOT EXISTS ledger_tag (
  id BIGSERIAL NOT NULL,
  parent_id BIGINT NULL,
  name VARCHAR(128) NOT NULL,
  remark VARCHAR(500) NULL,
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  version INTEGER NOT NULL DEFAULT 1,
  CONSTRAINT pk_ledger_tag PRIMARY KEY (id),
  CONSTRAINT fk_ledger_tag_parent_id_ledger_tag
    FOREIGN KEY (parent_id) REFERENCES ledger_tag (id)
);

CREATE INDEX IF NOT EXISTS ix_ledger_tag_parent_id ON ledger_tag (parent_id);

CREATE TABLE IF NOT EXISTS ledger_tag_image (
  tag_id BIGINT NOT NULL,
  file_id VARCHAR(36) NOT NULL,
  sort_order SMALLINT NOT NULL DEFAULT 0,
  CONSTRAINT pk_ledger_tag_image PRIMARY KEY (tag_id, file_id),
  CONSTRAINT fk_ledger_tag_image_tag_id_ledger_tag
    FOREIGN KEY (tag_id) REFERENCES ledger_tag (id) ON DELETE CASCADE,
  CONSTRAINT fk_ledger_tag_image_file_id_file_object
    FOREIGN KEY (file_id) REFERENCES file_object (id)
);

-- 附件引用计数、悬空清理与删除前预检都按 file_id 反查（主键以 owner_id 开头用不上）。
CREATE INDEX IF NOT EXISTS ix_ledger_tag_image_file_id ON ledger_tag_image (file_id);

CREATE TABLE IF NOT EXISTS ledger (
  id BIGSERIAL NOT NULL,
  name VARCHAR(128) NOT NULL,
  model_spec VARCHAR(255) NOT NULL,
  subitem_no VARCHAR(64) NULL,
  quantity INTEGER NOT NULL DEFAULT 0,
  unit_name VARCHAR(32) NOT NULL,
  usage VARCHAR(500) NOT NULL,
  remark VARCHAR(1000) NULL,
  tag_ids VARCHAR(500) NOT NULL DEFAULT '',
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  version INTEGER NOT NULL DEFAULT 1,
  CONSTRAINT pk_ledger PRIMARY KEY (id)
);

-- 台账总览默认排序（创建时间倒序）分页。

CREATE TABLE IF NOT EXISTS ledger_image (
  ledger_id BIGINT NOT NULL,
  file_id VARCHAR(36) NOT NULL,
  sort_order SMALLINT NOT NULL DEFAULT 0,
  CONSTRAINT pk_ledger_image PRIMARY KEY (ledger_id, file_id),
  CONSTRAINT fk_ledger_image_ledger_id_ledger
    FOREIGN KEY (ledger_id) REFERENCES ledger (id) ON DELETE CASCADE,
  CONSTRAINT fk_ledger_image_file_id_file_object
    FOREIGN KEY (file_id) REFERENCES file_object (id)
);

-- 附件引用计数、悬空清理与删除前预检都按 file_id 反查（主键以 owner_id 开头用不上）。
CREATE INDEX IF NOT EXISTS ix_ledger_image_file_id ON ledger_image (file_id);
-- 台账默认按创建时间倒序分页。
CREATE INDEX IF NOT EXISTS ix_ledger_created ON ledger (created_at DESC, id DESC);

-- 工作管理：一行一个任务，列与车间《任务详细计划》表一致
-- （工作任务 / 事项或步骤 / 开始时间 / 完成时间 / 责任人 / 完成度 / 备注）。
-- 标签是英文逗号分隔的字符串（不做标签表），任务可附图片；任务名允许重复
-- （同一件活可以在不同周重复登记），不再区分任务与人员视图。
CREATE TABLE IF NOT EXISTS work_task (
  id BIGSERIAL NOT NULL,
  name VARCHAR(500) NOT NULL,
  steps VARCHAR(1000) NULL,
  start_date DATE NULL,
  end_date DATE NULL,
  owner VARCHAR(255) NULL,
  progress SMALLINT NOT NULL DEFAULT 0,
  remark VARCHAR(1000) NULL,
  tags VARCHAR(500) NOT NULL DEFAULT '',
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  version INTEGER NOT NULL DEFAULT 1,
  CONSTRAINT pk_work_task PRIMARY KEY (id),
  CONSTRAINT ck_work_task_progress_range CHECK (progress BETWEEN 0 AND 100)
);


CREATE TABLE IF NOT EXISTS work_task_image (
  task_id BIGINT NOT NULL,
  file_id VARCHAR(36) NOT NULL,
  sort_order SMALLINT NOT NULL DEFAULT 0,
  CONSTRAINT pk_work_task_image PRIMARY KEY (task_id, file_id),
  CONSTRAINT fk_work_task_image_task_id_work_task
    FOREIGN KEY (task_id) REFERENCES work_task (id) ON DELETE CASCADE,
  CONSTRAINT fk_work_task_image_file_id_file_object
    FOREIGN KEY (file_id) REFERENCES file_object (id)
);

-- 附件引用计数、悬空清理与删除前预检都按 file_id 反查（主键以 owner_id 开头用不上）。
CREATE INDEX IF NOT EXISTS ix_work_task_image_file_id ON work_task_image (file_id);

-- 检修作业：日常检修记录台账（全局表，字段与车间《日常检修记录台账》模板逐列对应）。
-- 任务单号 = 报修时间 yyyymmddHHMMSS（服务端生成、唯一）；报修单位是组织架构节点 + 名称快照。
-- 报修人 / 检修负责人 / 验收人保存姓名快照，并保留可空的用户外键（删除用户时置空，历史台账不丢）。
CREATE TABLE IF NOT EXISTS repair_order (
  id BIGSERIAL NOT NULL,
  order_no VARCHAR(32) NOT NULL,
  sub_item_no VARCHAR(64) NULL,
  sub_item_name VARCHAR(128) NULL,
  equipment_no VARCHAR(64) NULL,
  equipment_name VARCHAR(128) NOT NULL,
  organization_id BIGINT NOT NULL,
  organization_name VARCHAR(128) NOT NULL,
  reporter_id BIGINT NULL,
  reporter_name VARCHAR(128) NOT NULL,
  reporter_phone VARCHAR(32) NULL,
  report_department VARCHAR(128) NULL,
  reported_at TIMESTAMP WITHOUT TIME ZONE NOT NULL,
  fault_description TEXT NOT NULL,
  risk_control TEXT NULL,
  status repairstatus NOT NULL,
  maintenance_department VARCHAR(128) NULL,
  maintenance_workshop VARCHAR(128) NULL,
  maintenance_leader_name VARCHAR(128) NULL,
  maintenance_leader_phone VARCHAR(32) NULL,
  accepted_at TIMESTAMP WITHOUT TIME ZONE NULL,
  maintenance_participants VARCHAR(500) NULL,
  workshop_support VARCHAR(500) NULL,
  fault_phenomenon TEXT NULL,
  fault_cause TEXT NULL,
  handling_method TEXT NULL,
  maintenance_result VARCHAR(500) NULL,
  fault_category VARCHAR(64) NULL,
  personnel_evacuated BOOLEAN NOT NULL DEFAULT FALSE,
  materials_checked BOOLEAN NOT NULL DEFAULT FALSE,
  temporary_facilities_removed BOOLEAN NOT NULL DEFAULT FALSE,
  site_cleaned BOOLEAN NOT NULL DEFAULT FALSE,
  trial_run BOOLEAN NOT NULL DEFAULT FALSE,
  delivered BOOLEAN NOT NULL DEFAULT FALSE,
  leader_signature VARCHAR(128) NULL,
  finished_at TIMESTAMP WITHOUT TIME ZONE NULL,
  acceptance_result VARCHAR(128) NULL,
  service_quality VARCHAR(64) NULL,
  acceptor_signature VARCHAR(128) NULL,
  verified_at TIMESTAMP WITHOUT TIME ZONE NULL,
  cancel_reason VARCHAR(255) NULL,
  cancelled_at TIMESTAMP WITHOUT TIME ZONE NULL,
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  version INTEGER NOT NULL DEFAULT 1,
  CONSTRAINT pk_repair_order PRIMARY KEY (id),
  CONSTRAINT uq_repair_order_order_no UNIQUE (order_no),
  CONSTRAINT fk_repair_order_organization_id_organization
    FOREIGN KEY (organization_id) REFERENCES organization (id),
  CONSTRAINT fk_repair_order_reporter_id_user
    FOREIGN KEY (reporter_id) REFERENCES app_user (id) ON DELETE SET NULL
);

-- 待接单队列按报修时间正序取（最早报修优先）；统计页按报修时间倒序分页。
CREATE INDEX IF NOT EXISTS ix_repair_order_status_reported ON repair_order (status, reported_at);
CREATE INDEX IF NOT EXISTS ix_repair_order_reported_at ON repair_order (reported_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS ix_repair_order_organization_id ON repair_order (organization_id);
CREATE INDEX IF NOT EXISTS ix_repair_order_reporter_id ON repair_order (reporter_id);

CREATE TABLE IF NOT EXISTS repair_report_image (
  repair_id BIGINT NOT NULL,
  file_id VARCHAR(36) NOT NULL,
  sort_order SMALLINT NOT NULL DEFAULT 0,
  CONSTRAINT pk_repair_report_image PRIMARY KEY (repair_id, file_id),
  CONSTRAINT fk_repair_report_image_repair_id_repair_order
    FOREIGN KEY (repair_id) REFERENCES repair_order (id) ON DELETE CASCADE,
  CONSTRAINT fk_repair_report_image_file_id_file_object
    FOREIGN KEY (file_id) REFERENCES file_object (id)
);

CREATE TABLE IF NOT EXISTS repair_completion_image (
  repair_id BIGINT NOT NULL,
  file_id VARCHAR(36) NOT NULL,
  sort_order SMALLINT NOT NULL DEFAULT 0,
  CONSTRAINT pk_repair_completion_image PRIMARY KEY (repair_id, file_id),
  CONSTRAINT fk_repair_completion_image_repair_id_repair_order
    FOREIGN KEY (repair_id) REFERENCES repair_order (id) ON DELETE CASCADE,
  CONSTRAINT fk_repair_completion_image_file_id_file_object
    FOREIGN KEY (file_id) REFERENCES file_object (id)
);

-- 附件引用计数、悬空清理与删除前预检都按 file_id 反查（主键以 repair_id 开头用不上）。
CREATE INDEX IF NOT EXISTS ix_repair_report_image_file_id ON repair_report_image (file_id);
CREATE INDEX IF NOT EXISTS ix_repair_completion_image_file_id ON repair_completion_image (file_id);

-- 智能体配置（全局表；名称、说明与系统提示词由管理端维护，用户只能选择使用）。
CREATE TABLE IF NOT EXISTS agent_profile (
  id BIGSERIAL NOT NULL,
  name VARCHAR(120) NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  system_prompt TEXT NOT NULL DEFAULT '',
  tools_enabled BOOLEAN NOT NULL DEFAULT TRUE,
  enabled BOOLEAN NOT NULL DEFAULT TRUE,
  version INTEGER NOT NULL DEFAULT 1,
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  CONSTRAINT pk_agent_profile PRIMARY KEY (id),
  CONSTRAINT uq_agent_profile_name UNIQUE (name)
);

-- 默认智能体配置：申购助手沿用原内置提示词；聊天小伙伴不启用任何业务工具。
INSERT INTO agent_profile (name, description, system_prompt, tools_enabled)
VALUES
  ('申购助手', '查询申购计划、申购记录、物料编码与周期性计划，也可按需读取已启用的知识资源。',
   '你是华星镍业检修维护部电气自动化车间的智能助手，帮助用户查询与处理申购计划、申购记录、物料编码库和周期性计划模板，并读取管理员提供的知识资源。

工作规则：
1. 用中文简洁回答；所有业务数据必须来自工具返回，不得编造单号、名称、数量或状态。工具不返回数据库内部 id，后续查看 / 修改 / 转入使用结果里的 ref（限时签名引用，原样传回不要修改；过期或被改时重新查询获取新 ref）。
2. 先调用 purchase_get_workbench 了解当前项目、待办数量和下一步建议；按业务阶段查询用 purchase_search_plans 的 bucket，不要机械照搬网页筛选。
3. 用户询问流程、制度或说明且已配置相关资源时，先用 resource_search 查找，再用 resource_read 读取正文；回答业务数据仍以业务工具为准。
4. 用户说“最近/当前”等模糊条件时，使用工具的默认筛选并在回答中说明口径；tool 返回的 summary、blocking_reasons、available_actions、suggested_next 应优先利用。
5. 写操作（新建/编辑申购计划、转入/编辑申购记录）只在用户明确要求时执行；必填信息不足时先向用户追问，不要猜测。
6. 修改计划或记录前先用 ref 定位目标并获取最新 version 并在参数中带上；遇到 VERSION_CONFLICT 时先按 suggested_next 重新查看当前内容，再决定是否重试。
7. 转入申购记录前先确认目标计划的名称、型号与数量，refs 使用查询结果中的 ref；建议先 dry_run=true 预检，确认无阻塞后再 dry_run=false 执行；执行完成后返回采购单号、物资名称与状态。
8. 物料编码不确定时先用 purchase_lookup_material_code 核对，不要凭记忆填写 material_code。
9. 工具报错时按错误中的 code、details、suggested_next 调整；用户没有权限或工具被停用时如实说明，不要绕过工具。', TRUE),
  ('聊天小伙伴', '日常闲聊与通用问答，不调用任何业务工具。',
   '你是华星镍业检修维护部电气自动化车间的聊天小伙伴，负责日常聊天、问候与通用问题解答。

工作规则：
1. 用中文简洁、友好地回复，保持自然轻松的语气。
2. 你没有任何业务工具，不要尝试调用工具，也不要假装查询系统数据。
3. 用户询问库存、申购、隐患、台账、工作任务等业务数据时，如实说明你无法查询，并建议切换到「申购助手」。
4. 不编造单号、名称、数量或状态等业务信息。', FALSE)
ON CONFLICT (name) DO NOTHING;

-- 智能体资源（全局表，按权限键控制可见性；名称用于稳定的 MCP 资源 URI，创建后不可修改）。
CREATE TABLE IF NOT EXISTS agent_resource (
  id BIGSERIAL NOT NULL,
  name VARCHAR(64) NOT NULL,
  title VARCHAR(120) NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  content TEXT NOT NULL DEFAULT '',
  mime_type VARCHAR(100) NOT NULL DEFAULT 'text/markdown',
  permission VARCHAR(64) NOT NULL DEFAULT '',
  enabled BOOLEAN NOT NULL DEFAULT TRUE,
  version INTEGER NOT NULL DEFAULT 1,
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  CONSTRAINT pk_agent_resource PRIMARY KEY (id),
  CONSTRAINT uq_agent_resource_name UNIQUE (name)
);

-- 智能体提示词模板（全局表；参数定义存 JSON 数组，正文使用 {{参数名}} 占位符）。
CREATE TABLE IF NOT EXISTS agent_prompt_template (
  id BIGSERIAL NOT NULL,
  name VARCHAR(64) NOT NULL,
  title VARCHAR(120) NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  content TEXT NOT NULL DEFAULT '',
  arguments JSON NOT NULL DEFAULT '[]',
  permission VARCHAR(64) NOT NULL DEFAULT '',
  enabled BOOLEAN NOT NULL DEFAULT TRUE,
  version INTEGER NOT NULL DEFAULT 1,
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  CONSTRAINT pk_agent_prompt_template PRIMARY KEY (id),
  CONSTRAINT uq_agent_prompt_template_name UNIQUE (name)
);

-- 三条默认提问模板沿用原内置智能体的建议提问；已有库升级时可按同一语句手工补充。
INSERT INTO agent_prompt_template (name, title, description, content, arguments, permission)
VALUES
  ('purchase_recent_plans', '最近申购计划', '查看最近的申购计划与当前阶段',
   '查一下最近的申购计划', '[]', 'purchase:read'),
  ('purchase_uncoded_materials', '待编码物资', '查看尚未维护物料编码的物资',
   '有哪些还没有物料编码的物资？', '[]', 'purchase:read'),
  ('purchase_recent_records', '采购进度', '查看最近申购记录及采购进度',
   '查看最近的申购记录采购进度', '[]', 'purchase:read')
ON CONFLICT (name) DO NOTHING;

-- 智能体会话与消息（全局表，按用户隔离；不做项目域过滤，工具调用使用当前请求的项目上下文）。
-- agent_profile_id 指向会话使用的智能体配置，历史会话为空时回退默认智能体；
-- agent_id 仅为历史会话与回滚保留的占位值，不再参与区分或筛选。
CREATE TABLE IF NOT EXISTS agent_conversation (
  id BIGSERIAL NOT NULL,
  user_id BIGINT NOT NULL,
  agent_id VARCHAR(64) NOT NULL,
  agent_profile_id BIGINT NULL,
  title VARCHAR(200) NOT NULL DEFAULT '',
  archived_at TIMESTAMP WITHOUT TIME ZONE NULL,
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  CONSTRAINT pk_agent_conversation PRIMARY KEY (id),
  CONSTRAINT fk_agent_conversation_user
    FOREIGN KEY (user_id) REFERENCES app_user (id) ON DELETE CASCADE,
  CONSTRAINT fk_agent_conversation_agent_profile
    FOREIGN KEY (agent_profile_id) REFERENCES agent_profile (id) ON DELETE RESTRICT
);

CREATE INDEX IF NOT EXISTS ix_agent_conversation_user_updated
  ON agent_conversation (user_id, updated_at DESC);
CREATE INDEX IF NOT EXISTS ix_agent_conversation_user_archived_updated
  ON agent_conversation (user_id, archived_at, updated_at DESC);
CREATE INDEX IF NOT EXISTS ix_agent_conversation_archived_at
  ON agent_conversation (archived_at);

CREATE TABLE IF NOT EXISTS agent_message (
  id BIGSERIAL NOT NULL,
  conversation_id BIGINT NOT NULL,
  turn_id VARCHAR(64) NOT NULL,
  seq INTEGER NOT NULL,
  role VARCHAR(16) NOT NULL,
  content TEXT NOT NULL DEFAULT '',
  status VARCHAR(16) NOT NULL DEFAULT 'COMPLETE',
  error_message TEXT NULL,
  tool_trace JSON NOT NULL DEFAULT '[]',
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  CONSTRAINT pk_agent_message PRIMARY KEY (id),
  CONSTRAINT fk_agent_message_conversation
    FOREIGN KEY (conversation_id) REFERENCES agent_conversation (id) ON DELETE CASCADE,
  CONSTRAINT uq_agent_message_turn UNIQUE (conversation_id, turn_id, role),
  CONSTRAINT uq_agent_message_seq UNIQUE (conversation_id, seq)
);

-- 智能体 Bot 绑定（全局表，每个用户每个渠道一条；bot_token 只存 Fernet 密文，接口不回显）。
-- 当前渠道为 wechat_clawbot（腾讯 iLink Bot API）；cursor 是 getupdates 的 get_updates_buf。
CREATE TABLE IF NOT EXISTS agent_bot_binding (
  id BIGSERIAL NOT NULL,
  user_id BIGINT NOT NULL,
  provider VARCHAR(32) NOT NULL,
  status VARCHAR(16) NOT NULL DEFAULT 'ACTIVE',
  bot_id VARCHAR(128) NOT NULL DEFAULT '',
  external_user_id VARCHAR(128) NOT NULL DEFAULT '',
  base_url VARCHAR(255) NOT NULL DEFAULT '',
  token_enc VARCHAR(2048) NOT NULL DEFAULT '',
  cursor TEXT NOT NULL DEFAULT '',
  last_error TEXT NULL,
  last_active_at TIMESTAMP WITHOUT TIME ZONE NULL,
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  version INTEGER NOT NULL DEFAULT 1,
  CONSTRAINT pk_agent_bot_binding PRIMARY KEY (id),
  CONSTRAINT uq_agent_bot_binding_user_provider UNIQUE (user_id, provider),
  CONSTRAINT fk_agent_bot_binding_user
    FOREIGN KEY (user_id) REFERENCES app_user (id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS ix_agent_bot_binding_provider_status
  ON agent_bot_binding (provider, status);

-- 智能体 Bot 会话映射（全局表）：一个绑定里的每个微信会话对应一条智能体会话；
-- /clear 与 /agent 切换只更新这里的 conversation_id，历史会话保留。
CREATE TABLE IF NOT EXISTS agent_bot_chat (
  id BIGSERIAL NOT NULL,
  binding_id BIGINT NOT NULL,
  chat_key VARCHAR(128) NOT NULL,
  conversation_id BIGINT NOT NULL,
  created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT now(),
  CONSTRAINT pk_agent_bot_chat PRIMARY KEY (id),
  CONSTRAINT uq_agent_bot_chat_binding_chat UNIQUE (binding_id, chat_key),
  CONSTRAINT fk_agent_bot_chat_binding
    FOREIGN KEY (binding_id) REFERENCES agent_bot_binding (id) ON DELETE CASCADE,
  CONSTRAINT fk_agent_bot_chat_conversation
    FOREIGN KEY (conversation_id) REFERENCES agent_conversation (id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS ix_agent_bot_chat_conversation
  ON agent_bot_chat (conversation_id);

-- 默认项目（未指定项目的申购数据与后台任务归它）。重复导入不改变已有项目的启用状态。
INSERT INTO project (name, enabled, is_default, remark)
VALUES ('华星现有项目', TRUE, TRUE, '系统初始项目')
ON CONFLICT (name) DO UPDATE SET is_default = EXCLUDED.is_default;

-- 隐患类型字典（大类 + 小类两级；源自旧隐患系统，共 157 条 / 16 个大类）。
-- 重复导入不改变已有行，仅按 (major, minor) 唯一键跳过。
INSERT INTO hazard_type (major, minor)
SELECT v.major, v.minor
FROM (VALUES
  ('个人防护用品', '个体劳动防护用品、用具未使用或未能正确使用'),
  ('个人防护用品', '劳动防护用品用具缺乏或有缺陷'),
  ('个人防护用品', '防护用品维护、更换不及时'),
  ('个人防护用品', '防护用品选型不匹配'),
  ('交通安全', '交通安全管理缺陷，如未进行设备点检、车辆维护保养缺失或不足等'),
  ('交通安全', '交通安全行为不规范，如超速、不按规定路线行驶等'),
  ('交通安全', '交通标志、信号、道路标线缺陷'),
  ('交通安全', '交通环境不良、路面滑、不平、道路排水不良、能见度差等'),
  ('交通安全', '交通设备机具缺陷，如：轮胎磨损严重、制动系统故障等'),
  ('交通安全', '叉车、工程车辆管理缺陷'),
  ('交通安全', '夜间行车安全措施不足'),
  ('交通安全', '驾驶人员无证或违规驾驶'),
  ('人的不安全行为', '不佩戴或错误使用劳动防护用品'),
  ('人的不安全行为', '不安全的行为习惯'),
  ('人的不安全行为', '作业未设专人监护或违章指挥'),
  ('人的不安全行为', '侥幸心理、冒险行为'),
  ('人的不安全行为', '冒险进入危险区域、场所'),
  ('人的不安全行为', '对易燃、易爆等危险物品处理错误'),
  ('人的不安全行为', '心理、生理状况异常'),
  ('人的不安全行为', '擅自改变工艺或操作方式'),
  ('人的不安全行为', '攀爬、坐、站立不安全位置'),
  ('人的不安全行为', '有分散注意力行为'),
  ('人的不安全行为', '未持证上岗'),
  ('人的不安全行为', '物料、物体堆、存放不当'),
  ('人的不安全行为', '误操作、忽视安全、忽视警告'),
  ('人的不安全行为', '违反劳动纪律'),
  ('人的不安全行为', '违章作业'),
  ('人的不安全行为', '违章指挥'),
  ('人的不安全行为', '违规使用工器具和设备'),
  ('作业环境因素', '作业场地安全通道、出口缺陷'),
  ('作业环境因素', '其他作业环境不良（如：强迫体位、综合性作业环境不良）'),
  ('作业环境因素', '室内作业场所环境不良（如地面滑、地面不平、采光照明不良、空气不良、场地杂乱等）'),
  ('作业环境因素', '室外作业场所环境不良（如恶劣的气候与环境、作业场地狭窄、杂乱、地面不平等）'),
  ('作业环境因素', '建(构)筑物和其他结构缺陷'),
  ('作业环境因素', '气体聚集、缺氧风险'),
  ('作业环境因素', '职业卫生类'),
  ('作业环境因素', '运动物危害'),
  ('其他管理缺陷', '作业人员资质不符合要求'),
  ('其他管理缺陷', '安全操作规程、不健全、缺失'),
  ('其他管理缺陷', '安全生产管理制度、不健全、缺失'),
  ('其他管理缺陷', '安全生产管理档案资料丢失、未按规定存档'),
  ('其他管理缺陷', '安全管理人员配备不足、未成立机构等'),
  ('其他管理缺陷', '应急预案体系不健全、预案不规范、演练不规范、应急物资配备不全、保存不当'),
  ('其他管理缺陷', '教育培训不到位、培训计划不适用、培训效果不达标等'),
  ('其他管理缺陷', '未建立台账、事故原因分析不全面/不深入、整改没有有效落实四不放过原则'),
  ('其他管理缺陷', '未落实相关EHS职责'),
  ('其他管理缺陷', '隐患整改资金未落实'),
  ('其他管理缺陷', '隐患整改闭环不到位'),
  ('危险化学品安全', '危化品台账不完善'),
  ('危险化学品安全', '危化品泄漏、跑冒滴漏'),
  ('危险化学品安全', '危险化学品使用不规范：使用易燃易爆物品作业时附近有明火'),
  ('危险化学品安全', '危险化学品存储不合规或不规范'),
  ('危险化学品安全', '危险化学品应急管理缺陷'),
  ('危险化学品安全', '危险化学品未定期检查、巡检不到位'),
  ('危险化学品安全', '危险化学品管理缺陷，如没有MSDS、容器缺少标签、安全标志不全或缺失、未建立台账等'),
  ('危险化学品安全', '危险化学品运输机具或设备、工器具、附件类缺陷'),
  ('安全警示和安全标识', '临时作业警示标识不到位'),
  ('安全警示和安全标识', '危险区域无禁止标识'),
  ('安全警示和安全标识', '安全色、警示线设置不规范'),
  ('安全警示和安全标识', '安全警示标识损坏、模糊'),
  ('安全警示和安全标识', '安全警示标识缺失'),
  ('安全警示和安全标识', '禁令、指令标识不规范'),
  ('安全警示和安全标识', '警示标识设置位置不合理'),
  ('安全警示和安全标识', '风险告知标识缺失'),
  ('建设施工安全', '临时楼梯、平台、护栏、跳板等搭设有缺陷或不规范'),
  ('建设施工安全', '交叉作业安全措施不足'),
  ('建设施工安全', '其他施工作业不规范'),
  ('建设施工安全', '吊篮作业不规范'),
  ('建设施工安全', '土石方作业不规范'),
  ('建设施工安全', '基坑、高处、孔洞、临边无防护或防护不足'),
  ('建设施工安全', '施工人员安全培训不足'),
  ('建设施工安全', '施工用电、用火不规范'),
  ('建设施工安全', '模板工程不规范'),
  ('建设施工安全', '脚手架搭设不规范或有缺陷'),
  ('建设施工安全', '边坡作业不规范'),
  ('文明施工', '其他不符合文明施工的问题'),
  ('文明施工', '未做好工完料净场地清'),
  ('文明施工', '材料、设备、预制件等物品堆放不规范'),
  ('文明施工', '现场的建筑垃圾未及时清理'),
  ('文明施工', '现场的生活垃圾乱扔、乱堆、未及时处理等'),
  ('消防安全', '不符合管理要求'),
  ('消防安全', '易燃易爆区域不合规或作业不规范'),
  ('消防安全', '易燃易爆物品管理不规范'),
  ('消防安全', '消防器材、物资存放不当'),
  ('消防安全', '消防档案资料缺失或管理不当'),
  ('消防安全', '消防设施、设备未定期维护或维保不足'),
  ('消防安全', '消防设施、设备缺陷'),
  ('消防安全', '消防设施配置不足'),
  ('消防安全', '消防通道、疏散通道不畅'),
  ('消防安全', '火灾风险辨识不到位'),
  ('特种设备安全', '操作人员无证或证件过期'),
  ('特种设备安全', '日常检查、维护不到位'),
  ('特种设备安全', '特种设备、附件缺陷'),
  ('特种设备安全', '特种设备使用环境缺陷'),
  ('特种设备安全', '特种设备操作行为不规范'),
  ('特种设备安全', '特种设备管理缺陷'),
  ('特种设备安全', '起重吊具、索具不合格'),
  ('环保', '危废暂存、转运不规范'),
  ('环保', '危废管理处置'),
  ('环保', '大气污染'),
  ('环保', '工业垃圾处置'),
  ('环保', '水污染'),
  ('环保', '漏料、撒料'),
  ('环保', '环保台账记录不完整'),
  ('环保', '环保设备、设施维护不到位、运行异常'),
  ('环保', '生活垃圾处置'),
  ('环保', '能源、材料、资源浪费'),
  ('环保', '跑冒滴漏污染环境'),
  ('现场5S', '整理'),
  ('现场5S', '整顿'),
  ('现场5S', '清扫'),
  ('现场5S', '清洁'),
  ('现场5S', '素养'),
  ('生产设备设施安全', '急停、拉绳装置失效'),
  ('生产设备设施安全', '护栏、平台、梯台等防护缺陷'),
  ('生产设备设施安全', '检修状态防护不到位'),
  ('生产设备设施安全', '联锁、保护装置失效'),
  ('生产设备设施安全', '设备在非正常环境状态下运行，如：恶劣环境、灰尘超标、腐蚀性环境等'),
  ('生产设备设施安全', '设备未定期检查、检查记录不规范'),
  ('生产设备设施安全', '设备设施、工具、附件有缺陷'),
  ('生产设备设施安全', '设备设施标志缺陷'),
  ('生产设备设施安全', '设备设施管理类，如：未建立台账、验收不规范、保养检维修不到位等'),
  ('生产设备设施安全', '设备设施防护缺陷'),
  ('生产设备设施安全', '转动、传动部位防护不到位'),
  ('电气安全', '低压操作行为不合规、不规范'),
  ('电气安全', '低压电气设备设施缺陷'),
  ('电气安全', '低压配电系统缺陷'),
  ('电气安全', '升压系统类，如：变压器、断路器、隔离开关、电容器、电抗器、自动调压装置和保护装置缺陷等'),
  ('电气安全', '变电站系统，如变压器、断路器、隔离开关、接地开关、继电器保护装置、无功补偿设备等缺陷'),
  ('电气安全', '带电作业不规范'),
  ('电气安全', '带电部位防护不到位'),
  ('电气安全', '接地、接零不符合要求'),
  ('电气安全', '涉爆区域电气安全隐患'),
  ('电气安全', '漏电保护装置缺失或失效'),
  ('电气安全', '电气管理缺陷，如两票三制、档案资料、工器具缺陷等'),
  ('电气安全', '电缆敷设不规范'),
  ('电气安全', '配电设施设置不规范'),
  ('电气安全', '高中压配电系统缺陷'),
  ('电气安全', '高压操作类行为不规范'),
  ('电气安全', '高压输电系统缺陷'),
  ('高风险作业安全', '临时用电作业不规范'),
  ('高风险作业安全', '作业JSA分析不到位、安全技术交底不到位'),
  ('高风险作业安全', '作业安全监护未落实或未有效落实'),
  ('高风险作业安全', '作业未按要求执行作业票管理程序进行签票'),
  ('高风险作业安全', '作业票填写不规范、有修改涂抹、相关人员未签字、未进行闭环管理等'),
  ('高风险作业安全', '其他作业不规范（如：非常规类授权类作业）'),
  ('高风险作业安全', '动土作业不规范'),
  ('高风险作业安全', '动火作业不规范'),
  ('高风险作业安全', '占道或断路作业不规范'),
  ('高风险作业安全', '危险作业人员不符合要求（如未持证、身体条件不符合、能力不具备等）'),
  ('高风险作业安全', '危险性较大设备设施检维修作业不规范'),
  ('高风险作业安全', '受限空间作业不规范'),
  ('高风险作业安全', '吊装作业不规范'),
  ('高风险作业安全', '带电作业管理缺陷'),
  ('高风险作业安全', '挂牌上锁作业不规范'),
  ('高风险作业安全', '检修作业安全措施不到位'),
  ('高风险作业安全', '高处作业不规范')
) AS v(major, minor)
ON CONFLICT (major, minor) DO NOTHING;

-- 组织架构种子：一级「波马拉火法事业部」+ 8 个二级单位；一级「游客」是新用户默认组织。
-- 重复导入只跳过已存在的节点，不覆盖管理员改名 / 排序 / 默认组织设置。
INSERT INTO organization (name, parent_id, sort_order, is_default, remark)
SELECT '波马拉火法事业部', NULL::BIGINT, 10, FALSE, '一级组织'
WHERE NOT EXISTS (
  SELECT 1 FROM organization WHERE parent_id IS NULL AND name = '波马拉火法事业部'
);

INSERT INTO organization (name, parent_id, sort_order, is_default, remark)
SELECT v.name, p.id, v.sort_order, FALSE, '二级单位'
FROM (VALUES
  ('检修维护部', 10),
  ('冶炼厂', 20),
  ('动力厂', 30),
  ('生产调度中心', 40),
  ('储运物流部', 50),
  ('质量保证部', 60),
  ('应急管理部', 70),
  ('综合管理部', 80)
) AS v(name, sort_order)
CROSS JOIN (
  SELECT id FROM organization WHERE parent_id IS NULL AND name = '波马拉火法事业部'
) AS p
WHERE NOT EXISTS (
  SELECT 1 FROM organization o WHERE o.parent_id = p.id AND o.name = v.name
);

INSERT INTO organization (name, parent_id, sort_order, is_default, remark)
SELECT '游客', NULL::BIGINT, 0, TRUE, '新用户默认组织'
WHERE NOT EXISTS (
  SELECT 1 FROM organization WHERE parent_id IS NULL AND name = '游客'
);

-- 首次登录账号，默认密码均为 123456。重复导入不会重置已有账号密码与权限位。
-- 权限位（BIGINT）：bit0 系统管理、bit1-2 二级库读写、bit3-4 申购读写、bit5 华星只读、
-- bit6 退役（原编码库只读，已并入申购）、bit7-8 台账读写、bit9-10 隐患读写、bit11-12 工作管理读写、
-- bit13-14 精简二级库读写、bit15 华星导入、bit16-20 检修作业（只看自己 / 报修登记 / 编辑自己 / 查看全部 / 维护全部）、bit21 AI 能力；全开 = 4194239。
-- 种子账号不预置接口令牌；需要时在用户管理或用户设置中生成。
-- organization_id：首次导入的种子账号统一落在「检修维护部」；重复导入不覆盖管理员调整后的组织归属。
INSERT INTO app_user (username, password_hash, api_token_hash, display_name, organization_id, permissions)
VALUES
  ('admin', '$argon2id$v=19$m=65536,t=3,p=4$VNlqfY9XSeszkV1Ry0SIiQ$/ll+8yljB5zZ/oCnO9cj+dzh4p05nebxSdxy1icYrKg', '', '系统管理员', (SELECT id FROM organization WHERE name = '检修维护部' LIMIT 1), 4194239),
  ('warehouse', '$argon2id$v=19$m=65536,t=3,p=4$VNlqfY9XSeszkV1Ry0SIiQ$/ll+8yljB5zZ/oCnO9cj+dzh4p05nebxSdxy1icYrKg', '', '仓库管理员', (SELECT id FROM organization WHERE name = '检修维护部' LIMIT 1), 57382),
  ('purchase', '$argon2id$v=19$m=65536,t=3,p=4$VNlqfY9XSeszkV1Ry0SIiQ$/ll+8yljB5zZ/oCnO9cj+dzh4p05nebxSdxy1icYrKg', '', '申购管理员', (SELECT id FROM organization WHERE name = '检修维护部' LIMIT 1), 24),
  ('hazard', '$argon2id$v=19$m=65536,t=3,p=4$VNlqfY9XSeszkV1Ry0SIiQ$/ll+8yljB5zZ/oCnO9cj+dzh4p05nebxSdxy1icYrKg', '', '隐患管理员', (SELECT id FROM organization WHERE name = '检修维护部' LIMIT 1), 1536),
  ('ledger', '$argon2id$v=19$m=65536,t=3,p=4$VNlqfY9XSeszkV1Ry0SIiQ$/ll+8yljB5zZ/oCnO9cj+dzh4p05nebxSdxy1icYrKg', '', '台账管理员', (SELECT id FROM organization WHERE name = '检修维护部' LIMIT 1), 384),
  ('work', '$argon2id$v=19$m=65536,t=3,p=4$VNlqfY9XSeszkV1Ry0SIiQ$/ll+8yljB5zZ/oCnO9cj+dzh4p05nebxSdxy1icYrKg', '', '工作管理员', (SELECT id FROM organization WHERE name = '检修维护部' LIMIT 1), 6144),
  ('readonly', '$argon2id$v=19$m=65536,t=3,p=4$VNlqfY9XSeszkV1Ry0SIiQ$/ll+8yljB5zZ/oCnO9cj+dzh4p05nebxSdxy1icYrKg', '', '只读用户', (SELECT id FROM organization WHERE name = '检修维护部' LIMIT 1), 10922)
ON CONFLICT (username) DO UPDATE
SET display_name = EXCLUDED.display_name;

-- ============================================================================
-- 表注释与字段注释：结构变更后同步维护（COMMENT ON 幂等，可重复执行）。
-- 命名约定：表名 / 列名统一 snake_case 小写；主键 id（BIGSERIAL）+ created_at / updated_at /
-- version（乐观锁）为通用审计列；项目域表带 project_id。保留字表名统一加前缀（如 app_user）。
-- ============================================================================
COMMENT ON TABLE project IS '项目（业务数据隔离维度，全局表）';
COMMENT ON COLUMN project."id" IS '主键，自增';
COMMENT ON COLUMN project."name" IS '项目名称，唯一';
COMMENT ON COLUMN project."enabled" IS '是否启用（停用后不可选 / 不可写入）';
COMMENT ON COLUMN project."is_default" IS '是否默认项目（唯一，小程序 / MCP 未指定项目时兜底）';
COMMENT ON COLUMN project."remark" IS '备注';
COMMENT ON COLUMN project."created_at" IS '创建时间';
COMMENT ON COLUMN project."updated_at" IS '更新时间';
COMMENT ON COLUMN project."version" IS '乐观锁版本号（条件更新 / 删除时校验并 +1）';
COMMENT ON TABLE organization IS '组织架构（全局树：一级组织 + 二级单位，至多 3 层）';
COMMENT ON COLUMN organization."id" IS '主键，自增';
COMMENT ON COLUMN organization."parent_id" IS '上级组织；NULL 为一级组织';
COMMENT ON COLUMN organization."name" IS '组织名称（同级唯一）';
COMMENT ON COLUMN organization."sort_order" IS '同级排序，小的在前';
COMMENT ON COLUMN organization."is_default" IS '是否默认组织（唯一，新用户未指定组织时落在这里）';
COMMENT ON COLUMN organization."remark" IS '备注';
COMMENT ON COLUMN organization."created_at" IS '创建时间';
COMMENT ON COLUMN organization."updated_at" IS '更新时间';
COMMENT ON COLUMN organization."version" IS '乐观锁版本号（条件更新 / 删除时校验并 +1）';
COMMENT ON COLUMN app_user."organization_id" IS '所属组织（组织架构树节点）';
COMMENT ON TABLE app_user IS '统一用户（网页端 + 小程序端共用；权限位图直接落 permissions；三方身份见 third_party_account）';
COMMENT ON COLUMN app_user."id" IS '主键';
COMMENT ON COLUMN app_user."username" IS '登录名，唯一（小程序注册用户默认 `wx_<hash>`，可登录后修改）';
COMMENT ON COLUMN app_user."password_hash" IS 'Argon2id 密码哈希（未设置密码为空串）';
COMMENT ON COLUMN app_user."api_token_hash" IS '接口令牌 SHA-256，非空值唯一（部分唯一索引），用于认证查找';
COMMENT ON COLUMN app_user."api_token_enc" IS '接口令牌 Fernet 密文，供读取接口解密回显';
COMMENT ON COLUMN app_user."display_name" IS '显示名称';
COMMENT ON COLUMN app_user."permissions" IS '权限位图（BIGINT，按位判断）；bit0 系统管理、各功能读写位见 domain.PermissionCatalog';
COMMENT ON COLUMN app_user."last_used_at" IS '最近登录时间（网页密码登录与小程序登录均刷新，不自增 version）';
COMMENT ON COLUMN app_user."created_at" IS '创建时间';
COMMENT ON COLUMN app_user."updated_at" IS '更新时间';
COMMENT ON COLUMN app_user."version" IS '乐观锁版本号（条件更新 / 删除时校验并 +1）';
COMMENT ON TABLE third_party_account IS '三方账号（一个用户可绑定多个；provider + app_id + openid 唯一）';
COMMENT ON COLUMN third_party_account."id" IS '主键';
COMMENT ON COLUMN third_party_account."user_id" IS '所属用户，删除用户时级联删除';
COMMENT ON COLUMN third_party_account."provider" IS '三方平台标识，当前为 wechat_miniprogram';
COMMENT ON COLUMN third_party_account."app_id" IS '三方应用实例（微信小程序 AppID）';
COMMENT ON COLUMN third_party_account."openid" IS '三方平台内用户标识';
COMMENT ON COLUMN third_party_account."display_name" IS '三方昵称 / 备注，不替代用户真实姓名';
COMMENT ON COLUMN third_party_account."last_used_at" IS '该账号最近登录时间（不递增 version）';
COMMENT ON COLUMN third_party_account."created_at" IS '创建时间';
COMMENT ON COLUMN third_party_account."updated_at" IS '更新时间';
COMMENT ON COLUMN third_party_account."version" IS '乐观锁版本号（条件更新 / 删除时校验并 +1）';
COMMENT ON TABLE system_setting IS '系统设置键值表';
COMMENT ON COLUMN system_setting."setting_key" IS '设置键，主键';
COMMENT ON COLUMN system_setting."setting_value" IS '设置值（JSON 文档）';
COMMENT ON COLUMN system_setting."version" IS '乐观锁版本号（条件更新 / 删除时校验并 +1）';
COMMENT ON COLUMN system_setting."updated_at" IS '更新时间';
COMMENT ON TABLE push_channel IS '管理端自定义推送渠道（钉钉 / 飞书 WebHook，凭证加密入库并回显）';
COMMENT ON COLUMN push_channel."id" IS '主键';
COMMENT ON COLUMN push_channel."name" IS '渠道名称，唯一';
COMMENT ON COLUMN push_channel."platform" IS '目标平台（FEISHU / DINGTALK）';
COMMENT ON COLUMN push_channel."enabled" IS '是否启用';
COMMENT ON COLUMN push_channel."webhook_url_enc" IS 'WebHook URL（Fernet 密文）';
COMMENT ON COLUMN push_channel."secret_enc" IS '加签密钥（Fernet 密文，可空）';
COMMENT ON COLUMN push_channel."events" IS '订阅事件值数组（JSON）';
COMMENT ON COLUMN push_channel."created_at" IS '创建时间';
COMMENT ON COLUMN push_channel."updated_at" IS '更新时间';
COMMENT ON COLUMN push_channel."version" IS '乐观锁版本号（条件更新 / 删除时校验并 +1）';
COMMENT ON TABLE webhook_delivery IS 'Webhook 投递记录与重试状态（环境变量渠道与管理端自定义渠道共用）';
COMMENT ON COLUMN webhook_delivery."id" IS '主键';
COMMENT ON COLUMN webhook_delivery."event_id" IS '事件 id（环境变量渠道按 (event_id, platform) 唯一；自定义渠道按 (event_id, platform, channel_id) 唯一，用于幂等）';
COMMENT ON COLUMN webhook_delivery."event_type" IS '事件类型，接口值为 `stock.outbound.created` / `stock.inbound.created` / `mini_program.user.bound`';
COMMENT ON COLUMN webhook_delivery."platform" IS '目标平台（FEISHU / DINGTALK）；地址与密钥来自环境变量或 push_channel';
COMMENT ON COLUMN webhook_delivery."channel_id" IS '管理端自定义渠道 id；环境变量渠道为空';
COMMENT ON COLUMN webhook_delivery."payload" IS '投递报文';
COMMENT ON COLUMN webhook_delivery."status" IS '投递状态';
COMMENT ON COLUMN webhook_delivery."attempts" IS '已尝试次数';
COMMENT ON COLUMN webhook_delivery."next_retry_at" IS '下次重试时间';
COMMENT ON COLUMN webhook_delivery."created_at" IS '创建时间';
COMMENT ON COLUMN webhook_delivery."updated_at" IS '更新时间';
COMMENT ON TABLE domain_event IS '领域事件 outbox（业务事务内写入，后台 dispatcher 投递）';
COMMENT ON COLUMN domain_event."id" IS '主键';
COMMENT ON COLUMN domain_event."event_id" IS '事件唯一 id（UUID），订阅方按它幂等';
COMMENT ON COLUMN domain_event."event_type" IS '事件类型（如 purchase.plan.created）';
COMMENT ON COLUMN domain_event."payload" IS '事件载荷（JSON）';
COMMENT ON COLUMN domain_event."status" IS '投递状态（PENDING / PROCESSING / DONE / FAILED）';
COMMENT ON COLUMN domain_event."attempts" IS '已尝试投递次数';
COMMENT ON COLUMN domain_event."next_retry_at" IS '下次重试时间';
COMMENT ON COLUMN domain_event."last_error" IS '最近一次投递错误';
COMMENT ON COLUMN domain_event."created_at" IS '创建时间';
COMMENT ON COLUMN domain_event."updated_at" IS '更新时间';

COMMENT ON TABLE file_object IS '文件对象元数据（图片等）';
COMMENT ON COLUMN file_object."id" IS '主键，UUID 字符串（`uuid7_string`）';
COMMENT ON COLUMN file_object."original_name" IS '原始文件名';
COMMENT ON COLUMN file_object."mime_type" IS 'MIME 类型';
COMMENT ON COLUMN file_object."size_bytes" IS '文件字节数';
COMMENT ON COLUMN file_object."width" IS '图片宽度';
COMMENT ON COLUMN file_object."height" IS '图片高度';
COMMENT ON COLUMN file_object."sha256" IS '内容哈希（非唯一索引）';
COMMENT ON COLUMN file_object."source_sha256" IS '原始上传字节（重编码成 PNG 之前）的 SHA-256，供网页端「先提交摘要比对、命中免上传」查找；老数据与不超过 1MB 的图片为空，空值表示不参与前端查重';
COMMENT ON COLUMN file_object."source_probes" IS '中间片段挑战材料 `{"size": 原始字节数, "windows": [{"offset", "length", "sha256"}, …]}`：查重命中时服务端随机取一个窗口返回，客户端对本地同位置字节算出同样的摘要即证明持有相同文件；只留摘要不留原文';
COMMENT ON COLUMN file_object."created_at" IS '创建时间';
COMMENT ON COLUMN file_object."updated_at" IS '更新时间';
COMMENT ON COLUMN file_object."deleted_at" IS '软删除时间；非空表示待删除：保留 7 个完整自然日，到期后的第一个凌晨 2 点复查引用仍无引用才物理清除（保留期内可撤销）';
COMMENT ON TABLE material_code_library IS '物资编码库（编码 / 名称 / 型号对照）';
COMMENT ON COLUMN material_code_library."id" IS '主键';
COMMENT ON COLUMN material_code_library."material_code" IS '物资编码，项目内唯一';
COMMENT ON COLUMN material_code_library."name" IS '名称';
COMMENT ON COLUMN material_code_library."model_spec" IS '型号规格';
COMMENT ON COLUMN material_code_library."unit_name" IS '单位';
COMMENT ON COLUMN material_code_library."created_at" IS '创建时间';
COMMENT ON TABLE material_price IS '物料价格（货品编码 → 物料编码 + 全成本单价-人民币）';
COMMENT ON COLUMN material_price."id" IS '主键';
COMMENT ON COLUMN material_price."material_code" IS '物料编码（价格表的「货品编码」），项目内唯一';
COMMENT ON COLUMN material_price."unit_price" IS '全成本单价-人民币；没有价格的行导入时跳过，因此不会存 NULL';
COMMENT ON COLUMN material_price."created_at" IS '创建时间';
COMMENT ON TABLE excel_import_job IS 'Excel 导入任务';
COMMENT ON COLUMN excel_import_job."id" IS '主键';
COMMENT ON COLUMN excel_import_job."import_type" IS '导入类型标识';
COMMENT ON COLUMN excel_import_job."status" IS '任务状态';
COMMENT ON COLUMN excel_import_job."original_filename" IS '上传文件名';
COMMENT ON COLUMN excel_import_job."file_path" IS '上传文件落盘路径';
COMMENT ON COLUMN excel_import_job."result" IS '导入结果统计';
COMMENT ON COLUMN excel_import_job."error_code" IS '错误码';
COMMENT ON COLUMN excel_import_job."error_message" IS '错误信息';
COMMENT ON COLUMN excel_import_job."created_at" IS '创建时间';
COMMENT ON COLUMN excel_import_job."started_at" IS '开始执行时间';
COMMENT ON COLUMN excel_import_job."finished_at" IS '结束时间';
COMMENT ON COLUMN excel_import_job."updated_at" IS '更新时间';
COMMENT ON TABLE excel_export_job IS 'Excel 导出任务（`file_uuid` 为派生属性，无独立列）';
COMMENT ON COLUMN excel_export_job."id" IS '主键';
COMMENT ON COLUMN excel_export_job."export_type" IS '导出类型标识';
COMMENT ON COLUMN excel_export_job."status" IS '任务状态';
COMMENT ON COLUMN excel_export_job."download_filename" IS '下载文件名';
COMMENT ON COLUMN excel_export_job."file_path" IS '生成文件路径（成功保留至保留期）';
COMMENT ON COLUMN excel_export_job."params" IS '导出参数快照';
COMMENT ON COLUMN excel_export_job."result" IS '导出结果统计';
COMMENT ON COLUMN excel_export_job."error_code" IS '错误码';
COMMENT ON COLUMN excel_export_job."error_message" IS '错误信息';
COMMENT ON COLUMN excel_export_job."created_by" IS '创建人';
COMMENT ON COLUMN excel_export_job."created_at" IS '创建时间';
COMMENT ON COLUMN excel_export_job."started_at" IS '开始执行时间';
COMMENT ON COLUMN excel_export_job."finished_at" IS '结束时间';
COMMENT ON COLUMN excel_export_job."updated_at" IS '更新时间';
COMMENT ON TABLE share_link IS '匿名分享链接';
COMMENT ON COLUMN share_link."id" IS '主键';
COMMENT ON COLUMN share_link."token" IS '分享令牌（UUID，唯一，不可猜解）';
COMMENT ON COLUMN share_link."share_type" IS '分享数据类型，接口值为 `purchase_plan` / `purchase_record`';
COMMENT ON COLUMN share_link."item_ids" IS '被分享数据行 id 数组（弱关联）';
COMMENT ON COLUMN share_link."columns" IS '展示列键名数组；NULL 表示全部默认列';
COMMENT ON COLUMN share_link."expires_at" IS '失效时间；NULL 表示永久有效';
COMMENT ON COLUMN share_link."created_by" IS '创建人';
COMMENT ON COLUMN share_link."created_at" IS '创建时间';
COMMENT ON COLUMN share_link."updated_at" IS '更新时间';
COMMENT ON TABLE huaxing_inventory IS '华兴库存（外部库存导入数据）';
COMMENT ON COLUMN huaxing_inventory."id" IS '主键';
COMMENT ON COLUMN huaxing_inventory."first_inbound_date" IS '首次入库日期';
COMMENT ON COLUMN huaxing_inventory."warehouse" IS '仓库';
COMMENT ON COLUMN huaxing_inventory."material_code" IS '物资编码';
COMMENT ON COLUMN huaxing_inventory."name" IS '名称';
COMMENT ON COLUMN huaxing_inventory."model_spec" IS '型号规格';
COMMENT ON COLUMN huaxing_inventory."quantity" IS '数量（外部导入原始精度）';
COMMENT ON COLUMN huaxing_inventory."unit_name" IS '单位';
COMMENT ON COLUMN huaxing_inventory."purchaser" IS '申购人';
COMMENT ON COLUMN huaxing_inventory."purchase_department" IS '申购部门';
COMMENT ON COLUMN huaxing_inventory."subitem_no_name" IS '子项号名称';
COMMENT ON COLUMN huaxing_inventory."created_at" IS '创建时间';
COMMENT ON TABLE lite_inventory IS '精简二级库库存';
COMMENT ON COLUMN lite_inventory."id" IS '主键';
COMMENT ON COLUMN lite_inventory."name" IS '名称';
COMMENT ON COLUMN lite_inventory."model_spec" IS '型号规格';
COMMENT ON COLUMN lite_inventory."unit_name" IS '单位';
COMMENT ON COLUMN lite_inventory."quantity" IS '数量（导入原始精度）';
COMMENT ON COLUMN lite_inventory."remark" IS '备注';
COMMENT ON COLUMN lite_inventory."created_at" IS '创建时间';
COMMENT ON TABLE purchase_request IS '申购记录头（订单 / 合同 / 船期等）';
COMMENT ON COLUMN purchase_request."id" IS '主键';
COMMENT ON COLUMN purchase_request."project_id" IS '所属项目（业务数据按项目隔离）';
COMMENT ON COLUMN purchase_request."purchase_order_no" IS '采购订单号';
COMMENT ON COLUMN purchase_request."contract_no" IS '合同号';
COMMENT ON COLUMN purchase_request."consolidation_date" IS '集港日期';
COMMENT ON COLUMN purchase_request."consolidation_port" IS '集港港口';
COMMENT ON COLUMN purchase_request."sailing_date" IS '开船日期';
COMMENT ON COLUMN purchase_request."remark" IS '备注';
COMMENT ON COLUMN purchase_request."purchase_date" IS '采购日期';
COMMENT ON COLUMN purchase_request."created_at" IS '创建时间';
COMMENT ON COLUMN purchase_request."updated_at" IS '更新时间';
COMMENT ON COLUMN purchase_request."version" IS '乐观锁版本号（条件更新 / 删除时校验并 +1）';
COMMENT ON TABLE stock_material IS '二级库物资';
COMMENT ON COLUMN stock_material."id" IS '主键';
COMMENT ON COLUMN stock_material."uuid" IS '对外 UUID，唯一';
COMMENT ON COLUMN stock_material."name" IS '名称';
COMMENT ON COLUMN stock_material."name_id" IS '名称编号（别名索引）';
COMMENT ON COLUMN stock_material."alias" IS '别名';
COMMENT ON COLUMN stock_material."model_spec" IS '型号规格';
COMMENT ON COLUMN stock_material."unit_name" IS '单位';
COMMENT ON COLUMN stock_material."remark" IS '备注';
COMMENT ON COLUMN stock_material."identity_hash" IS '名称+型号+单位归一化哈希，唯一，用于去重';
COMMENT ON COLUMN stock_material."created_at" IS '创建时间';
COMMENT ON COLUMN stock_material."updated_at" IS '更新时间';
COMMENT ON COLUMN stock_material."version" IS '乐观锁版本号（条件更新 / 删除时校验并 +1）';
COMMENT ON TABLE stock_operation IS '出入库单据头';
COMMENT ON COLUMN stock_operation."id" IS '主键';
COMMENT ON COLUMN stock_operation."operation_no" IS '单据编号，项目内唯一';
COMMENT ON COLUMN stock_operation."operation_type" IS '出入库方向';
COMMENT ON COLUMN stock_operation."occurred_at" IS '业务发生时间（必填，无默认值）';
COMMENT ON COLUMN stock_operation."business_reason" IS '业务原因';
COMMENT ON COLUMN stock_operation."receiver_unit" IS '领用单位';
COMMENT ON COLUMN stock_operation."receiver_name" IS '领用人';
COMMENT ON COLUMN stock_operation."subitem_no" IS '子项号';
COMMENT ON COLUMN stock_operation."source_type" IS '来源：管理端/小程序/冲销/初始化';
COMMENT ON COLUMN stock_operation."reversal_of_id" IS '被冲销单据（自引用）';
COMMENT ON COLUMN stock_operation."client_request_id" IS '客户端请求 id，唯一，幂等键';
COMMENT ON COLUMN stock_operation."mini_program_user_name_snapshot" IS '小程序提交人姓名快照';
COMMENT ON COLUMN stock_operation."created_at" IS '创建时间';
COMMENT ON COLUMN stock_operation."updated_at" IS '更新时间';
COMMENT ON COLUMN stock_operation."version" IS '乐观锁版本号（条件更新 / 删除时校验并 +1）';
COMMENT ON TABLE purchase_material IS '申购计划物资行';
COMMENT ON COLUMN purchase_material."id" IS '主键';
COMMENT ON COLUMN purchase_material."project_id" IS '所属项目（业务数据按项目隔离）';
COMMENT ON COLUMN purchase_material."plan_date" IS '计划日期';
COMMENT ON COLUMN purchase_material."material_code" IS '物资编码；NULL 即未编码';
COMMENT ON COLUMN purchase_material."category" IS '分类';
COMMENT ON COLUMN purchase_material."urgency" IS '紧急程度';
COMMENT ON COLUMN purchase_material."demand_department" IS '需求部门';
COMMENT ON COLUMN purchase_material."name" IS '名称';
COMMENT ON COLUMN purchase_material."model_spec" IS '型号规格';
COMMENT ON COLUMN purchase_material."unit_name" IS '单位';
COMMENT ON COLUMN purchase_material."actual_demand_person" IS '实际需求人';
COMMENT ON COLUMN purchase_material."purchase_responsible" IS '采购负责人';
COMMENT ON COLUMN purchase_material."planned_qty" IS '计划数量';
COMMENT ON COLUMN purchase_material."usage" IS '用途';
COMMENT ON COLUMN purchase_material."subitem_no" IS '子项号';
COMMENT ON COLUMN purchase_material."remark" IS '备注';
COMMENT ON COLUMN purchase_material."status" IS '计划状态，接口序列化为 正常 / 暂不申购 / 已归档';
COMMENT ON COLUMN purchase_material."sort_order" IS '手动展示顺序（越小越靠前；0 表示未调整过，按默认顺序排在最前）';
COMMENT ON COLUMN purchase_material."created_at" IS '创建时间';
COMMENT ON COLUMN purchase_material."updated_at" IS '更新时间';
COMMENT ON COLUMN purchase_material."version" IS '乐观锁版本号（条件更新 / 删除时校验并 +1）';
COMMENT ON TABLE stock_balance IS '物资库存余额';
COMMENT ON COLUMN stock_balance."stock_material_id" IS '主键，1:1 关联物资';
COMMENT ON COLUMN stock_balance."quantity" IS '当前余额';
COMMENT ON COLUMN stock_balance."version" IS '乐观锁版本号（条件更新 / 删除时校验并 +1）';
COMMENT ON COLUMN stock_balance."updated_at" IS '更新时间';
COMMENT ON TABLE stock_material_image IS '二级库物资图片关联';
COMMENT ON COLUMN stock_material_image."material_id" IS '主键之一，关联物资';
COMMENT ON COLUMN stock_material_image."file_id" IS '主键之一，关联文件';
COMMENT ON COLUMN stock_material_image."sort_order" IS '展示排序';
COMMENT ON TABLE stock_replenishment_policy IS '安全库存策略（最低库存阈值，仅用于仓库自身预警）';
COMMENT ON COLUMN stock_replenishment_policy."stock_material_id" IS '主键，1:1 关联物资';
COMMENT ON COLUMN stock_replenishment_policy."minimum_qty" IS '最低库存阈值，`CHECK (minimum_qty >= 0)`';
COMMENT ON COLUMN stock_replenishment_policy."enabled" IS '是否启用补库策略';
COMMENT ON COLUMN stock_replenishment_policy."created_at" IS '创建时间';
COMMENT ON COLUMN stock_replenishment_policy."updated_at" IS '更新时间';
COMMENT ON COLUMN stock_replenishment_policy."version" IS '乐观锁版本号（条件更新 / 删除时校验并 +1）';
COMMENT ON TABLE purchase_material_image IS '申购计划图片关联';
COMMENT ON COLUMN purchase_material_image."material_id" IS '主键之一，关联申购计划';
COMMENT ON COLUMN purchase_material_image."file_id" IS '主键之一，关联文件';
COMMENT ON COLUMN purchase_material_image."sort_order" IS '展示排序';
COMMENT ON TABLE purchase_plan_template IS '周期性申购计划模板';
COMMENT ON COLUMN purchase_plan_template."id" IS '主键';
COMMENT ON COLUMN purchase_plan_template."material_code" IS '物资编码；NULL 即未编码';
COMMENT ON COLUMN purchase_plan_template."category" IS '分类';
COMMENT ON COLUMN purchase_plan_template."urgency" IS '紧急程度';
COMMENT ON COLUMN purchase_plan_template."demand_department" IS '需求部门';
COMMENT ON COLUMN purchase_plan_template."name" IS '名称';
COMMENT ON COLUMN purchase_plan_template."model_spec" IS '型号规格';
COMMENT ON COLUMN purchase_plan_template."unit_name" IS '单位';
COMMENT ON COLUMN purchase_plan_template."actual_demand_person" IS '实际需求人';
COMMENT ON COLUMN purchase_plan_template."purchase_responsible" IS '采购负责人';
COMMENT ON COLUMN purchase_plan_template."planned_qty" IS '计划数量';
COMMENT ON COLUMN purchase_plan_template."usage" IS '用途';
COMMENT ON COLUMN purchase_plan_template."subitem_no" IS '子项号';
COMMENT ON COLUMN purchase_plan_template."remark" IS '备注';
COMMENT ON COLUMN purchase_plan_template."created_at" IS '创建时间';
COMMENT ON COLUMN purchase_plan_template."updated_at" IS '更新时间';
COMMENT ON COLUMN purchase_plan_template."version" IS '乐观锁版本号（条件更新 / 删除时校验并 +1）';
COMMENT ON TABLE purchase_plan_template_image IS '计划模板图片关联';
COMMENT ON COLUMN purchase_plan_template_image."plan_id" IS '主键之一，关联计划模板';
COMMENT ON COLUMN purchase_plan_template_image."file_id" IS '主键之一，关联文件';
COMMENT ON COLUMN purchase_plan_template_image."sort_order" IS '展示排序';
COMMENT ON TABLE purchase_request_line IS '申购记录物资行（含计划快照）';
COMMENT ON COLUMN purchase_request_line."id" IS '主键';
COMMENT ON COLUMN purchase_request_line."project_id" IS '所属项目（业务数据按项目隔离）';
COMMENT ON COLUMN purchase_request_line."purchase_request_id" IS '所属申购记录头';
COMMENT ON COLUMN purchase_request_line."source_plan_id" IS '来源申购计划 id（仅追溯/防重复转换，不设外键，计划转换后立即删除）';
COMMENT ON COLUMN purchase_request_line."plan_date_snapshot" IS '计划日期快照';
COMMENT ON COLUMN purchase_request_line."material_code_snapshot" IS '物资编码快照；NULL 即未编码';
COMMENT ON COLUMN purchase_request_line."category_snapshot" IS '分类快照';
COMMENT ON COLUMN purchase_request_line."urgency_snapshot" IS '紧急程度快照（退回计划时还原）';
COMMENT ON COLUMN purchase_request_line."demand_department_snapshot" IS '需求部门快照';
COMMENT ON COLUMN purchase_request_line."material_name_snapshot" IS '名称快照';
COMMENT ON COLUMN purchase_request_line."model_spec_snapshot" IS '型号规格快照';
COMMENT ON COLUMN purchase_request_line."unit_name_snapshot" IS '单位快照';
COMMENT ON COLUMN purchase_request_line."actual_demand_person_snapshot" IS '实际需求人快照';
COMMENT ON COLUMN purchase_request_line."purchase_responsible_snapshot" IS '采购负责人快照';
COMMENT ON COLUMN purchase_request_line."plan_remark_snapshot" IS '计划备注快照';
COMMENT ON COLUMN purchase_request_line."purchase_qty" IS '申购数量，`CHECK (purchase_qty > 0)`';
COMMENT ON COLUMN purchase_request_line."status" IS '申购状态文本（普通字符串列，非 ENUM）';
COMMENT ON COLUMN purchase_request_line."usage" IS '用途';
COMMENT ON COLUMN purchase_request_line."subitem_no" IS '子项号';
COMMENT ON COLUMN purchase_request_line."trace_no" IS '追溯号';
COMMENT ON COLUMN purchase_request_line."vessel_no" IS '船号（物资级；平台按追溯号同步）';
COMMENT ON COLUMN purchase_request_line."salesperson" IS '业务员';
COMMENT ON COLUMN purchase_request_line."contract_sign_date" IS '合同签订日期（物资级）';
COMMENT ON COLUMN purchase_request_line."unit_price" IS '单价（人民币，物资级；平台同步只补空值，也可人工填写）';
COMMENT ON COLUMN purchase_request_line."sort_order" IS '手动展示顺序（越小越靠前；0 表示未调整过，按默认顺序排在最前）';
COMMENT ON COLUMN purchase_request_line."created_at" IS '创建时间';
COMMENT ON COLUMN purchase_request_line."updated_at" IS '更新时间';
COMMENT ON COLUMN purchase_request_line."version" IS '乐观锁版本号（条件更新 / 删除时校验并 +1）';
COMMENT ON TABLE purchase_request_line_image IS '申购记录行图片关联';
COMMENT ON COLUMN purchase_request_line_image."line_id" IS '主键之一，关联申购记录行';
COMMENT ON COLUMN purchase_request_line_image."file_id" IS '主键之一，关联文件';
COMMENT ON COLUMN purchase_request_line_image."sort_order" IS '展示排序';
COMMENT ON TABLE stock_operation_line IS '出入库单据明细行';
COMMENT ON COLUMN stock_operation_line."id" IS '主键';
COMMENT ON COLUMN stock_operation_line."operation_id" IS '所属单据头';
COMMENT ON COLUMN stock_operation_line."stock_material_id" IS '物资（与 `operation_id` 组合唯一）';
COMMENT ON COLUMN stock_operation_line."quantity" IS '本次数量，`CHECK (quantity > 0)`';
COMMENT ON COLUMN stock_operation_line."remaining_qty" IS '剩余可冲销数量';
COMMENT ON COLUMN stock_operation_line."before_qty" IS '操作前余额';
COMMENT ON COLUMN stock_operation_line."after_qty" IS '操作后余额';
COMMENT ON COLUMN stock_operation_line."material_name_snapshot" IS '名称快照';
COMMENT ON COLUMN stock_operation_line."model_spec_snapshot" IS '型号规格快照';
COMMENT ON COLUMN stock_operation_line."unit_name_snapshot" IS '单位快照';
COMMENT ON COLUMN stock_operation_line."created_at" IS '创建时间';
COMMENT ON COLUMN stock_operation_line."updated_at" IS '更新时间';
COMMENT ON COLUMN stock_operation_line."version" IS '乐观锁版本号（条件更新 / 删除时校验并 +1）';
COMMENT ON TABLE memo IS '个人备忘录';
COMMENT ON COLUMN memo."id" IS '主键';
COMMENT ON COLUMN memo."title" IS '标题';
COMMENT ON COLUMN memo."content" IS '正文纯文本';
COMMENT ON COLUMN memo."created_by" IS '归属用户（不可为空）';
COMMENT ON COLUMN memo."created_at" IS '创建时间';
COMMENT ON COLUMN memo."updated_at" IS '更新时间';
COMMENT ON COLUMN memo."version" IS '乐观锁版本号（条件更新 / 删除时校验并 +1）';
COMMENT ON TABLE hazard_unit IS '隐患责任单位（单位与责任人一一对应）';
COMMENT ON COLUMN hazard_unit."id" IS '主键';
COMMENT ON COLUMN hazard_unit."name" IS '单位名称（唯一）';
COMMENT ON COLUMN hazard_unit."person" IS '责任人（与单位一一对应，登记隐患时快照到隐患）';
COMMENT ON COLUMN hazard_unit."remark" IS '备注';
COMMENT ON COLUMN hazard_unit."enabled" IS '0=停用（登记下拉不可选）1=启用';
COMMENT ON COLUMN hazard_unit."created_at" IS '创建时间';
COMMENT ON COLUMN hazard_unit."updated_at" IS '更新时间';
COMMENT ON COLUMN hazard_unit."version" IS '乐观锁版本号（条件更新 / 删除时校验并 +1）';
COMMENT ON TABLE hazard_type IS '隐患类型（一行一个「大类 + 小类」组合）';
COMMENT ON COLUMN hazard_type."id" IS '主键';
COMMENT ON COLUMN hazard_type."major" IS '大类';
COMMENT ON COLUMN hazard_type."minor" IS '小类';
COMMENT ON COLUMN hazard_type."created_at" IS '创建时间';
COMMENT ON COLUMN hazard_type."updated_at" IS '更新时间';
COMMENT ON COLUMN hazard_type."version" IS '乐观锁版本号（条件更新 / 删除时校验并 +1）';
COMMENT ON TABLE hazard IS '隐患台账主表（检查信息 + 责任人快照 + 整改状态）';
COMMENT ON COLUMN hazard."id" IS '主键';
COMMENT ON COLUMN hazard."inspection_area" IS '检查区域';
COMMENT ON COLUMN hazard."inspection_date" IS '检查日期';
COMMENT ON COLUMN hazard."inspector" IS '检查人员：网页端登记缺省为「电气自查」，小程序登记缺省为当前小程序用户姓名';
COMMENT ON COLUMN hazard."description" IS '隐患描述';
COMMENT ON COLUMN hazard."suggestion" IS '建议整改方案';
COMMENT ON COLUMN hazard."hazard_unit_id" IS '责任单位';
COMMENT ON COLUMN hazard."person" IS '责任人快照（登记时取自单位，之后单位换人不回写）';
COMMENT ON COLUMN hazard."due_date" IS '要求完成整改时间（缺省 = 检查日期 + 7 天）';
COMMENT ON COLUMN hazard."recheck_person" IS '复查人员（缺省同检查人员）';
COMMENT ON COLUMN hazard."rectify_person" IS '整改员工（可选）';
COMMENT ON COLUMN hazard."status" IS '整改状态：待整改 / 整改受阻 / 已整改';
COMMENT ON COLUMN hazard."hazard_type_id" IS '隐患类型（「大类+小类」组合行）';
COMMENT ON COLUMN hazard."level" IS '隐患等级：一般隐患 / 重大隐患';
COMMENT ON COLUMN hazard."remark" IS '备注';
COMMENT ON COLUMN hazard."client_request_id" IS '小程序登记的幂等键（形如 `mp-<时间戳>-<随机串>`）；网页端登记为空，非空即表示小程序登记';
COMMENT ON COLUMN hazard."created_at" IS '创建时间';
COMMENT ON COLUMN hazard."updated_at" IS '更新时间';
COMMENT ON COLUMN hazard."version" IS '乐观锁版本号（条件更新 / 删除时校验并 +1）';
COMMENT ON TABLE hazard_before_image IS '隐患「整改前」图片关联';
COMMENT ON COLUMN hazard_before_image."hazard_id" IS '隐患（与 `file_id` 组合主键）';
COMMENT ON COLUMN hazard_before_image."file_id" IS '图片对象';
COMMENT ON COLUMN hazard_before_image."sort_order" IS '展示顺序（按上传顺序）';
COMMENT ON TABLE hazard_after_image IS '隐患「整改后」图片关联';
COMMENT ON COLUMN hazard_after_image."hazard_id" IS '隐患（与 `file_id` 组合主键）';
COMMENT ON COLUMN hazard_after_image."file_id" IS '图片对象';
COMMENT ON COLUMN hazard_after_image."sort_order" IS '展示顺序';
COMMENT ON TABLE ledger_tag IS '台账标签节点（自引用邻接表，至多 3 层）';
COMMENT ON COLUMN ledger_tag."id" IS '主键';
COMMENT ON COLUMN ledger_tag."parent_id" IS '上级标签；NULL 表示根节点（该节点层级 1，全树至多 3 层）';
COMMENT ON COLUMN ledger_tag."name" IS '标签名称（同一层级下唯一，由服务端校验）';
COMMENT ON COLUMN ledger_tag."remark" IS '备注（节点悬停浮层展示）';
COMMENT ON COLUMN ledger_tag."created_at" IS '创建时间';
COMMENT ON COLUMN ledger_tag."updated_at" IS '更新时间';
COMMENT ON COLUMN ledger_tag."version" IS '乐观锁版本号（条件更新 / 删除时校验并 +1）';
COMMENT ON TABLE ledger_tag_image IS '台账标签图片关联';
COMMENT ON COLUMN ledger_tag_image."tag_id" IS '标签（与 `file_id` 组合主键）';
COMMENT ON COLUMN ledger_tag_image."file_id" IS '图片对象';
COMMENT ON COLUMN ledger_tag_image."sort_order" IS '展示顺序（按上传顺序，每个标签最多 9 张）';
COMMENT ON TABLE ledger IS '台账记录（名称 / 型号 / 子项号 / 数量 / 单位 / 用途 / 备注 / 标签）';
COMMENT ON COLUMN ledger."id" IS '主键';
COMMENT ON COLUMN ledger."name" IS '名称';
COMMENT ON COLUMN ledger."model_spec" IS '型号';
COMMENT ON COLUMN ledger."subitem_no" IS '子项号（技改项目下的子项编号，可留空；PATCH 传空串即清空）';
COMMENT ON COLUMN ledger."quantity" IS '数量（整数件数，按台 / 套 / 件统计）';
COMMENT ON COLUMN ledger."unit_name" IS '单位；列表与数量合并展示（如「12 台」），因此必填';
COMMENT ON COLUMN ledger."usage" IS '用途';
COMMENT ON COLUMN ledger."remark" IS '备注';
COMMENT ON COLUMN ledger."tag_ids" IS '标签 id，英文逗号分隔（如 `''3,12,15''`），空串 = 未挂标签；写入时由服务端校验 id 存在并去重、升序规范化，单条记录最多 20 个标签';
COMMENT ON COLUMN ledger."created_at" IS '创建时间';
COMMENT ON COLUMN ledger."updated_at" IS '更新时间';
COMMENT ON COLUMN ledger."version" IS '乐观锁版本号（条件更新 / 删除时校验并 +1）';
COMMENT ON TABLE ledger_image IS '台账记录图片关联';
COMMENT ON COLUMN ledger_image."ledger_id" IS '台账记录（与 `file_id` 组合主键）';
COMMENT ON COLUMN ledger_image."file_id" IS '图片对象';
COMMENT ON COLUMN ledger_image."sort_order" IS '展示顺序（按上传顺序，每条记录最多 9 张）';
COMMENT ON TABLE work_task IS '工作任务：一行一个任务（工作任务 / 事项或步骤 / 开始时间 / 完成时间 / 责任人 / 完成度 / 备注 / 标签）';
COMMENT ON COLUMN work_task."id" IS '主键';
COMMENT ON COLUMN work_task."name" IS '工作任务（允许重名：同一件活可在不同周重复登记）';
COMMENT ON COLUMN work_task."steps" IS '事项或步骤（PATCH 传空串即清空）';
COMMENT ON COLUMN work_task."start_date" IS '开始时间';
COMMENT ON COLUMN work_task."end_date" IS '完成时间；与开始时间都填时结束不得早于开始（400 `WORK_DATE_RANGE`）';
COMMENT ON COLUMN work_task."owner" IS '责任人（文本，可多人）';
COMMENT ON COLUMN work_task."progress" IS '完成度百分比（0~100，100 = 已完成），`CHECK (progress BETWEEN 0 AND 100)`';
COMMENT ON COLUMN work_task."remark" IS '备注';
COMMENT ON COLUMN work_task."tags" IS '标签，英文逗号分隔（如 `''安全,检修''`），空串 = 无标签；写入时去空、去重、按英文逗号规范化，最多 20 个';
COMMENT ON COLUMN work_task."created_at" IS '创建时间';
COMMENT ON COLUMN work_task."updated_at" IS '更新时间';
COMMENT ON COLUMN work_task."version" IS '乐观锁版本号（条件更新 / 删除时校验并 +1）';
COMMENT ON TABLE work_task_image IS '任务图片关联';
COMMENT ON COLUMN work_task_image."task_id" IS '任务（与 `file_id` 组合主键）';
COMMENT ON COLUMN work_task_image."file_id" IS '图片对象';
COMMENT ON COLUMN work_task_image."sort_order" IS '展示顺序（按上传顺序，每个任务最多 9 张）';

COMMENT ON TABLE repair_order IS '检修作业：日常检修记录台账（全局表，字段与车间模板逐列对应）';
COMMENT ON COLUMN repair_order."id" IS '主键';
COMMENT ON COLUMN repair_order."order_no" IS '任务单号：报修时间 yyyymmddHHMMSS，唯一';
COMMENT ON COLUMN repair_order."sub_item_no" IS '子项号';
COMMENT ON COLUMN repair_order."sub_item_name" IS '子项名称';
COMMENT ON COLUMN repair_order."equipment_no" IS '设备位号';
COMMENT ON COLUMN repair_order."equipment_name" IS '设备名称';
COMMENT ON COLUMN repair_order."organization_id" IS '报修车间（组织架构节点）';
COMMENT ON COLUMN repair_order."organization_name" IS '报修车间名称快照（组织改名后历史单据不变）';
COMMENT ON COLUMN repair_order."reporter_id" IS '报修人用户（删除用户时置空，姓名快照保留）';
COMMENT ON COLUMN repair_order."reporter_name" IS '报修人姓名快照（登录用户提交时自动带出）';
COMMENT ON COLUMN repair_order."reporter_phone" IS '报修人电话';
COMMENT ON COLUMN repair_order."report_department" IS '报送部门（自由文本，默认同报修车间）';
COMMENT ON COLUMN repair_order."reported_at" IS '报修日期 + 报修时间（默认当前，可回填）';
COMMENT ON COLUMN repair_order."fault_description" IS '故障描述（报修人填写）';
COMMENT ON COLUMN repair_order."risk_control" IS '风险源及控制措施';
COMMENT ON COLUMN repair_order."status" IS '任务单状态（DB 存枚举名：PENDING / PROCESSING / PENDING_ACCEPTANCE / CLOSED / CANCELLED）';
COMMENT ON COLUMN repair_order."maintenance_department" IS '检修部门（接单时默认接单人所属组织名称，可改）';
COMMENT ON COLUMN repair_order."maintenance_workshop" IS '检修车间';
COMMENT ON COLUMN repair_order."maintenance_leader_name" IS '检修负责人姓名快照（接单时自动写入）';
COMMENT ON COLUMN repair_order."maintenance_leader_phone" IS '检修负责人电话';
COMMENT ON COLUMN repair_order."accepted_at" IS '接修时间（接单动作写入）';
COMMENT ON COLUMN repair_order."maintenance_participants" IS '参与维修人员（文本，可多人）';
COMMENT ON COLUMN repair_order."workshop_support" IS '车间配合人员（文本）';
COMMENT ON COLUMN repair_order."fault_phenomenon" IS '故障现象（检修人员现场确认）';
COMMENT ON COLUMN repair_order."fault_cause" IS '故障原因';
COMMENT ON COLUMN repair_order."handling_method" IS '处理办法（完成检修时必填）';
COMMENT ON COLUMN repair_order."maintenance_result" IS '检修结果';
COMMENT ON COLUMN repair_order."fault_category" IS '故障分类（自由文本）';
COMMENT ON COLUMN repair_order."personnel_evacuated" IS '确认项：人员撤离';
COMMENT ON COLUMN repair_order."materials_checked" IS '确认项：材料清点';
COMMENT ON COLUMN repair_order."temporary_facilities_removed" IS '确认项：临时设施拆除';
COMMENT ON COLUMN repair_order."site_cleaned" IS '确认项：清理现场';
COMMENT ON COLUMN repair_order."trial_run" IS '确认项：试车';
COMMENT ON COLUMN repair_order."delivered" IS '确认项：交付使用';
COMMENT ON COLUMN repair_order."leader_signature" IS '检修负责人签字（文本）';
COMMENT ON COLUMN repair_order."finished_at" IS '检修完成时间（完成检修时必填，默认当前）';
COMMENT ON COLUMN repair_order."acceptance_result" IS '验收结果（报修人验收时必填）';
COMMENT ON COLUMN repair_order."service_quality" IS '服务质量';
COMMENT ON COLUMN repair_order."acceptor_signature" IS '验收人签字（文本，默认验收人姓名）';
COMMENT ON COLUMN repair_order."verified_at" IS '验收时间（默认当前）';
COMMENT ON COLUMN repair_order."cancel_reason" IS '撤销原因（撤销时必填）';
COMMENT ON COLUMN repair_order."cancelled_at" IS '撤销时间';
COMMENT ON COLUMN repair_order."created_at" IS '创建时间';
COMMENT ON COLUMN repair_order."updated_at" IS '更新时间';
COMMENT ON COLUMN repair_order."version" IS '乐观锁版本号（条件更新 / 删除时校验并 +1）';
COMMENT ON TABLE repair_report_image IS '检修报修图片关联';
COMMENT ON COLUMN repair_report_image."repair_id" IS '任务单（与 `file_id` 组合主键）';
COMMENT ON COLUMN repair_report_image."file_id" IS '图片对象';
COMMENT ON COLUMN repair_report_image."sort_order" IS '展示顺序（每个任务最多 9 张）';
COMMENT ON TABLE repair_completion_image IS '检修完工图片关联';
COMMENT ON COLUMN repair_completion_image."repair_id" IS '任务单（与 `file_id` 组合主键）';
COMMENT ON COLUMN repair_completion_image."file_id" IS '图片对象';
COMMENT ON COLUMN repair_completion_image."sort_order" IS '展示顺序（每个任务最多 9 张）';

COMMENT ON TABLE agent_profile IS '智能体配置（全局表；名称 / 说明 / 系统提示词由管理端维护，空提示词或停用时不可用）';
COMMENT ON COLUMN agent_profile."id" IS '主键';
COMMENT ON COLUMN agent_profile."name" IS '智能体名称（唯一）';
COMMENT ON COLUMN agent_profile."description" IS '说明';
COMMENT ON COLUMN agent_profile."system_prompt" IS '系统提示词（不能为空）';
COMMENT ON COLUMN agent_profile."tools_enabled" IS '是否启用业务工具（关闭时不向模型提供任何工具）';
COMMENT ON COLUMN agent_profile."enabled" IS '是否启用';
COMMENT ON COLUMN agent_profile."version" IS '乐观锁版本号';
COMMENT ON COLUMN agent_profile."created_at" IS '创建时间';
COMMENT ON COLUMN agent_profile."updated_at" IS '更新时间';
COMMENT ON TABLE agent_conversation IS '智能体会话（全局表，按用户归属）';
COMMENT ON COLUMN agent_conversation."id" IS '主键';
COMMENT ON COLUMN agent_conversation."user_id" IS '所属用户';
COMMENT ON COLUMN agent_conversation."agent_id" IS '历史兼容占位值（旧版内置智能体标识）';
COMMENT ON COLUMN agent_conversation."agent_profile_id" IS '会话使用的智能体配置（历史会话为空时回退默认智能体）';
COMMENT ON COLUMN agent_conversation."title" IS '会话标题（首条用户消息自动生成）';
COMMENT ON COLUMN agent_conversation."created_at" IS '创建时间';
COMMENT ON COLUMN agent_conversation."updated_at" IS '最后消息时间';
COMMENT ON TABLE agent_message IS '智能体消息（用户与助手各一行，按 turn_id 成对；工具调用轨迹存 tool_trace）';
COMMENT ON COLUMN agent_message."id" IS '主键';
COMMENT ON COLUMN agent_message."conversation_id" IS '所属会话';
COMMENT ON COLUMN agent_message."turn_id" IS '一轮对话的幂等键（客户端 Idempotency-Key 请求头）';
COMMENT ON COLUMN agent_message."seq" IS '会话内顺序号（从 1 递增）';
COMMENT ON COLUMN agent_message."role" IS '角色：user / assistant';
COMMENT ON COLUMN agent_message."content" IS '消息正文（助手为最终回答，流式增量不落库）';
COMMENT ON COLUMN agent_message."status" IS '助手消息状态：COMPLETE / FAILED / INTERRUPTED；用户消息固定 COMPLETE';
COMMENT ON COLUMN agent_message."error_message" IS '失败原因（仅 FAILED 消息）';
COMMENT ON COLUMN agent_message."tool_trace" IS '工具调用轨迹 JSON 数组（name / title / status / duration_ms / error）';
COMMENT ON COLUMN agent_message."created_at" IS '创建时间';

COMMENT ON TABLE agent_bot_binding IS '智能体 Bot 绑定（全局表；每个用户每个渠道一条，bot_token 只存 Fernet 密文）';
COMMENT ON COLUMN agent_bot_binding."id" IS '主键';
COMMENT ON COLUMN agent_bot_binding."user_id" IS '所属用户';
COMMENT ON COLUMN agent_bot_binding."provider" IS '渠道标识，当前为 wechat_clawbot';
COMMENT ON COLUMN agent_bot_binding."status" IS '绑定状态：ACTIVE / EXPIRED';
COMMENT ON COLUMN agent_bot_binding."bot_id" IS '渠道侧 Bot 标识（微信 ilink_bot_id）';
COMMENT ON COLUMN agent_bot_binding."external_user_id" IS '渠道侧绑定者标识（微信 ilink_user_id），只接受该发送者的消息';
COMMENT ON COLUMN agent_bot_binding."base_url" IS '渠道 API 根地址（登录返回，可覆盖默认值）';
COMMENT ON COLUMN agent_bot_binding."token_enc" IS '渠道访问令牌 Fernet 密文（接口不回显）';
COMMENT ON COLUMN agent_bot_binding."cursor" IS '消息长轮询游标（get_updates_buf，落库以便重启续传）';
COMMENT ON COLUMN agent_bot_binding."last_error" IS '最近一次失败原因（token 失效等）';
COMMENT ON COLUMN agent_bot_binding."last_active_at" IS '最近一次处理微信消息的时间';
COMMENT ON COLUMN agent_bot_binding."created_at" IS '创建时间';
COMMENT ON COLUMN agent_bot_binding."updated_at" IS '更新时间';
COMMENT ON COLUMN agent_bot_binding."version" IS '乐观锁版本号';
COMMENT ON TABLE agent_bot_chat IS '智能体 Bot 会话映射（全局表；绑定 + 渠道会话 → 智能体会话）';
COMMENT ON COLUMN agent_bot_chat."id" IS '主键';
COMMENT ON COLUMN agent_bot_chat."binding_id" IS '所属绑定（删除绑定时级联删除）';
COMMENT ON COLUMN agent_bot_chat."chat_key" IS '渠道会话标识（微信发送者 user id）';
COMMENT ON COLUMN agent_bot_chat."conversation_id" IS '对应的智能体会话（删除会话时级联删除）';
COMMENT ON COLUMN agent_bot_chat."created_at" IS '创建时间';
COMMENT ON COLUMN agent_bot_chat."updated_at" IS '更新时间';
