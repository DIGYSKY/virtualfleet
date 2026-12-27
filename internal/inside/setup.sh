#!/bin/sh
# Lets VirtualFleet, on the node, manage what runs inside this VM. Run it as root. It
# may run again at any time.
#
# It installs the engines that are missing, and opens a door to each, and one to
# what they run: a vsock, which only the node reaches, without any network. It gives
# this VM no right on the node.
set -eu
[ -d /run/systemd/system ] && command -v python3 >/dev/null || { echo "This needs systemd and python3." >&2; exit 1; }
kinds="@KINDS@"
[ "$(id -u)" = 0 ] || { echo "Run this as root." >&2; exit 1; }
install -d /usr/local/lib/virtualfleet
cat > /usr/local/lib/virtualfleet/door <<'EOF'
# Joins VirtualFleet, on the node, and an engine of this machine, or a program that this
# machine reaches when no engine is given. Nobody else may come in: the node is
# always number 2, and only its root has the first 1023 ports.
import ipaddress, socket, sys, threading

def pour(source, target):
    try:
        while data := source.recv(65536):
            target.sendall(data)
        target.shutdown(socket.SHUT_WR)
    except OSError:
        for end in (source, target):
            try:
                end.shutdown(socket.SHUT_RDWR)
            except OSError:
                pass

def engine_of(paths):
    for path in paths:
        engine = socket.socket(socket.AF_UNIX)
        try:
            engine.connect(path)
            return engine
        except OSError as error:
            engine.close()
            print("no engine: %s: %s" % (path, error), flush=True)

def program_for(node): # the node first says where: an address and a port
    line = b""
    node.settimeout(10)
    try:
        while not line.endswith(b"\n") and len(line) < 100:
            part = node.recv(1)
            if not part:
                return
            line += part
        address, port = line.decode().split()
        program = socket.create_connection((str(ipaddress.ip_address(address)), int(port)), 5)
    except (OSError, ValueError) as error:
        try:
            node.sendall(("-%s\n" % error).encode()[:200])
        except OSError:
            pass
        return
    node.sendall(b"+\n")
    node.settimeout(None)
    program.settimeout(None)
    return program

def join(node, paths):
    with node, places:
        engine = engine_of(paths) if paths else program_for(node)
        if engine is None:
            return
        with engine:
            back = threading.Thread(target=pour, args=(engine, node), daemon=True)
            back.start()
            pour(node, engine)
            back.join()

places = threading.BoundedSemaphore(256)
door = socket.socket(socket.AF_VSOCK)
door.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
door.bind((socket.VMADDR_CID_ANY, int(sys.argv[1])))
door.listen(64)
while True:
    node, (number, port) = door.accept()
    if number != socket.VMADDR_CID_HOST or port >= 1024:
        print("refused: machine %d, port %d" % (number, port), flush=True)
        node.close()
        continue
    threading.Thread(target=join, args=(node, sys.argv[2:]), daemon=True).start()
