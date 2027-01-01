.PHONY: all build syntax fonts tlds themes run test blackbox docker-test docker-debs bench clean install uninstall live deb deb-syntax deb-pdf install-deb install-all uninstall-deb

# NAME holds the program's name, which the binaries, units and paths
# below take. The project's name is the module's, which the Debian
# packages take.
NAME := $(shell cat NAME)

all: build

# The root is a library package and each executable has its main under
# cmd/. MODULE is the library's import path, which -X needs.
MODULE := $(shell go list -m)
PACKAGE := $(notdir $(MODULE))

# build names this checkout in the reader's binary, so its bug button files
# into csi/bugs here; the package is built without it. The public binary
# has no bug button.
build:
	CGO_ENABLED=0 go build -ldflags='-X $(MODULE).sourceDir=$(CURDIR)' -o build/$(NAME) ./cmd/local
	CGO_ENABLED=0 go build -o build/$(NAME)-public ./cmd/public

# syntax builds the tree-sitter helper beside the binary, which finds it
# there. It is a module of its own, in syntax/, since tree-sitter needs cgo
# and a C compiler; the binary runs without it and says so on a tree page.
syntax:
	cd syntax && CGO_ENABLED=1 go build -o ../build/$(NAME)-syntax .

# fonts cuts the embedded fonts from their upstream releases into
# assets/fonts and writes assets/fonts.css. Its output is committed, so a
# build needs neither the network nor fontTools.
fonts:
	uv run --no-project --with 'fonttools[woff]==4.68.0' --with brotli==1.2.1 python3 assets/fonts/subset.py

# tlds fetches IANA's list of top-level domains into assets/tlds.txt,
# which the binaries embed: drvu-public answers 404 at once to a path whose
# host ends in no top-level domain. Run it before a release. Its output is
# committed, so a build needs no network.
tlds:
	curl -fsS -o assets/tlds.txt.new https://data.iana.org/TLD/tlds-alpha-by-domain.txt
	mv assets/tlds.txt.new assets/tlds.txt

# themes writes the code themes, assets/themes.css, from the styles of the
# chroma that go.mod names. Run it when chroma or a page colour changes;
# a test fails until then. Its output is committed.
themes:
	go run ./assets/themes

# run serves this directory from build/ with --debug, on port 8080 beside
# an installed server on port 80. A server already there is replaced by
# this build, serving the same trees, so its open pages go on under the
# new code; the browser opens only when no page of this directory was
# open, and drvu says which happened.
RUNADDR := 127.31.$(shell expr $$(id -u) - 1000).1:8080

run: build syntax
	@build/$(NAME) --restart --debug -a $(RUNADDR) .

# live makes this checkout's last commit the drvu you read with: every
# running server moves to it, the package's on port 80 included, and open
# pages go on under the new code. It refuses uncommitted changes, so what
# runs is a commit that passed make test. Each commit's binary and helper
# get a directory of their own under LIVEDIR, which the build after does
# not overwrite, and ~/.local/bin/drvu links there. The drvu-dev unit,
# which make install writes, runs that link at login, so a login or
# reboot serves the same commit; live writes and enables it, since the
# package's unit leaves trees another binary served to that binary. A
# build's bug button files into csi/bugs here.
# A rollback is the older directory's drvu --restart --force, or make
# install-deb for the package. Port 80 needs ~/bin/setup-port-80; without
# it the servers move to 8080.
LIVEDIR := $(HOME)/.local/lib/$(NAME)

live:
	@git diff --quiet HEAD || { echo "E16: uncommitted changes; commit, then make live" >&2; exit 16; }
	@$(MAKE) -s build syntax
	@dir=$(LIVEDIR)/$$(git rev-parse --short HEAD); \
	mkdir -p "$$dir" && \
	install -m 755 build/$(NAME) build/$(NAME)-syntax "$$dir/" && \
	ln -sfn "$$dir/$(NAME)" $(HOME)/.local/bin/$(NAME) && \
	mkdir -p $(dir $(USERUNIT)) && \
	sed 's/@NAME@/$(NAME)/g; s|@BIN@|$(HOME)/.local/bin/$(NAME)|' systemd/dev.service.in > $(USERUNIT) && \
	systemctl --user daemon-reload && \
	systemctl --user enable --quiet $(NAME)-dev && \
	"$$dir/$(NAME)" --restart --force

# The page budget is measured in a run of its own, after the other tests
# end: a compile or a test beside it adds the machine's load to a page's time.
test:
	go vet ./...
	go test -skip '^TestPageBudget$$' ./...
	go test -count=1 -run '^TestPageBudget$$' .

