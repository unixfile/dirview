# Tools

The system tools drvu needs. `TOOLS` lists them, and `ci/tools doc` writes this file from it; edit `TOOLS`, not this file.

`sudo ci/tools install` installs them on Debian 12 or 13: the Debian packages through apt and the others from their releases into `/usr/local`. `ci/tools check` names the ones missing. The Debian package depends on the runtime tools, recommends the recommended ones and suggests the suggested ones that Debian packages.

| Tool | Need | From | For |
|---|---|---|---|
| `git` | runtime | Debian `git` | serves a repo's history and online repos |
| `setcap` | runtime | Debian `libcap2-bin` | lets the package's binary bind port 80 |
| `xdg-open` | recommend | Debian `xdg-utils` | opens a tree's page in the browser |
| `dot` | suggest | Debian `graphviz` | draws a dot fence as a graph |
| `gh` | suggest | Debian `gh` | reads private GitHub repos |
| `typst` | suggest | release 0.14.2 | saves a doc as PDF |
| `fc-list` | suggest | Debian `fontconfig` | finds the PDF's two fonts |
| STIX Two Text | suggest | release 2.13b171 | sets a PDF's text |
| Iosevka | suggest | release 34.9.1 | sets a PDF's code |
| `go` | build | release 1.27.1 | compiles the program |
| `make` | build | Debian `make` | runs the build |
| `gcc` | build | Debian `build-essential` | compiles the syntax helper, which needs cgo |
| `objdump` | build | Debian `binutils` | reads the helper's libc version for its package |
| `dpkg-deb` | build | Debian `dpkg` | builds the packages |
| `uv` | test | release 0.13.8 | runs the docopt check and the black-box tests |
| `pdftotext` | test | Debian `poppler-utils` | reads a PDF's text back |
| `pdfimages` | test | Debian `poppler-utils` | lists a PDF's images |
| `pdfinfo` | test | Debian `poppler-utils` | reads a PDF's metadata |
| `pdfdetach` | test | Debian `poppler-utils` | lists a PDF's attachments |
| `pdffonts` | test | Debian `poppler-utils` | lists a PDF's fonts |
| `qpdf` | test | Debian `qpdf` | checks a PDF's structure |
| `chromium` | test | Playwright | runs the browser tests, at the Playwright version in tests/pyproject.toml |
