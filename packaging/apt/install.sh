#!/bin/sh
# Installs VirtualFleet, and lets apt keep it up to date:
#   curl -fsSL https://apt.virtualfleet.fr/install.sh | sudo sh
# It adds the apt repository of VirtualFleet, installs the package, then starts "vfctl setup".
set -eu

main() {
	site=${VF_SITE:-https://apt.virtualfleet.fr}

	fail() {
		echo "VirtualFleet: $*" >&2
		exit 1
	}
	[ "$(id -u)" = 0 ] || fail 'run this as root: curl -fsSL '"$site"'/install.sh | sudo sh'
	command -v apt-get >/dev/null || fail 'only Debian 13, Ubuntu 24.04 and Ubuntu 26.04 have a package'
	# shellcheck disable=SC1091
	. /etc/os-release
	case "$ID $VERSION_ID" in
	"debian 13" | "ubuntu 24.04" | "ubuntu 26.04") ;;
	*) echo "VirtualFleet: it is not tested on $PRETTY_NAME, only on Debian 13, Ubuntu 24.04 and 26.04" >&2 ;;
	esac

	install -d -m 755 /etc/apt/keyrings
	if command -v curl >/dev/null; then
		curl -fsSL -o /etc/apt/keyrings/virtualfleet.asc.new "$site/virtualfleet.asc"
	else
		wget -qO /etc/apt/keyrings/virtualfleet.asc.new "$site/virtualfleet.asc"
	fi
	grep -q 'BEGIN PGP PUBLIC KEY BLOCK' /etc/apt/keyrings/virtualfleet.asc.new || fail "$site/virtualfleet.asc is not a key"
	chmod 644 /etc/apt/keyrings/virtualfleet.asc.new
	mv /etc/apt/keyrings/virtualfleet.asc.new /etc/apt/keyrings/virtualfleet.asc
	cat >/etc/apt/sources.list.d/virtualfleet.sources <<-END
		Types: deb
		URIs: $site
		Suites: stable
		Components: main
		Architectures: $(dpkg --print-architecture)
		Signed-By: /etc/apt/keyrings/virtualfleet.asc
	END

	apt-get update -qq
	DEBIAN_FRONTEND=noninteractive apt-get install -qq --yes virtualfleet </dev/null
	# The answers come from the terminal: this script is the standard input.
	if [ -t 1 ] && (: </dev/tty) 2>/dev/null; then
		vfctl setup </dev/tty
	fi
}

# On the last line: a download that stops half way runs nothing.
main
