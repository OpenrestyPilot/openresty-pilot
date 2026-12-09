-- 系统语义落地（第一步）：新增 API 名单表，并把存量 HTTP 监听文档补齐为系统语义。
--
-- 存量监听的模式固定为 protect，保持今天的拦截行为不变；挂载前缀统一为根路径，
-- 因此现有路由路径的含义与渲染结果都不变。新建系统的默认模式由接口层决定。
--
-- 名单表独立于监听文档，原因是名单需要真正的唯一键与按方法与路径的检索能力；
-- 监听文档内的路由通过 inventoryId 引用名单条目，引用关系在保存与发布前校验。

CREATE TABLE orp_system_api (
  id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
  center_id BIGINT NOT NULL,
  system_id BIGINT NOT NULL,
  http_method VARCHAR(16) NOT NULL DEFAULT 'ANY',
  path VARCHAR(512) NOT NULL,
  match_type VARCHAR(8) NOT NULL DEFAULT 'PREFIX',
  summary VARCHAR(255) NOT NULL,
  biz_group VARCHAR(64) NULL,
  enabled BOOLEAN NOT NULL DEFAULT TRUE,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  CONSTRAINT ck_orp_system_api_method CHECK (http_method IN ('ANY', 'GET', 'HEAD', 'POST', 'PUT', 'PATCH', 'DELETE', 'OPTIONS')),
  CONSTRAINT ck_orp_system_api_match CHECK (match_type IN ('EXACT', 'PREFIX')),
  CONSTRAINT uk_orp_system_api_entry UNIQUE (system_id, http_method, path, match_type),
  KEY idx_orp_system_api_center (center_id, system_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

UPDATE orp_resource
SET document = JSON_SET(
    document,
    '$.mountPrefix', COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(document, '$.mountPrefix')), 'null'), '/'),
    '$.mode', 'protect',
    '$.name', COALESCE(
        NULLIF(JSON_UNQUOTE(JSON_EXTRACT(document, '$.name')), 'null'),
        NULLIF(JSON_UNQUOTE(JSON_EXTRACT(document, '$.name')), ''),
        NULLIF(JSON_UNQUOTE(JSON_EXTRACT(document, '$.domain')), ''),
        CONCAT('port-', COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(document, '$.port')), 'null'), '0'))
    )
)
WHERE kind = 'http-listeners';

UPDATE orp_resource
SET document = JSON_SET(document, '$.strictInventory', CAST('false' AS JSON))
WHERE kind = 'http-listeners' AND JSON_EXTRACT(document, '$.strictInventory') IS NULL;

UPDATE orp_resource
SET document = JSON_SET(document, '$.tlsEnabled', CAST('true' AS JSON))
WHERE kind = 'http-listeners'
  AND JSON_EXTRACT(document, '$.tlsEnabled') IS NULL
  AND COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(document, '$.tlsCertId')), 'null'), '') <> '';

UPDATE orp_resource
SET document = JSON_SET(document, '$.tlsEnabled', CAST('false' AS JSON))
WHERE kind = 'http-listeners' AND JSON_EXTRACT(document, '$.tlsEnabled') IS NULL;