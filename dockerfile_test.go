package dkigo

import (
	"strings"
	"testing"

	"github.com/ctx42/testing/pkg/assert"
	"github.com/ctx42/testkit/pkg/oskit"
)

func Test_Dockerfile_testGoProxy(t *testing.T) {
	// --- Given ---
	dkf := oskit.ReadFileStr(t, "Dockerfile")

	// --- When ---
	_, have, found := strings.Cut(dkf, "\nFROM src-test AS test\n")

	// --- Then ---
	assert.True(t, found)
	assert.NotContain(t, "\nFROM ", have)
	assert.Contain(t, "\nARG C42_GOPROXY=\"\"\n", have)
	assert.Contain(t, "\nARG C42_GOSUMDB=\"\"\n", have)
	want := "" +
		"\nENV GOPROXY=\"$C42_GOPROXY\" \\\n" +
		"    GOSUMDB=\"$C42_GOSUMDB\"\n"
	assert.Contain(t, want, have)
}

func Test_Dockerfile_scriptsExecutable(t *testing.T) {
	// --- Given ---
	dkf := oskit.ReadFileStr(t, "Dockerfile")

	// --- When ---
	have := strings.Count(dkf, "\nCOPY --chmod=0755 scripts/")

	// --- Then ---
	assert.Equal(t, 4, have)
	assert.NotContain(t, "\nCOPY scripts/", dkf)
}

func Test_Dockerfile_projectCA(t *testing.T) {
	// Only "project-ca" may read the whole project context: the images mount
	// /ca from it, so their layers are cached on the certificates alone.

	// --- Given ---
	dkf := oskit.ReadFileStr(t, "Dockerfile")
	mntCA := "\nRUN --mount=type=bind,from=project-ca,source=/ca,"

	// --- When ---
	hPrj := strings.Count(dkf, "\nRUN --mount=type=bind,from=project,")
	hCA := strings.Count(dkf, mntCA)

	// --- Then ---
	assert.Equal(t, 1, hPrj)
	assert.Equal(t, 2, hCA)
	assert.Contain(t, "\nFROM scratch AS project\n", dkf)
	assert.Contain(t, "\nFROM $C42_BLD_IMG_BASE AS project-ca\n", dkf)
	assert.Contain(t, "cp \"$@\" /etc/pki/ca-trust/source/anchors/", dkf)
}

func Test_Dockerfile_gitSSHHosts(t *testing.T) {
	// --- Given ---
	dkf := oskit.ReadFileStr(t, "Dockerfile")

	// --- When ---
	have := strings.Count(dkf, "\nARG C42_BLD_GIT_SSH_HOSTS\n")

	// --- Then ---
	assert.Equal(t, 3, have)
	assert.NotContain(t, "github.com:", dkf)
	assert.NotContain(t, "bitbucket.org", dkf)
	rewrite := "" +
		"        host=\"${ent%%=*}\" && ssh_host=\"${ent#*=}\" && \\\n" +
		"        printf '[url \"git@%s:\"]\\n\\tinsteadOf = https://%s/\\n' " +
		"\"$ssh_host\" \"$host\" >> /etc/gitconfig && \\\n" +
		"        if [ \"$ssh_host\" != \"$host\" ]; then \\\n" +
		"            printf '\\tinsteadOf = git@%s:\\n' \"$host\" >> /etc/gitconfig; \\\n"
	assert.Equal(t, 2, strings.Count(dkf, rewrite))
	assert.Contain(t, "        set -- \"$@\" \"${ent#*=}\"; \\\n", dkf)
	want := "ssh-keyscan -t rsa \"$@\" >> /etc/ssh/ssh_known_hosts"
	assert.Contain(t, want, dkf)
}

func Test_Dockerfile_golintConfig(t *testing.T) {
	// --- Given ---
	dkf := oskit.ReadFileStr(t, "Dockerfile")

	// --- When ---
	have := strings.Count(dkf, "\nARG C42_BLD_GOLINT_CONFIG\n")

	// --- Then ---
	assert.Equal(t, 1, have)
	assert.NotContain(t, "xdev", dkf)
	assert.Contain(t, "wget \"$src\" -O $C42_CTR_ROOT/.golangci.yml", dkf)
	assert.Contain(t, "cp /tmp/golint/.golangci.yml $C42_CTR_ROOT/", dkf)
}

