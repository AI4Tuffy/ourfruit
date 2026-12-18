# Paper settings

<!-- doc-summary: Repository name and sections, who may start discussions and revision proposals, public access, collaborators and teams, branch protection, archiving, transfer and deletion -->

With admin access to a paper, click Settings in the paper's navigation. Each section saves separately.

## Basic settings

Change the repository's name, description, website and avatar. The paper's title and authors are edited in the manuscript, not here.

Renaming changes the paper's address. Open the paper at the new address, and update external links and the remote address of local repositories.

## Sections and publishing

- **Text and files**: whether the text and file sections are on, and whether accepting a revision proposal [publishes automatically](publishing.md#automatic-publishing).
- **Discussions**: whether discussions are on, and who may post: everyone who can read, members and collaborators, or members and collaborators with write access.
- **Revision proposals**: whether revision proposals are on, and who may start them.

Sections turned off for the whole site cannot be turned on for one paper. After changing these, check that the buttons appear as expected for each kind of user.

## Public access

A private paper can open its text, discussions and revision proposals separately for visitors or for all signed-in users to read. This only grants reading, write access comes from collaborators or teams. It is unavailable when the site forces papers to be private.

## Collaborators and teams

Search for personal accounts and add them as collaborators with read, write or admin access, or change and remove them.

An organization's papers can also be linked to teams, and what team members can do is set on the team, see [Organizations and teams](organizations.md#teams). After removing someone, check whether they are still in a team with access.

## Branches and protection rules

The default branch is where the working draft comes from. Changing it affects the working draft, where editing starts by default and automatic publishing. Published versions keep pointing at their original commits.

Protection rules can restrict pushing, force pushing and deletion, require signatures, a number of approvals and status checks, and decide who can merge. The review and acceptance requirements of a revision proposal show which rules are still unmet.

## Danger zone

Only people with the matching permission see these. The confirmation asks for the repository's full name.

- **Changing visibility**: afterwards, check again whether visitors can open the text, materials and discussions. A paper made public also needs a published version before it appears on Explore.
- **Transferring ownership**: enter the new owner. Some transfers need the other side to accept, and you can cancel a pending transfer.
- **Archiving**: keeps everything readable and clonable, but pauses editing, discussions, reviews, reports and publishing. You can unarchive at any time.
- **Deleting**: permanently deletes the whole paper and its repository. To correct or retract a single version, use the revision history instead.
