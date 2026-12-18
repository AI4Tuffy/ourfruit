# Settings

<!-- doc-summary: Profile, password and email, email notifications, appearance, two-factor authentication, access tokens, SSH keys, blocking users and deleting your account -->

Open Settings from the avatar menu. These options only affect your own account, organizations and papers have their own settings pages. Accounts managed by an external service may only show some of them.

## Profile

Change your username, display name, bio, website, location and avatar, choose who can see your profile, and whether to hide your email and activity. Public information appears on your profile.

Changing your username changes the address of your profile and your papers. Afterwards, update links you shared and the remote address of local repositories.

## Password and email

On the Account page, confirm your current password to change it, add, activate or remove email addresses and choose the primary one. The primary address receives notifications and password resets. A new address must be activated before it can become primary.

## Notifications

Choose whether to receive email, and which: everything, only mentions, or none. This only covers email. Notifications on the web, subscriptions to single discussions and watching papers are managed separately, see [Reading list and notifications](reading-list.md).

## Appearance

Set the theme and the interface language, and choose which events to hide in discussions, such as label changes and assignments. Hiding only affects what you see, nothing is deleted. The buttons at the bottom of the sidebar also switch theme and language directly.

## Security

Manage two-factor authentication, recovery codes, security keys and linked external accounts. To turn on two-factor authentication:

1. Click to enable two-factor authentication, then scan the QR code with an authenticator app or enter the key shown.
2. Enter the code from the authenticator and submit.
3. Save the recovery codes shown. Use them to sign in when the authenticator is unavailable.

Before removing a security key or an external account, make sure you still have another way to sign in.

## Applications and tokens

Command line tools and scripts act as you through access tokens. When creating a token, choose which repositories it can reach and its permission for each kind of action. A token is only shown in full once, when it is generated, and regenerating it invalidates the old one.

You can also revoke third-party apps you authorized here. When the site enables OAuth2, you can register your own apps too.

## SSH keys

After adding an SSH public key you can push with Git over SSH. Only submit the public key. When the site turns SSH off, keys cannot be used for pushing.

## Blocking users

Once you block an account, it can no longer interact with your papers. You can add a note only you can see, and unblock at any time.

## Organizations and repositories

The Organizations page lists the organizations you belong to, where you can create one or leave. Leaving removes the access you had through that organization, and the last owner has to appoint another owner first. The Repositories page lists the paper repositories you own and the space they use.

## Deleting your account

Confirm with your password on the Account page. Papers you own and organization memberships have to be dealt with first, and site administrators cannot delete themselves here. Deletion cannot be undone.