# docker-test builds the Dockerfile's test stage: Debian 12 with every
# tool in TOOLS, then make test and make blackbox, where a missing tool
# fails instead of skipping. docker-debs builds both packages there and
# copies them to build/debs. CI runs both; so does any machine with
# docker. DOCKERFLAGS passes flags to docker build, eg CI's layer cache.
# DOCKER_BUILDKIT=1 makes docker 20.10, Debian 12's, honour --output.
DOCKERFLAGS ?=

docker-test:
	DOCKER_BUILDKIT=1 docker build $(DOCKERFLAGS) --target test .

docker-debs:
	DOCKER_BUILDKIT=1 docker build $(DOCKERFLAGS) --target debs --output build/debs .

# blackbox runs tests/ against the built binary. See doc/testing.md.
blackbox: build
	cd tests && TEST_BIN=$(CURDIR)/build/$(NAME) TEST_PUBLIC_BIN=$(CURDIR)/build/$(NAME)-public uv run pytest

# bench runs the benchmarks in bench_test.go. BENCH picks them by pattern
# and COUNT repeats each, eg COUNT=10 for benchstat.
BENCH ?= .
COUNT ?= 1

bench:
	go test -run '^$$' -bench '$(BENCH)' -benchmem -count $(COUNT) .

clean:
	rm -rf build

# install and install-deb end by moving running servers to the new binary,
# so no server keeps old code. install moves only the servers its own
# binary started, so the package keeps its servers. install-deb removes the
# make install link, so it takes every server with --force. A server on
# port 80 stays put under the binary from make install, which cannot bind
# it. install also ships a
# user unit of its own name, disabled, which serves its build's .LOCK trees
# again at login, beside the package's units; it never uses sudo, so the
# system template comes only with the package. An older install named its
# unit as the package's, which hid the package's user unit; install
# disables and removes it.
USERUNIT := $(HOME)/.config/systemd/user/$(NAME)-dev.service
OLDUNIT := $(HOME)/.config/systemd/user/$(NAME).service

install: build
	ln -sf $(CURDIR)/build/$(NAME) $(HOME)/.local/bin/$(NAME)
	ln -sf $(CURDIR)/build/$(NAME)-public $(HOME)/.local/bin/$(NAME)-public
	mkdir -p $(dir $(USERUNIT))
	sed 's/@NAME@/$(NAME)/g; s|@BIN@|$(HOME)/.local/bin/$(NAME)|' systemd/dev.service.in > $(USERUNIT)
	-grep -qs '^ExecStart=$(HOME)/.local/bin/' $(OLDUNIT) && { systemctl --user disable $(NAME); rm $(OLDUNIT); }
	-systemctl --user daemon-reload
	-build/$(NAME) --restart

uninstall:
	-systemctl --user disable --quiet $(NAME)-dev 2>/dev/null
	rm -f $(HOME)/.local/bin/$(NAME) $(HOME)/.local/bin/$(NAME)-public $(USERUNIT)
	-systemctl --user daemon-reload

# deb builds a Debian package in build/. The version comes from the last
# commit, its UTC time first so later commits sort higher, until releases
# carry their own; ARCH picks the architecture.
VERSION ?= 0~git$(shell TZ=UTC git log -1 --format=%cd --date=format-local:%Y%m%d%H%M%S).$(shell git rev-parse --short HEAD)
ARCH ?= $(shell go env GOARCH)
STAGE := build/deb
DEB := build/$(PACKAGE)_$(VERSION)_$(ARCH).deb

