package notifications

import (
	"fmt"

	"github.com/occupysaas/gidora/internal/access"
)

// MostTold is how many people one mention of a group tells at most. A group
// with more members who can see the text tells nobody. The web app doesn't
// repeat the number: it asks which groups are too large, see
// findGroupsToMention in internal/users. Only the mock server that it is
// developed with does, in web/mock/notifications.ts.
const MostTold = 50

// Mentionable is SQL for the groups g that a text in a project can mention, with
// the role pg that each has there. The group that everyone is in is left out:
// mentioning it would be mentioning everyone.
const Mentionable = `project_groups pg JOIN groups g ON g.id = pg.group_id AND g.built_in IS DISTINCT FROM 'everyone'`

// TooLarge is SQL for whether a mention of the group g would tell more people
// than MostTold, not counting programs, which are never told. seeing is the condition on a member m to count: that they can
// see the text. It stops counting after one too many, and takes only SQL from
// the caller.
func TooLarge(seeing string) string {
	return fmt.Sprintf(`((SELECT count(*) FROM (SELECT 1 FROM group_people m WHERE m.group_id = g.id AND NOT (SELECT program FROM users WHERE account_id = m.account_id) AND %s LIMIT %d) few) > %d)`,
		seeing, MostTold+1, MostTold)
}

// throughGroups is SQL for the people that mentions of groups tell: everyone who
// is in a mentioned group now. ids is the parameter with what the text mentions,
// people and groups alike, and comment the parameter with the comment's ID, or
// empty for a text of the issue i itself. A group that has no role in the
// project, or that is too large, tells nobody. Send still leaves out the members
// who can't see the text.
func throughGroups(rank int, ids, comment string) string {
	seeing := access.VisibleIssue("i", "m.account_id")
	about := ""
	if comment != "" {
		about = "comment"
		seeing += ` AND EXISTS (SELECT 1 FROM comments c WHERE c.id = ` + comment + ` AND ` + access.VisibleComment("c", "i", "m.account_id") + `)`
	}
	return fmt.Sprintf(`SELECT %d, 'mention', told.account_id, '%s', ''
			FROM %s JOIN group_people told ON told.group_id = g.id
			WHERE pg.project_id = i.project_id AND g.id::text = ANY(%s::text[]) AND NOT %s`,
		rank, about, Mentionable, ids, TooLarge(seeing))
}
