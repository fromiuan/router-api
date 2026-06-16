CREATE TABLE IF NOT EXISTS service_routes (
  id BIGSERIAL PRIMARY KEY,
  service_key VARCHAR(128) NOT NULL,
  service_name VARCHAR(128) NOT NULL,
  service_addr TEXT NOT NULL,
  branch VARCHAR(128) DEFAULT '',
  commit_id VARCHAR(64) DEFAULT '',
  route TEXT NOT NULL,
  route_type VARCHAR(16) NOT NULL,
  route_method VARCHAR(16) NOT NULL,
  route_module VARCHAR(128) DEFAULT '',
  route_request JSONB DEFAULT '{}'::jsonb,
  route_response JSONB DEFAULT '{}'::jsonb,
  title VARCHAR(256) DEFAULT '',
  description TEXT DEFAULT '',
  importance_level INT NOT NULL DEFAULT 0,
  source_type VARCHAR(16) NOT NULL DEFAULT 'AUTO',
  source_file TEXT NOT NULL,
  source_line INT DEFAULT 0,
  parser_name VARCHAR(64) NOT NULL,
  parser_version VARCHAR(32) NOT NULL,
  is_deleted BOOLEAN DEFAULT FALSE,
  extra JSONB DEFAULT '{}'::jsonb,
  created_at TIMESTAMP NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

ALTER TABLE service_routes
ADD COLUMN IF NOT EXISTS importance_level INT NOT NULL DEFAULT 0;

ALTER TABLE service_routes
ADD COLUMN IF NOT EXISTS source_type VARCHAR(16) NOT NULL DEFAULT 'AUTO';

ALTER TABLE service_routes
DROP CONSTRAINT IF EXISTS chk_service_routes_importance_level;

ALTER TABLE service_routes
ADD CONSTRAINT chk_service_routes_importance_level
CHECK (importance_level >= 0 AND importance_level <= 5);

ALTER TABLE service_routes
DROP CONSTRAINT IF EXISTS chk_service_routes_source_type;

ALTER TABLE service_routes
ADD CONSTRAINT chk_service_routes_source_type
CHECK (source_type IN ('AUTO', 'MANUAL'));

CREATE UNIQUE INDEX IF NOT EXISTS uk_service_route
ON service_routes(service_name, route, route_method, route_type);

CREATE TABLE IF NOT EXISTS service_projects (
  id BIGSERIAL PRIMARY KEY,
  project_name VARCHAR(128) NOT NULL,
  project_path TEXT NOT NULL,
  created_at TIMESTAMP NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_service_projects_project_name
ON service_projects(project_name);

INSERT INTO service_projects(project_name, project_path, created_at, updated_at)
SELECT service_name, COALESCE(NULLIF(MAX(service_addr), ''), ''), NOW(), NOW()
FROM service_routes
WHERE service_name <> ''
GROUP BY service_name
ON CONFLICT (project_name) DO NOTHING;

CREATE TABLE IF NOT EXISTS scan_tasks (
  id BIGSERIAL PRIMARY KEY,
  project_name VARCHAR(128) NOT NULL,
  repo_url TEXT NOT NULL,
  branch VARCHAR(128) NOT NULL,
  commit_id VARCHAR(64) NOT NULL,
  status VARCHAR(32) NOT NULL,
  trigger_type VARCHAR(32) NOT NULL,
  error_msg TEXT DEFAULT '',
  started_at TIMESTAMP NULL,
  finished_at TIMESTAMP NULL,
  created_at TIMESTAMP NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);
