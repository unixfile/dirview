# Safety

drvu refuses to serve the home directory and every directory above it, such as `/home` and `/`. A tree exposes everything below it, and home holds `~/.ssh`, `~/.gnupg` and every token file.

## Symlinks

Symlinks inside the tree are followed, absolute ones included.

A link that leads out of the tree is followed only into a directory that holds a file named `.drvu-follow`, or below one, and only when other users could read the target. A file needs the others-read bit and a directory others-read and others-execute, checked from the marker's directory down. So nobody reads through drvu what `cat` would not show them.

A store of private files linked into repos, such as lord's `~/.local/share/lord`, opens with one marker in its root. Secrets kept there at mode 600 stay refused.

Opening a refused link shows the link, its target and the reason. The listing marks it refused, with the same on hover.

## Browsers

A loopback server answers only to loopback addresses, `localhost` and names that `/etc/hosts` maps to loopback.

Its Content-Security-Policy forbids every script but drvu's own, which it allows by hash. drvu's script reloads pages, marks changed blocks, walks listings by arrow and opens history folds. Raw HTML in a doc passes through, so a README in a cloned repo could otherwise run code on this origin.

## Code in a tree

drvu runs no code a tree supplies. It reads files and runs git with every option turned off that would start a program named in the repo's config: the pager, textconv, external diff, signature checks, fsmonitor and fetching.

## Other users

Loopback is open to every local account, so your default address and the web address beside it answer only the account that runs their server. The kernel names each connection's owner in `/proc/net/tcp`; another account, or a connection whose owner cannot be told, gets 403.

Every other address keeps users out of each other's way, not out of each other's trees: a share, which is meant for others, and an address you name with `-a` other than the default one. On a machine shared with other users, they can reach a server there.

Serve nothing there you would not show them.