deb:
	rm -rf $(STAGE)
	CGO_ENABLED=0 GOARCH=$(ARCH) go build -trimpath -ldflags='-s -w' -o $(STAGE)/usr/bin/$(NAME) ./cmd/local
	CGO_ENABLED=0 GOARCH=$(ARCH) go build -trimpath -ldflags='-s -w' -o $(STAGE)/usr/bin/$(NAME)-public ./cmd/public
	install -D -m 0644 README.md $(STAGE)/usr/share/doc/$(PACKAGE)/README.md
	{ sed '/^@EXPAT@$$/,$$d; s/@NAME@/$(NAME)/g; s/@PACKAGE@/$(PACKAGE)/g' deb/copyright.in; sed '1,4d; s/^$$/./; s/^/ /' LICENSE; \
	  sed '1,/^@EXPAT@$$/d' deb/copyright.in; sed 's/^$$/./; s/^/ /' assets/fonts/STIXTwoText-OFL.txt; } > $(STAGE)/copyright
	install -D -m 0644 $(STAGE)/copyright $(STAGE)/usr/share/doc/$(PACKAGE)/copyright
	rm $(STAGE)/copyright
	mkdir -p $(STAGE)/usr/share/lintian/overrides
	sed 's/@NAME@/$(NAME)/g; s/@PACKAGE@/$(PACKAGE)/g' deb/lintian-overrides.in > $(STAGE)/usr/share/lintian/overrides/$(PACKAGE)
	mkdir -p $(STAGE)/usr/lib/systemd/user $(STAGE)/usr/lib/systemd/system
	sed 's/@NAME@/$(NAME)/g; s|@BIN@|/usr/bin/$(NAME)|' systemd/user.service.in > $(STAGE)/usr/lib/systemd/user/$(NAME).service
	sed 's/@NAME@/$(NAME)/g; s|@BIN@|/usr/bin/$(NAME)|' systemd/system@.service.in > $(STAGE)/usr/lib/systemd/system/$(NAME)@.service
	printf '$(PACKAGE) (%s) unstable; urgency=low\n\n  * Build of commit %s.\n\n -- %s  %s\n' \
		'$(VERSION)' "$$(git rev-parse --short HEAD)" "$$(sed -n 's/^Maintainer: //p' deb/control.in)" \
		"$$(git log -1 --format=%cD)" | gzip -9n > $(STAGE)/changelog.gz
	install -D -m 0644 $(STAGE)/changelog.gz $(STAGE)/usr/share/doc/$(PACKAGE)/changelog.gz
	rm $(STAGE)/changelog.gz
	mkdir -p $(STAGE)/DEBIAN
	sed 's/@NAME@/$(NAME)/g' deb/postinst.in > $(STAGE)/DEBIAN/postinst
	sed -e 's/@NAME@/$(NAME)/g' -e 's/@PACKAGE@/$(PACKAGE)/g' -e 's/@VERSION@/$(VERSION)/' -e 's/@ARCH@/$(ARCH)/' \
		-e "s/@SIZE@/$$(du -sk $(STAGE)/usr | cut -f1)/" -e "s/@DEPENDS@/$$(ci/tools debian runtime)/" \
		-e "s/@RECOMMENDS@/$$(ci/tools debian recommend)/" -e "s/@SUGGESTS@/$$(ci/tools debian suggest)/" \
		deb/control.in > $(STAGE)/DEBIAN/control
	chmod -R u=rwX,go=rX $(STAGE)
	chmod 0755 $(STAGE)/DEBIAN/postinst
	dpkg-deb --root-owner-group --build $(STAGE) $(DEB)

# deb-syntax packages the tree-sitter helper NAME-syntax as PACKAGE-syntax. It is a
# package of its own because it needs cgo and libc, while the main binary
# is static. The main package recommends it and it depends on the main
# package, each at the same version, since the main binary reads the
# helper's output. Its libc dependency is the newest glibc symbol version
# the helper uses. A build for another ARCH needs a C cross compiler, eg
# CC=aarch64-linux-gnu-gcc.
SYNSTAGE := build/deb-syntax
SYNDEB := build/$(PACKAGE)-syntax_$(VERSION)_$(ARCH).deb
SYNDOC := $(SYNSTAGE)/usr/share/doc/$(PACKAGE)-syntax

deb-syntax:
	rm -rf $(SYNSTAGE)
	cd syntax && CGO_ENABLED=1 GOARCH=$(ARCH) go build -trimpath -buildmode=pie -ldflags='-s -w' -o ../$(SYNSTAGE)/usr/bin/$(NAME)-syntax .
	mkdir -p $(SYNDOC) $(SYNSTAGE)/DEBIAN
	{ sed '/^@EXPAT@$$/,$$d; s/@NAME@/$(NAME)/g; s/@PACKAGE@/$(PACKAGE)/g' deb/syntax-copyright.in; sed '1,4d; s/^$$/./; s/^/ /' LICENSE; } > $(SYNDOC)/copyright
	printf '$(PACKAGE)-syntax (%s) unstable; urgency=low\n\n  * Build of commit %s.\n\n -- %s  %s\n' \
		'$(VERSION)' "$$(git rev-parse --short HEAD)" "$$(sed -n 's/^Maintainer: //p' deb/control.in)" \
		"$$(git log -1 --format=%cD)" | gzip -9n > $(SYNDOC)/changelog.gz
	sed -e 's/@NAME@/$(NAME)/g' -e 's/@PACKAGE@/$(PACKAGE)/g' -e 's/@VERSION@/$(VERSION)/g' -e 's/@ARCH@/$(ARCH)/' \
		-e "s/@LIBC@/$$(objdump -T $(SYNSTAGE)/usr/bin/$(NAME)-syntax | grep -o 'GLIBC_[0-9.]*' | sed 's/GLIBC_//' | sort -V | tail -1)/" \
		-e "s/@SIZE@/$$(du -sk $(SYNSTAGE)/usr | cut -f1)/" deb/syntax-control.in > $(SYNSTAGE)/DEBIAN/control
	chmod -R u=rwX,go=rX $(SYNSTAGE)
	dpkg-deb --root-owner-group --build $(SYNSTAGE) $(SYNDEB)

