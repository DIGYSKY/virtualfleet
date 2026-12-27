# Runs scripts in this machine for VirtualFleet, on the node. They come through a
# virtual serial port, which only the node reaches, without any network: see
# job.go. What they print and how they end stay here, so that VirtualFleet may leave
# and come back while one runs.
import base64, glob, json, os, re, shutil, subprocess, tarfile, threading, time

PORT = "@PORT@"
JOBS = "/var/lib/virtualfleet/jobs"
PART = 48 << 10
BOOT = open("/proc/sys/kernel/random/boot_id").read().strip()
# It outlives this program, which an update of the system may restart.
WRAPPER = '''"$@" >>"$0/log" 2>&1 </dev/null; echo $? >"$0/code.new"; mv "$0/code.new" "$0/code"'''


def find_port():
    while True:
        for path in glob.glob("/sys/class/virtio-ports/*/name"):
            with open(path) as f:
                if f.read().strip() == PORT:
                    return "/dev/" + path.split("/")[-2]
        time.sleep(2)


class Port:
    def __init__(self, fd):
        self.fd = fd
        self.lock = threading.Lock()

    def send(self, message):
        data = json.dumps(message).encode() + b"\n"
        with self.lock:
            while data:  # it waits while VirtualFleet is away
                data = data[os.write(self.fd, data):]

    def lines(self):
        rest = b""
        while True:
            data = os.read(self.fd, 1 << 16)
            if not data:  # nobody at the other end
                time.sleep(0.2)
                continue
            *whole, rest = (rest + data).split(b"\n")
            for line in whole:
                try:
                    message = json.loads(line.decode())
                except ValueError:  # the end of a line whose start is lost
                    continue
                if isinstance(message, dict):
                    yield message


