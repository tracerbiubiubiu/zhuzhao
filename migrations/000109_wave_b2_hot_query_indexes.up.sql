CREATE INDEX IF NOT EXISTS idx_business_intent_outbox_poll
    ON business_intent_outbox (next_attempt_at, operation_id, lease_until);

CREATE INDEX IF NOT EXISTS idx_command_receipts_pending
    ON command_receipts (operation_id)
    WHERE status = 'pending';

CREATE INDEX IF NOT EXISTS idx_notifications_created_id
    ON notifications (created_at, id);

CREATE INDEX IF NOT EXISTS idx_notifications_recipient_id_desc
    ON notifications (recipient_id, id DESC);

CREATE INDEX IF NOT EXISTS idx_file_objects_confirmed_gc
    ON file_objects (bucket, purpose, confirmed_at, id)
    WHERE status = 'confirmed';

CREATE INDEX IF NOT EXISTS idx_ticket_attachments_file_object
    ON ticket_attachments (file_object_id, ticket_id);

CREATE INDEX IF NOT EXISTS idx_riskreminder_assignments_pending_due
    ON riskreminder_assignments (accept_due_at, id)
    WHERE accepted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_riskreminder_intents_assignment
    ON riskreminder_intents (assignment_id);

CREATE INDEX IF NOT EXISTS idx_risk_observations_applied_risk_latest
    ON risk_observations (risk_id, observed_at DESC, ingest_id DESC)
    WHERE risk_id IS NOT NULL AND processing_status = 'applied';