# deb-pdf packages typst's release and the PDF's two fonts as PACKAGE-pdf,
# since Debian packages neither typst nor, before forky, the fonts. The
# downloads stay in PDFCACHE and are checked against deb/pdf-sums, so only
# the first build needs the network. The main package works without it.
PDFSTAGE := build/deb-pdf
PDFCACHE := build/pdf-files
PDFDEB := build/$(PACKAGE)-pdf_$(VERSION)_$(ARCH).deb
PDFDOC := $(PDFSTAGE)/usr/share/doc/$(PACKAGE)-pdf

deb-pdf:
	rm -rf $(PDFSTAGE)
	deb/pdf-files $(ARCH) $(PDFCACHE) $(PDFSTAGE)
	mkdir -p $(PDFSTAGE)/DEBIAN $(PDFSTAGE)/usr/share/lintian/overrides
	{ sed '/^@EXPAT@$$/,$$d; s/@NAME@/$(NAME)/g; s/@PACKAGE@/$(PACKAGE)/g' deb/pdf-copyright.in; sed '1,4d; s/^$$/./; s/^/ /' LICENSE; \
	  printf '\nLicense: OFL-1.1-STIX\n'; sed 's/^[[:space:]]*$$/./; s/^/ /' assets/fonts/STIXTwoText-OFL.txt; \
	  printf '\nLicense: OFL-1.1-Iosevka\n'; sed 's/^[[:space:]]*$$/./; s/^/ /' assets/fonts/Iosevka-OFL.txt; } > $(PDFDOC)/copyright
	sed 's/@PACKAGE@/$(PACKAGE)/g' deb/pdf-lintian-overrides.in > $(PDFSTAGE)/usr/share/lintian/overrides/$(PACKAGE)-pdf
	printf '$(PACKAGE)-pdf (%s) unstable; urgency=low\n\n  * Build of commit %s.\n\n -- %s  %s\n' \
		'$(VERSION)' "$$(git rev-parse --short HEAD)" "$$(sed -n 's/^Maintainer: //p' deb/control.in)" \
		"$$(git log -1 --format=%cD)" | gzip -9n > $(PDFDOC)/changelog.gz
	sed -e 's/@NAME@/$(NAME)/g' -e 's/@PACKAGE@/$(PACKAGE)/g' -e 's/@VERSION@/$(VERSION)/g' -e 's/@ARCH@/$(ARCH)/' \
		-e "s/@SIZE@/$$(du -sk $(PDFSTAGE)/usr | cut -f1)/" deb/pdf-control.in > $(PDFSTAGE)/DEBIAN/control
	chmod -R u=rwX,go=rX $(PDFSTAGE)
	dpkg-deb --root-owner-group --build $(PDFSTAGE) $(PDFDEB)

# install-deb installs both packages through apt, which pulls in git.
# --reinstall replaces a build of the same commit, which apt would skip as
# already installed. The link from make install goes first: ~/.local/bin
# usually leads PATH, and its binary lacks the capability for port 80.
# NEEDRESTART_MODE=l makes Debian's needrestart list the services that use
# old libraries instead of asking which to restart; env sets it past sudo's
# environment reset.
# The package builds in the background while sudo asks for the password,
# and its output is hidden so it does not break into the prompt. Plain make,
# not $(MAKE), so make -n prints the line instead of running sudo.
install-deb: uninstall
	@make -s deb deb-syntax >/dev/null & build=$$!; \
	sudo -v; auth=$$?; \
	wait $$build && [ $$auth -eq 0 ]
	sudo env NEEDRESTART_MODE=l apt install --reinstall ./$(DEB) ./$(SYNDEB)
	-/usr/bin/$(NAME) --restart --force

# install-all sets up this machine and this user from the last commit: the
# three packages, port 80, then make live, so the servers run that commit
# and start at login. It ends by checking each part.
install-all:
	@ci/install-all ./$(DEB) ./$(SYNDEB) ./$(PDFDEB)

uninstall-deb:
	sudo apt remove $(PACKAGE) $(PACKAGE)-syntax
