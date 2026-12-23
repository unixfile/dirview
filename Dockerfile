# Builds and tests the program on Debian 12 with every tool TOOLS lists.
# make docker-test runs the test stage and make docker-debs copies the
# packages out of the debs stage; CI runs both, as any machine with docker
# does. The tools stage changes only with TOOLS, ci/tools and the
# black-box tests' Playwright pin, so its layers stay cached between
# commits.

FROM debian:12 AS tools
ENV PLAYWRIGHT_BROWSERS_PATH=/opt/ms-playwright
COPY TOOLS NAME /src/
COPY ci/tools /src/ci/
COPY tests/pyproject.toml /src/tests/
RUN /src/ci/tools install && rm -rf /var/lib/apt/lists/* /root/.cache
# The tests run as a user, since root reads files whose mode denies it.
RUN useradd --create-home ci && chown ci:ci /src
USER ci
WORKDIR /src
COPY --chown=ci:ci go.mod go.sum ./
COPY --chown=ci:ci syntax/go.mod syntax/go.sum syntax/
RUN go mod download && cd syntax && go mod download

FROM tools AS build
COPY --chown=ci:ci . .
RUN make build syntax deb deb-syntax

# REQUIRE_TOOLS turns a test's skip for a missing tool into a failure.
FROM build AS test
ENV REQUIRE_TOOLS=1
RUN make test && make blackbox

# The PDF package is built apart from the tests, which do not need its
# downloads.
FROM build AS pdf
RUN make deb-pdf

FROM scratch AS debs
COPY --from=pdf /src/build/*.deb /
