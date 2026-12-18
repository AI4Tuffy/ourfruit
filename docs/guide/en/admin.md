# Site administration

<!-- doc-summary: First-time installation and opening Site Administration, managing accounts, organizations, paper repositories and sign-in methods, maintenance tasks and monitoring -->

Site administrators look after the whole instance: accounts, organizations, sign-in methods and how it runs. Paper admins and organization owners do not get site permissions from their roles.

## First-time installation

The [Linux server package](linux.md) creates an administrator and disables registration. Change the temporary password at first sign-in and follow the prompts to enroll a second factor.

Before installation, the home page shows the initial configuration. Check the database and data folder, site name, run user, site address, and the HTTP and SSH services, and choose the policies for registration, access for signed-in users, email and creating organizations. You can create the administrator account here.

For an existing instance, read the [migration notes](deployment.md#migrating-an-existing-instance) first. After installation, site administrators can open Site Administration from the avatar menu.

## Accounts

- Filter accounts by name, role, activation, two-factor authentication and authentication source.
- Create user or bot accounts. Bots cannot sign in on the web, administrators manage their access tokens on the account page.
- Edit account details, the repository limit, activation and sign-in status, administrator and organization creation rights, or reset two-factor authentication. Leaving the password empty keeps it.
- When an account page offers to impersonate, you can temporarily view the site as that user, and signing out returns you to Site Administration.

When someone cannot sign in, first tell apart not activated, barred from signing in and external authentication. Before deleting an account, deal with its papers and organizations.

## Organizations and papers

Look them up in the organization and repository lists, and check teams, members, visibility, archive status and space used. Deleting a paper here is just as permanent. To only stop changes, archive it in the paper settings.

## Sign-in methods

Add or edit external sign-in methods under Authentication Sources. To add Google sign-in:

1. Click to add Google. The form fills in the name and provider.
2. Copy the callback address and register it with Google. If you rename the source later, update the address at Google too.
3. Enter the client credentials, then save and enable it. Only then does the sign-in page show Google.

Applications in Site Administration let third-party programs get authorized by this site, which is different from the authentication sources users sign in with.

## Maintenance and monitoring

- **Dashboard**: see how the site is running, and run maintenance such as repository health checks, garbage collection and syncing. Check the task name and scope before running it.
- **Self Check**: startup warnings, and whether the address in the browser matches the configuration.
- **Configuration**: the current configuration and a test email. The avatar service, maintenance window, admin-only access and site banner can be changed on the web.
- **Cron tasks and queues**: task runs and queue backlogs. Run tasks by hand or change the number of workers when needed.
- **System Notices and diagnosis**: error records and a downloadable diagnosis report. Deleting notices only clears the records, the problems themselves need separate attention.