def run(*command):
    done = subprocess.run(command, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
    if done.returncode:
        raise RuntimeError("%s: %s" % (command[0], done.stdout.decode(errors="replace").strip()))


def mount(serial, path):
    """Mounts a disk, and prepares it when nothing was ever written to it."""
    device = "/dev/disk/by-id/virtio-" + serial
    for _ in range(60):
        if os.path.exists(device):
            break
        time.sleep(0.5)
    else:
        raise RuntimeError("the data disk is missing")
    if os.path.ismount(path):
        return
    probe = subprocess.run(["blkid", "-p", "-o", "value", "-s", "TYPE", device], stdout=subprocess.PIPE)
    kind = probe.stdout.decode().strip()
    if probe.returncode == 2:
        with open(device, "rb") as f:
            if f.read(4 << 20).strip(b"\0"):
                raise RuntimeError("the data disk holds something unknown: it is left as it is")
        run("mkfs.ext4", "-q", device)
    elif kind != "ext4":
        raise RuntimeError("the data disk holds %s instead of ext4: it is left as it is" % (kind or "something unknown"))
    os.makedirs(path, exist_ok=True)
    with open("/etc/fstab", "r+") as f:
        if device not in f.read():
            f.write("\n%s %s ext4 defaults,nofail 0 2\n" % (device, path))
    subprocess.run(["systemctl", "daemon-reload"])
    run("mount", path)
    run("resize2fs", device)  # it may have grown
    if shutil.which("restorecon"):
        subprocess.run(["restorecon", path])


class Job:
    def __init__(self, name):
        if not re.match(r"^[0-9a-zA-Z-]{1,64}$", name):
            raise ValueError("bad job")
        self.dir = os.path.join(JOBS, name)
        self.log = os.path.join(self.dir, "log")

    def read(self, name):
        try:
            with open(os.path.join(self.dir, name)) as f:
                return f.read().strip()
        except OSError:
            return ""

    def end(self):
        """How it ended: nothing while it runs."""
        code = self.read("code")
        if code:
            return {"code": int(code)}
        if self.dir in preparing:
            return None
        boot, _, process = self.read("started").partition(" ")
        if boot != BOOT:
            return {"code": -1, "error": "the VM restarted while the script ran"}
        try:
            os.kill(int(process), 0)
            return None
        except OSError:
            code = self.read("code")  # just now
            return {"code": int(code)} if code else {"code": -1, "error": "the script was killed"}

    def known(self):
        return self.dir in preparing or bool(self.read("started") or self.read("code"))

    def start(self, order):
        preparing.add(self.dir)
        threading.Thread(target=self.prepare, args=(order,), daemon=True).start()

    def prepare(self, order):
        try:
            open(self.log, "w").close()
            process = self.launch(order)
        except Exception as error:
            with open(self.log, "a") as f:
                f.write("%s\n" % error)
            with open(os.path.join(self.dir, "code"), "w") as f:
                f.write("1")
            preparing.discard(self.dir)
            return
        preparing.discard(self.dir)
        process.wait()

    def launch(self, order):
        if shutil.which("cloud-init"):  # it may still hold the lock of the packages
            subprocess.run(["cloud-init", "status", "--wait"], stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        if order.get("disk"):
            mount(order["disk"], order["mount"])
        directory = order.get("directory") or self.dir
        archive = os.path.join(self.dir, "files")
        if order.get("directory"):
            shutil.rmtree(directory, ignore_errors=True)
            os.makedirs(directory)
            with tarfile.open(archive) as tar:
                tar.extraction_filter = lambda member, _: member  # this machine is theirs
                members = tar.getmembers()
                for member in members:
                    member.uid = member.gid = 0
                    member.uname = member.gname = ""
                tar.extractall(directory, members)
        os.remove(archive)
        if order.get("file"):
            script = os.path.join(directory, order["file"])
        else:
            script = os.path.join(self.dir, "script")
            with open(script, "w") as f:
                f.write(order["script"])
        os.chmod(script, 0o755)
        with open(script, "rb") as f:
            command = [script] if f.read(2) == b"#!" else ["/bin/sh", script]
        env = {
            "HOME": "/root", "USER": "root", "LOGNAME": "root", "SHELL": "/bin/sh", "LANG": "C.UTF-8",
            "PATH": "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "DEBIAN_FRONTEND": "noninteractive",
        }
        env.update(order.get("env") or {})
        limit = ["timeout", "--kill-after=30", str(int(order["timeout"]))]
        process = subprocess.Popen(
            ["/bin/sh", "-c", WRAPPER, self.dir] + limit + command,
            cwd=os.path.dirname(script), env=env, start_new_session=True,
            stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
        )
        with open(os.path.join(self.dir, "started"), "w") as f:
            f.write("%s %d" % (BOOT, process.pid))
        return process


preparing = set()


class Session:
    """One visit of VirtualFleet, which asks about one job."""

    def __init__(self, port, name, job):
        self.port, self.name, self.job = port, name, job
        self.order = self.files = None
        self.got = 0
        self.over = self.following = False

    def send(self, message):
        message["session"] = self.name
        self.port.send(message)

    def hello(self, message):
        state = "unknown"
        if self.files:
            state = "receiving"
        elif self.job.known():
            state = "known"
        self.send({"state": state, "n": message.get("n")})
        if state == "known":
            self.follow(int(message.get("from") or 0))

    def follow(self, start):
        if not self.following:
            self.following = True
            threading.Thread(target=self.tell, args=(start,), daemon=True).start()

    def tell(self, start):
        while not os.path.exists(self.job.log) and not self.job.end():
            time.sleep(0.1)
        with open(self.job.log, "rb") as f:
            f.seek(start)
            while not self.over:
                end = self.job.end()  # before the last read
                data = f.read(PART)
                if data:
                    self.send({"out": base64.b64encode(data).decode()})
                elif end:
                    self.send({"end": end})
                    return
                else:
                    time.sleep(0.2)

    def receive(self, message):
        if "run" in message:
            self.close()
            shutil.rmtree(self.job.dir, ignore_errors=True)
            os.makedirs(self.job.dir, 0o700)
            self.order, self.got = message["run"], 0
            self.files = open(os.path.join(self.job.dir, "files"), "wb")
        elif self.files and "data" in message:
            data = base64.b64decode(message["data"])
            self.files.write(data)
            self.got += len(data)
            self.send({"got": self.got})
        elif self.files and "start" in message:
            self.close()
            self.job.start(self.order)
            self.order = None  # it may hold secrets
            self.follow(0)

    def close(self):
        if self.files:
            self.files.close()
            self.files = None


def main():
    os.makedirs(JOBS, 0o700, exist_ok=True)
    port = Port(os.open(find_port(), os.O_RDWR))
    session = None
    for message in port.lines():
        try:
            name = message.get("session")
            if "hello" in message:
                if not session or session.name != name:
                    if session:
                        session.over = True
                        session.close()
                    session = Session(port, name, Job(message["hello"]))
                session.hello(message)
            elif session and session.name == name:
                session.receive(message)
        except Exception as error:
            print("%s: %s" % (type(error).__name__, error), flush=True)
            if session:
                session.send({"error": str(error)})


if __name__ == "__main__":
    main()