func Test_Dockerfile_anyUserHome(t *testing.T) {
	// The test image runs as users with no account in it. Its home must be
	// writable by any of them and set after the last build step, so no step
	// running as root leaves files there that the user cannot change.

	// --- Given ---
	dkf := oskit.ReadFileStr(t, "Dockerfile")

	// --- When ---
	_, have, found := strings.Cut(dkf, "\nFROM src-test AS test\n")

	// --- Then ---
	assert.True(t, found)
	assert.Contain(t, "mkdir -p -m 1777 \"$C42_CTR_ROOT/home\"", have)
	assert.Contain(t, "chmod go+rwx \"$GOLANGCI_LINT_CACHE\"", have)
	want := "\nENV HOME=\"$C42_CTR_ROOT/home\"\n"
	assert.True(t, strings.HasSuffix(have, want))
}

func Test_Dockerfile_baseUserTools(t *testing.T) {
	// The services' own stages add their users with useradd, which AlmaLinux
	// 10 minimal no longer ships. The runtime base installs it after the CA
	// store is copied in, so the install works behind a TLS-intercepting
	// proxy.

	// --- Given ---
	dkf := oskit.ReadFileStr(t, "Dockerfile")

	// --- When ---
	_, have, found := strings.Cut(dkf, "\nFROM $C42_BLD_IMG_RUNTIME AS base\n")

	// --- Then ---
	assert.True(t, found)
	base, _, _ := strings.Cut(have, "\nFROM ")
	hCA := strings.Index(base, "\nCOPY --from=base-builder /etc/pki /etc/pki\n")
	hRun := strings.Index(base, "\n    microdnf -y install shadow-utils tzdata && \\\n")
	assert.NotEqual(t, -1, hCA)
	assert.True(t, hRun > hCA)
}

func Test_Dockerfile_baseTzdata(t *testing.T) {
	// AlmaLinux 10 minimal images have no time zone data, so services calling
	// time.LoadLocation panic.

	// --- Given ---
	dkf := oskit.ReadFileStr(t, "Dockerfile")

	// --- When ---
	_, have, found := strings.Cut(dkf, "\nFROM $C42_BLD_IMG_RUNTIME AS base\n")

	// --- Then ---
	assert.True(t, found)
	base, _, _ := strings.Cut(have, "\nFROM ")
	hCA := strings.Index(base, "\nCOPY --from=base-builder /etc/pki /etc/pki\n")
	want := "" +
		"\nRUN microdnf -y upgrade && \\\n" +
		"    microdnf -y install shadow-utils tzdata && \\\n" +
		"    microdnf -y clean all\n"
	hRun := strings.Index(base, want)
	assert.NotEqual(t, -1, hCA)
	assert.True(t, hRun > hCA)
}

func Test_Dockerfile_srcBaseTzdata(t *testing.T) {
	// Tests run in the test image may load time zones too. Its "src-base"
	// stage upgrades its packages and installs tzdata after the project's CA
	// certificates are trusted.

	// --- Given ---
	dkf := oskit.ReadFileStr(t, "Dockerfile")

	// --- When ---
	_, have, found := strings.Cut(dkf, "\nFROM $C42_BLD_IMG_BASE AS src-base\n")

	// --- Then ---
	assert.True(t, found)
	src, _, _ := strings.Cut(have, "\nFROM ")
	hCA := strings.Index(src, "update-ca-trust extract")
	hUp := strings.Index(src, "\nRUN microdnf -y upgrade && \\\n")
	hTz := strings.Index(src, "\n    microdnf -y install wget tzdata && \\\n")
	assert.NotEqual(t, -1, hCA)
	assert.True(t, hUp > hCA)
	assert.True(t, hTz > hUp)
	assert.Equal(t, 1, strings.Count(src, "microdnf -y upgrade"))
}

func Test_Dockerfile_baseBuilderUpgrade(t *testing.T) {
	// The CA store of the runtime base comes from "base-builder", which
	// upgrades its packages after the project's CA certificates are trusted.

	// --- Given ---
	dkf := oskit.ReadFileStr(t, "Dockerfile")

	// --- When ---
	_, have, found := strings.Cut(dkf, "\nFROM $C42_BLD_IMG_BASE AS base-builder\n")

	// --- Then ---
	assert.True(t, found)
	bld, _, _ := strings.Cut(have, "\nFROM ")
	hCA := strings.Index(bld, "update-ca-trust extract")
	want := "" +
		"\nRUN microdnf -y upgrade && \\\n" +
		"    microdnf -y install ca-certificates wget && \\\n"
	hRun := strings.Index(bld, want)
	assert.NotEqual(t, -1, hCA)
	assert.True(t, hRun > hCA)
}
