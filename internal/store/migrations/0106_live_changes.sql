-- Tells the server what changed on boards and issues, for the pages that show them.
-- Each message is a JSON array: the project, the issue, or 0 for the project as a whole,
-- and who can see it: its level, or 0, and only with a level its reporter and assignee.
-- Those are from before and after the change. A deleted issue can't be asked any more, and
-- whoever just lost an issue has to hear that too.
CREATE FUNCTION tell_change(project bigint, issue bigint, level bigint, reporter text, assignee text) RETURNS void LANGUAGE sql AS $$
    SELECT pg_notify('gidora_changes', json_build_array(project, issue, coalesce(level, 0),
        CASE WHEN level IS NULL THEN '' ELSE coalesce(reporter, '') END,
        CASE WHEN level IS NULL THEN '' ELSE coalesce(assignee, '') END)::text)
$$;

-- With many issues at once, only their projects are named.
CREATE FUNCTION tell_issues() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'UPDATE' THEN
        PERFORM tell_change(c.project_id, c.issue, c.level_id, c.reporter, c.assignee) FROM (
            SELECT project_id, CASE WHEN (SELECT count(*) FROM after) > 20 THEN 0 ELSE id END AS issue, level_id,
                CASE WHEN level_id IS NOT NULL THEN reporter_account_id END AS reporter, CASE WHEN level_id IS NOT NULL THEN assignee_account_id END AS assignee
            FROM (SELECT project_id, id, level_id, reporter_account_id, assignee_account_id FROM before
                UNION SELECT project_id, id, level_id, reporter_account_id, assignee_account_id FROM after) b
            GROUP BY 1, 2, 3, 4, 5) c;
    ELSE
        PERFORM tell_change(c.project_id, c.issue, c.level_id, c.reporter, c.assignee) FROM (
            SELECT project_id, CASE WHEN (SELECT count(*) FROM changed) > 20 THEN 0 ELSE id END AS issue, level_id,
                CASE WHEN level_id IS NOT NULL THEN reporter_account_id END AS reporter, CASE WHEN level_id IS NOT NULL THEN assignee_account_id END AS assignee
            FROM changed GROUP BY 1, 2, 3, 4, 5) c;
    END IF;
    RETURN NULL;
END $$;
CREATE TRIGGER tell_added AFTER INSERT ON issues REFERENCING NEW TABLE AS changed
    FOR EACH STATEMENT EXECUTE FUNCTION tell_issues();
CREATE TRIGGER tell_changed AFTER UPDATE ON issues REFERENCING OLD TABLE AS before NEW TABLE AS after
    FOR EACH STATEMENT EXECUTE FUNCTION tell_issues();
CREATE TRIGGER tell_deleted AFTER DELETE ON issues REFERENCING OLD TABLE AS changed
    FOR EACH STATEMENT EXECUTE FUNCTION tell_issues();

-- For what belongs to issues but doesn't change their own row. The arguments are the
-- columns with an issue. What goes along with a deleted issue needs no message.
CREATE FUNCTION tell_about_issues() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM tell_change(c.project_id, c.issue, c.level_id, c.reporter, c.assignee) FROM (
        WITH ids AS (SELECT DISTINCT (to_jsonb(r) ->> col)::bigint AS id FROM changed r, unnest(TG_ARGV) col)
        SELECT i.project_id, CASE WHEN (SELECT count(*) FROM ids) > 20 THEN 0 ELSE i.id END AS issue, i.level_id,
            CASE WHEN i.level_id IS NOT NULL THEN i.reporter_account_id END AS reporter, CASE WHEN i.level_id IS NOT NULL THEN i.assignee_account_id END AS assignee
        FROM issues i JOIN ids USING (id) GROUP BY 1, 2, 3, 4, 5) c;
    RETURN NULL;
END $$;
DO $$
DECLARE
    what text[];
BEGIN
    FOREACH what SLICE 1 IN ARRAY ARRAY[['comments', '''issue_id'''], ['worklogs', '''issue_id'''], ['attachments', '''issue_id'''],
        ['web_links', '''issue_id'''], ['issue_votes', '''issue_id'''], ['issue_watchers', '''issue_id'''], ['development_links', '''issue_id'''],
        ['issue_links', '''source_id'', ''destination_id''']]
    LOOP
        EXECUTE format('CREATE TRIGGER tell_added AFTER INSERT ON %I REFERENCING NEW TABLE AS changed FOR EACH STATEMENT EXECUTE FUNCTION tell_about_issues(%s)', what[1], what[2]);
        EXECUTE format('CREATE TRIGGER tell_changed AFTER UPDATE ON %I REFERENCING NEW TABLE AS changed FOR EACH STATEMENT EXECUTE FUNCTION tell_about_issues(%s)', what[1], what[2]);
        EXECUTE format('CREATE TRIGGER tell_deleted AFTER DELETE ON %I REFERENCING OLD TABLE AS changed FOR EACH STATEMENT WHEN (pg_trigger_depth() = 0) EXECUTE FUNCTION tell_about_issues(%s)', what[1], what[2]);
    END LOOP;
END $$;

-- What boards and backlogs look like. The argument is the column with the project.
CREATE FUNCTION tell_about_project() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM tell_change((to_jsonb(CASE WHEN TG_OP = 'DELETE' THEN OLD ELSE NEW END) ->> TG_ARGV[0])::bigint, 0, NULL, NULL, NULL);
    RETURN NULL;
END $$;
CREATE TRIGGER tell_change AFTER INSERT OR UPDATE OR DELETE ON sprints
    FOR EACH ROW EXECUTE FUNCTION tell_about_project('project_id');
CREATE TRIGGER tell_change AFTER INSERT OR UPDATE OR DELETE ON boards
    FOR EACH ROW EXECUTE FUNCTION tell_about_project('project_id');
CREATE TRIGGER tell_change AFTER UPDATE ON projects FOR EACH ROW
    WHEN ((OLD.estimate_field_id, OLD.backlog_without_finished, OLD.archived_at) IS DISTINCT FROM (NEW.estimate_field_id, NEW.backlog_without_finished, NEW.archived_at))
    EXECUTE FUNCTION tell_about_project('id');
CREATE FUNCTION tell_about_board() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM tell_change(b.project_id, 0, NULL, NULL, NULL) FROM boards b
        WHERE b.id = CASE WHEN TG_OP = 'DELETE' THEN OLD.board_id ELSE NEW.board_id END;
    RETURN NULL;
END $$;
CREATE TRIGGER tell_change AFTER INSERT OR UPDATE OR DELETE ON board_quick_filters
    FOR EACH ROW EXECUTE FUNCTION tell_about_board();
