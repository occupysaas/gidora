-- The numbers that issues had in other projects, so that old keys still lead to
-- them. No project gives a number out twice, so only the same issue can have one
-- again. An old key stops working when its project is deleted.
CREATE TABLE former_issue_keys (
    project_id bigint NOT NULL REFERENCES projects ON DELETE CASCADE,
    number     integer NOT NULL,
    issue_id   bigint NOT NULL REFERENCES issues ON DELETE CASCADE,
    PRIMARY KEY (project_id, number)
);
CREATE INDEX former_issue_keys_issue_id ON former_issue_keys (issue_id);

-- The issue that has this key, or had it. It doesn't check who may see it.
CREATE FUNCTION issue_with_key(project_key text, wanted bigint) RETURNS bigint
LANGUAGE sql STABLE AS $$
    SELECT coalesce(
        (SELECT id FROM issues WHERE project_id = project_with_key(project_key) AND number = wanted),
        (SELECT issue_id FROM former_issue_keys WHERE project_id = project_with_key(project_key) AND number = wanted))
$$;

-- Moving takes an issue away from a project, as deleting does. So whoever could
-- delete issues can move them.
INSERT INTO permission_grants (scheme_id, permission, holder, role_id, group_id, account_id, field_id)
SELECT scheme_id, 'MOVE_ISSUES', holder, role_id, group_id, account_id, field_id
FROM permission_grants WHERE permission = 'DELETE_ISSUES';

-- The parent that an issue had when a job to move issues began. The job can move
-- both, one after the other, and then they belong together again.
ALTER TABLE bulk_items ADD COLUMN parent_id bigint;

-- Choices of an issue that its new project doesn't have. It gets them back when it
-- returns to the project that it had them in.
CREATE TABLE set_aside_choices (
    project_id bigint NOT NULL REFERENCES projects ON DELETE CASCADE,
    issue_id bigint NOT NULL REFERENCES issues ON DELETE CASCADE,
    field_id bigint NOT NULL REFERENCES custom_fields ON DELETE CASCADE,
    position integer NOT NULL,
    option_id bigint NOT NULL REFERENCES custom_options ON DELETE CASCADE,
    PRIMARY KEY (issue_id, project_id, field_id, position)
);
CREATE INDEX set_aside_choices_project_id ON set_aside_choices (project_id);
CREATE INDEX set_aside_choices_field_id ON set_aside_choices (field_id);
CREATE INDEX set_aside_choices_option_id ON set_aside_choices (option_id);
