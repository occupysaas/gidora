-- What a program shows on an issue: at most one card for each program.
CREATE TABLE program_cards (
    issue_id bigint NOT NULL REFERENCES issues ON DELETE CASCADE,
    client text NOT NULL REFERENCES oauth_apps ON DELETE CASCADE,
    title text NOT NULL,
    state text NOT NULL,
    lines jsonb NOT NULL,
    url text NOT NULL,
    updated timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (issue_id, client)
);
CREATE INDEX program_cards_client ON program_cards (client);

CREATE TRIGGER tell_added AFTER INSERT ON program_cards REFERENCING NEW TABLE AS changed
    FOR EACH STATEMENT EXECUTE FUNCTION tell_about_issues('issue_id');
CREATE TRIGGER tell_changed AFTER UPDATE ON program_cards REFERENCING NEW TABLE AS changed
    FOR EACH STATEMENT EXECUTE FUNCTION tell_about_issues('issue_id');
CREATE TRIGGER tell_deleted AFTER DELETE ON program_cards REFERENCING OLD TABLE AS changed
    FOR EACH STATEMENT WHEN (pg_trigger_depth() = 0) EXECUTE FUNCTION tell_about_issues('issue_id');
