-- Do not erase committed import audit facts during a schema rollback.
DO $$ BEGIN
    LOCK TABLE ticket_config_promotion_receipts IN ACCESS EXCLUSIVE MODE;
    IF EXISTS (SELECT 1 FROM ticket_config_promotion_receipts) THEN
        RAISE EXCEPTION 'ticket configuration import receipts must be retained';
    END IF;
END $$;
DELETE FROM casbin_rule WHERE ptype='p' AND v1 IN (
    '/api/v1/ticket-types/config-promotion/export','/api/v1/ticket-types/config-promotion/review',
    '/api/v1/ticket-types/config-promotion/plan','/api/v1/ticket-types/config-promotion/apply'
);
DELETE FROM menu_apis WHERE api_path IN (
    '/api/v1/ticket-types/config-promotion/export','/api/v1/ticket-types/config-promotion/review',
    '/api/v1/ticket-types/config-promotion/plan','/api/v1/ticket-types/config-promotion/apply'
);
DELETE FROM role_menus WHERE menu_id IN (SELECT id FROM menus WHERE code='ticket_config_import_btn');
DELETE FROM menus WHERE code='ticket_config_import_btn';
DROP TABLE ticket_config_promotion_receipts;
DROP TABLE ticket_config_promotion_target;
