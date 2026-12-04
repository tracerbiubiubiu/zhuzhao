CREATE TABLE ticket_config_promotion_target (
    singleton BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (singleton),
    target_id UUID NOT NULL DEFAULT gen_random_uuid()
);
INSERT INTO ticket_config_promotion_target DEFAULT VALUES;

-- The successful import receipt is also the transactional audit fact.
CREATE TABLE ticket_config_promotion_receipts (
    actor_id BIGINT NOT NULL CHECK (actor_id > 0),
    operation_id VARCHAR(128) NOT NULL,
    request_hash TEXT NOT NULL CHECK (request_hash ~ '^[a-f0-9]{64}$'),
    receipt JSONB NOT NULL,
    committed_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (actor_id, operation_id)
);
CREATE TRIGGER ticket_config_promotion_receipt_immutable
    BEFORE UPDATE OR DELETE OR TRUNCATE ON ticket_config_promotion_receipts
    FOR EACH STATEMENT EXECUTE FUNCTION iam_audit_fact_immutable();

INSERT INTO menus(id,parent_id,menu_type,code,name,path,component,permission,sort_order,icon,visible,is_system)
SELECT 90107,id,3,'ticket_config_import_btn','导入工单配置','','','ticket:type:import',3,'',TRUE,TRUE
FROM menus WHERE code='ticket_type_manage' AND deleted_at IS NULL;

-- Existing explicit configuration readers receive only read operations.
-- The plan uses a body to keep the bundle out of URLs and performs zero writes.
INSERT INTO menu_apis(menu_id,api_path,api_method)
SELECT m.id, v.path, v.method FROM menus m
CROSS JOIN (VALUES
    ('/api/v1/ticket-types/config-promotion/export','GET'),
    ('/api/v1/ticket-types/config-promotion/review','GET'),
    ('/api/v1/ticket-types/config-promotion/plan','POST')
) v(path,method)
WHERE m.code IN ('ticket_type_manage','ticket_type_write_btn','ticket_definition_publish_btn') AND m.deleted_at IS NULL;

INSERT INTO menu_apis(menu_id,api_path,api_method)
SELECT id,'/api/v1/ticket-types/config-promotion/apply','POST'
FROM menus WHERE code='ticket_config_import_btn' AND deleted_at IS NULL;

INSERT INTO casbin_rule(ptype,v0,v1,v2)
SELECT DISTINCT 'p','role::'||r.code,a.api_path,a.api_method
FROM roles r JOIN role_menus rm ON rm.role_id=r.id
JOIN menu_apis a ON a.menu_id=rm.menu_id
WHERE r.deleted_at IS NULL AND a.api_path IN (
    '/api/v1/ticket-types/config-promotion/export','/api/v1/ticket-types/config-promotion/review',
    '/api/v1/ticket-types/config-promotion/plan'
)
ON CONFLICT DO NOTHING;
