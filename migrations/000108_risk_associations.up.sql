-- 107 is reserved for an independent candidate. If 108 is already applied,
-- that candidate must be renumbered above the deployed version before rollout.
CREATE TABLE risk_associations (
    low_id BIGINT NOT NULL REFERENCES risk_items(id),
    high_id BIGINT NOT NULL REFERENCES risk_items(id),
    created_by BIGINT NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (low_id, high_id),
    CHECK (low_id < high_id)
);
CREATE INDEX idx_risk_associations_high ON risk_associations(high_id, low_id);

ALTER TABLE risk_operations
    ADD COLUMN association_peer_id BIGINT,
    ADD FOREIGN KEY (result_risk_id, association_peer_id) REFERENCES risk_associations(low_id, high_id),
    ADD CHECK ((association_peer_id IS NOT NULL) = (command = 'associate' AND result_status <> 'pending')),
    ADD CHECK (association_peer_id IS NULL OR result_risk_id IS NOT NULL);

INSERT INTO menu_apis (menu_id, api_path, api_method)
SELECT m.id, a.path, a.method FROM menus m
JOIN (VALUES ('risk_list','/api/v1/risk-items/:id/associations','GET'),
             ('risk_assess_btn','/api/v1/risk-items/associate','POST')) a(code,path,method)
  ON m.code=a.code;

INSERT INTO casbin_rule (ptype,v0,v1,v2)
SELECT DISTINCT 'p','role::' || r.code,a.api_path,a.api_method
FROM roles r JOIN role_menus rm ON rm.role_id=r.id
JOIN menus m ON m.id=rm.menu_id AND m.deleted_at IS NULL
JOIN menu_apis a ON a.menu_id=m.id
WHERE r.deleted_at IS NULL AND (a.api_path,a.api_method) IN (
    ('/api/v1/risk-items/:id/associations','GET'),('/api/v1/risk-items/associate','POST'))
ON CONFLICT DO NOTHING;
