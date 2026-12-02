LOCK TABLE risk_operations, risk_associations IN ACCESS EXCLUSIVE MODE;
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM risk_associations) OR EXISTS (SELECT 1 FROM risk_operations WHERE command='associate') THEN
        RAISE EXCEPTION 'cannot remove persisted risk association history';
    END IF;
END
$$;

DELETE FROM casbin_rule WHERE ptype='p' AND (v1,v2) IN (
    ('/api/v1/risk-items/:id/associations','GET'),('/api/v1/risk-items/associate','POST'));
DELETE FROM menu_apis WHERE (api_path,api_method) IN (
    ('/api/v1/risk-items/:id/associations','GET'),('/api/v1/risk-items/associate','POST'));
ALTER TABLE risk_operations DROP COLUMN association_peer_id;
DROP TABLE risk_associations;
