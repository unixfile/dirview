# Install

`make install-all` sets up a machine and its user from the last commit, and is the one to run on a machine you read on. It asks for your password once and needs Go, a C compiler and no uncommitted changes. It installs the three Debian packages below, opens port 80 with `~/bin/setup-port-80` where that script exists, then runs `make live`, so every server moves to the commit and `drvu-dev` starts them at login. It ends by checking typst, the PDF's fonts and the unit. Run it again to update. The output also goes to the journal: `journalctl -t dirview-install-all`.

The rest of this page covers the parts one by one.

drvu needs git. [Tools](tools.md) lists every tool it can use, builds with or tests with, and `sudo ci/tools install` installs them.

Saving a doc as PDF also needs typst. No Debian suite packages it, so the package `dirview-pdf`, below, carries it with the PDF's fonts. Without that package, `ci/tools install` puts a release binary in `/usr/local/bin`; `cargo install --locked typst-cli` builds one instead. The server must find it on its PATH, and the PDF's fonts, STIX Two Text and Iosevka, among the machine's fonts. With fontconfig's `fc-list`, typst reads those two fonts alone, which makes a save faster; see doc/pages.md.

`make install` links `build/drvu` into `~/.local/bin`. `make live`, in `doc/development.md`, installs a commit's build instead and moves every server to it.

## Debian packages

`make deb` builds a Debian package in `build/`, such as `dirview_0~git20261015223930.20f02fd_amd64.deb`, versioned by the last commit's UTC time and hash. Its Depends, Recommends and Suggests come from `TOOLS`: it depends on git, and not on typst, which Debian does not package. For another architecture, pass `ARCH`, eg `make deb ARCH=arm64`.

`make deb-syntax` builds the syntax tree helper `drvu-syntax` as a package of its own beside it, `dirview-syntax`, since the helper needs cgo and libc while drvu is static. The main package recommends it and the helper's package depends on dirview, each at the same version, because drvu reads the helper's output. For another architecture it needs a C cross compiler, eg `make deb-syntax ARCH=arm64 CC=aarch64-linux-gnu-gcc`.

`make deb-pdf` builds `dirview-pdf`, which carries typst's release binary and the four faces of STIX Two Text and Iosevka a PDF uses. Install it beside dirview with `sudo apt install ./build/dirview-pdf_*.deb` on each machine that saves PDFs. It is about 22 MB, so dirview only suggests it, and it conflicts with any other package named typst. The versions come from `TOOLS` and each download is checked against `deb/pdf-sums`; a new version in `TOOLS` needs its sum there. Downloads stay in `build/pdf-files`, so only the first build needs the network.

`make install-deb` builds the first two packages while sudo asks for the password, then installs them with `sudo apt install`, which pulls in git. It first removes the `~/.local/bin` link from `make install`, which would otherwise shadow the package's binary. Run it again to replace an installed build, even of the same commit. `make uninstall-deb` removes both. Neither touches `dirview-pdf`; `sudo apt remove dirview-pdf` removes it.

Debian's needrestart lists the services that use old libraries after the install instead of asking which to restart. None of them is drvu.

## Port 80

The package holds both executables, `/usr/bin/drvu` and `/usr/bin/drvu-public`. It grants `/usr/bin/drvu` one capability, `cap_net_bind_service`, so it can bind port 80 while running as the user. `getcap /usr/bin/drvu` shows it.

With it drvu serves on port 80 and URLs carry no port. Without it, as after `make install`, the port is 8080. drvu also takes port 80 where the machine lets every user bind low ports.

## Locks in git

Add `*.*.*.*-*.lock` and `*.*.*.*-*.LOCK` to `~/.config/git/ignore` so locks stay out of `git status`.
