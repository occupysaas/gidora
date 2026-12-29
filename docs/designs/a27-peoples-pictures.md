# A27: People's pictures in the app, and unused uploads

[Issue 348](https://github.com/occupysaas/gidora/issues/348) · Builds on [A16](a16-project-details.md)

## Why

People can choose a drawing for themselves, but only other programs show it. And whoever tries three
pictures for a project leaves two behind that nobody can see or delete without the API.

## People

**Beside a name stands the first letter of it, until someone chooses a drawing.** Projects do the same.
The drawing that everyone starts with would put the same tick beside every name, which
says nothing. So the first choice in the account is the letter, as for a project.

**A picture is decoration.** The name always stands beside it, so screen readers skip it. It
appears where people look for who did something: cards on the board, the issue with its comments, history,
work log, watchers and votes, the members of projects and groups, People and the account. It stays
out of sentences and of lists to choose from.

**The app asks for the people it shows, many at once.** `GET /rest/gidora/1/avatars?accountId=…` takes up to
100 people and answers the number of the drawing of those who chose one. Names appear at once and don't
wait for it. An answer is kept for five minutes, and someone's own new choice shows immediately.

| Other ways | Why not |
|---|---|
| Load the picture's address for each person | A request for each face on a board, and the address doesn't say whether it is the first drawing |
| Put the number into every answer about a person | It would add a field to the published format in dozens of operations |
| Get everyone's drawing at the start | It grows with the server and not with the page |

**Nobody learns who exists.** People whom the viewer may not see are left out of the answer, like those who
haven't chosen. If the request fails, the letters stay.

## Uploaded pictures

**The dialogs list all pictures uploaded to a project, issue type or priority,** after the first drawing,
with a button to delete the chosen one. It asks first, because deleting happens at once and not with
**Save**. The picture that is shown now can be deleted too: the owner shows the first drawing again, as
with the API.

**20 pictures for each owner.** That is more than anyone compares, and at most 1.3 MB even for noisy
photos. The next upload gets 400 and the dialog says to delete one first. Deleting the oldest by itself
could take one that someone is about to choose. Owners that have more already keep all of them.

## Tests

- Server: who is answered, hidden people, too many people; the limit, also for two uploads at the same time.
- Browser: a letter, then a chosen drawing beside comments; deleting an upload by keyboard; the limit.