EOF
door() { # name, vsock port, sockets of the engine
	cat > "/etc/systemd/system/virtualfleet-$1.service" <<EOF
[Unit]
Description=Door of VirtualFleet to the engine of this machine ($1)
StartLimitIntervalSec=0
[Service]
ExecStart=/usr/bin/python3 -I /usr/local/lib/virtualfleet/door $2 $3
Restart=always
RestartSec=2
[Install]
WantedBy=multi-user.target
EOF
	systemctl daemon-reload
	systemctl enable "virtualfleet-$1.service"
	systemctl restart "virtualfleet-$1.service"
}
get() {
	if command -v apt-get >/dev/null; then
		export DEBIAN_FRONTEND=noninteractive
		apt-get update -q && apt-get install -qy --no-install-recommends "$@"
	elif command -v zypper >/dev/null; then zypper -n install "$@"
	else dnf -qy install "$@"
	fi
}
get_docker() {
	if command -v apt-get >/dev/null; then # theirs is too old to build images safely: its authors publish it
		get ca-certificates curl
		. /etc/os-release
		if ! curl -fsSL --retry 3 -o /dev/null "https://download.docker.com/linux/$ID/dists/${VERSION_CODENAME-}/Release"; then
			get docker.io
			return
		fi
		install -d -m 755 /etc/apt/keyrings
		curl -fsSL --retry 3 -o /etc/apt/keyrings/docker.asc "https://download.docker.com/linux/$ID/gpg"
		cat > /etc/apt/sources.list.d/docker.sources <<EOF
Types: deb
URIs: https://download.docker.com/linux/$ID
Suites: $VERSION_CODENAME
Components: stable
Signed-By: /etc/apt/keyrings/docker.asc
EOF
		get docker-ce docker-ce-cli containerd.io
	elif command -v zypper >/dev/null; then get docker
	elif [ -e /etc/fedora-release ]; then get moby-engine
	else # Enterprise Linux does not have Docker: its authors publish it
		curl -fsSL --retry 3 -o /etc/yum.repos.d/docker-ce.repo https://download.docker.com/linux/centos/docker-ce.repo
		get docker-ce docker-ce-cli containerd.io
	fi
}
net() { virsh -q -c qemu:///system "$@"; }
own_net() { # the usual range is often the one that this machine is on
	net net-destroy default 2>/dev/null || true
	net net-undefine default 2>/dev/null || true
	file=/etc/libvirt/virtualfleet-net.xml # SELinux lets virsh read few other places
	cat > $file <<EOF
<network><name>default</name><forward mode='nat'/><bridge name='virbr0' stp='on' delay='0'/>
<ip address='10.85.0.1' netmask='255.255.255.0'><dhcp><range start='10.85.0.2' end='10.85.0.254'/></dhcp></ip></network>
EOF
	net net-define $file
	rm $file
	net net-start default
}
has_libvirt() { command -v virsh >/dev/null && { command -v virtqemud || command -v libvirtd; } >/dev/null; }

# What is missing.
old_kernel=
new=/usr/local/lib/virtualfleet/new-libvirt # it may outlive a restart
for kind in $kinds; do
	case $kind in
	ctr) command -v dockerd >/dev/null || get_docker ;;
	vm)
		if ! has_libvirt; then
			touch $new
			if command -v apt-get >/dev/null; then get libvirt-daemon-system libvirt-clients qemu-system-x86 qemu-utils ovmf dnsmasq-base
			elif command -v zypper >/dev/null; then get libvirt-daemon-qemu libvirt-daemon-config-network libvirt-client qemu-x86 qemu-img qemu-ovmf-x86_64
			else get libvirt qemu-kvm qemu-img edk2-ovmf
			fi
		fi
		# The small kernel of the openSUSE images cannot run VMs.
		if command -v zypper >/dev/null && ! modprobe -qn kvm; then
			get --force-resolution kernel-default
			old_kernel=1
		fi ;;
	esac
done

# An update may have brought a kernel, and the modules of that one only.
newest=$(ls -v /usr/lib/modules | tail -n 1)
case " $kinds " in *" ctr "*)
	systemctl enable docker
	if [ ! "$old_kernel" ] && ! systemctl start docker; then
		[ "$newest" != "$(uname -r)" ] || exit 1
		old_kernel=1
	fi ;;
esac
if [ "$old_kernel" ]; then
	if [ "${1-}" != first ]; then
		echo "This VM needs its new kernel: restart it, then run this again." >&2
		exit 1
	fi
	cat > /etc/systemd/system/virtualfleet-setup.service <<EOF
[Unit]
Description=Rest of the preparation of this machine for VirtualFleet
Wants=network-online.target
After=network-online.target
[Service]
Type=oneshot
ExecStart=/bin/sh -c "exec $0 again >> /var/log/virtualfleet-setup.log 2>&1"
[Install]
WantedBy=multi-user.target
EOF
	systemctl daemon-reload
	systemctl enable virtualfleet-setup.service
	echo "This VM restarts once, for its new kernel."
	systemctl --no-block reboot
	exit 0
fi

for kind in $kinds; do
	case $kind in
	ctr) door ctr @CTR@ /run/docker.sock ;;
	vm)
		# Either one daemon, or one for each part.
		if systemctl cat libvirtd.service >/dev/null 2>&1 && { systemctl is-active -q libvirtd.service libvirtd.socket || ! command -v virtqemud >/dev/null; }; then
			systemctl enable --now libvirtd.service
		else
			for part in qemu network storage nodedev secret interface nwfilter; do
				systemctl cat "virt${part}d.socket" >/dev/null 2>&1 || continue
				systemctl enable --now "virt${part}d.socket"
			done
		fi
		if [ -e $new ] || ! net net-info default >/dev/null 2>&1; then
			own_net
			rm -f $new
		elif ! net net-list --name | grep -qx default; then net net-start default || own_net
		fi
		net net-autostart default
		door vm @VM@ "/run/libvirt/virtqemud-sock /run/libvirt/libvirt-sock" ;;
	esac
done
door net @NET@ ""
if [ "${1-}" = again ]; then
	systemctl disable virtualfleet-setup.service
	rm /etc/systemd/system/virtualfleet-setup.service
fi
echo "VirtualFleet can now manage what runs in this VM."
